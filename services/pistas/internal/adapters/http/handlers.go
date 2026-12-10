package httpadapter

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/aplicacion"
	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/domain"
	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/observability"
)

// CasosDeUso es lo que el adaptador HTTP necesita del núcleo.
type CasosDeUso interface {
	Asignar(ctx context.Context, p domain.PedidoDeSlot) (domain.Resultado, error)
	ListarPistas(ctx context.Context) ([]domain.Pista, domain.EstadoClima, error)
	AltaDePista(ctx context.Context, id string) (domain.Pista, error)
	CerrarPista(ctx context.Context, id string) (domain.Pista, error)
	ReabrirPista(ctx context.Context, id string) (domain.Pista, error)
	ListarAlternativos(ctx context.Context) ([]domain.Alternativo, error)
	CambiarDisponibilidad(ctx context.Context, icao string, disponible bool) (domain.Alternativo, error)
}

// NuevoRouter arma las rutas de services/pistas/openapi.yaml, con la observabilidad de la 11.1:
// una traza y una línea de log por pedido, y un 500 en JSON si un handler entra en pánico.
func NuevoRouter(casos CasosDeUso, log *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(
		observability.Middleware("pistas"),
		observability.RequestLogger(log),
		observability.Recovery(log),
		traza(),
	)

	h := &handlers{casos: casos, log: log}
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "pistas"})
	})
	// Ruta interna: la llama Vuelos, el gateway no la expone (4.15, 15.7).
	r.POST("/internal/slots", h.asignar)

	// Rutas del operador: fuera de /internal, para que pasen por el gateway (15.19, 23.2).
	operador := r.Group("", soloOperador())
	operador.GET("/runways", h.listarPistas)
	operador.POST("/runways", h.altaDePista)
	operador.POST("/runways/:id/close", h.cerrarPista)
	operador.POST("/runways/:id/reopen", h.reabrirPista)
	operador.GET("/alternate-airports", h.listarAlternativos)
	operador.POST("/alternate-airports/:icao/disable", h.cambiarDisponibilidad(false))
	operador.POST("/alternate-airports/:icao/enable", h.cambiarDisponibilidad(true))
	return r
}

type handlers struct {
	casos CasosDeUso
	log   *slog.Logger
}

type pedidoJSON struct {
	FlightID   string `json:"flight_id"`
	FlightType string `json:"flight_type"`
	RunwayID   string `json:"runway_id"`
	BlockStart string `json:"block_start"`
	// NotBefore y NotAfter son opcionales: sin ellos, los libres se sugieren antes o después
	// (23.18, 23.19).
	NotBefore string `json:"not_before"`
	NotAfter  string `json:"not_after"`
}

type slotJSON struct {
	RunwayID   string    `json:"runway_id"`
	BlockStart time.Time `json:"block_start"`
}

type asignacionJSON struct {
	FlightID          string    `json:"flight_id"`
	RunwayID          string    `json:"runway_id"`
	BlockStart        time.Time `json:"block_start"`
	DisplacedFlightID *string   `json:"displaced_flight_id"`
}

// problema es el formato Problem Details (RFC 9457) con el campo code propio (6.14).
type problema struct {
	Type             string     `json:"type"`
	Title            string     `json:"title"`
	Status           int        `json:"status"`
	Detail           string     `json:"detail,omitempty"`
	Code             string     `json:"code"`
	NearestFreeSlots []slotJSON `json:"nearest_free_slots,omitempty"`
	// LaterFreeSlots va solo en SLOT_TAKEN y solo si no hay libres en la ventana (23.24).
	LaterFreeSlots []slotJSON `json:"later_free_slots,omitempty"`
}

func (h *handlers) asignar(c *gin.Context) {
	var p pedidoJSON
	if err := c.ShouldBindJSON(&p); err != nil {
		h.responderError(c, domain.ErrDatosInvalidos{Motivo: "el cuerpo no es un JSON válido"})
		return
	}
	inicio, err := time.Parse(time.RFC3339, p.BlockStart)
	if err != nil {
		h.responderError(c, domain.ErrDatosInvalidos{Motivo: "block_start tiene que ser una fecha RFC 3339"})
		return
	}
	var noAntesDe, noDespuesDe time.Time
	if p.NotBefore != "" {
		if noAntesDe, err = time.Parse(time.RFC3339, p.NotBefore); err != nil {
			h.responderError(c, domain.ErrDatosInvalidos{Motivo: "not_before tiene que ser una fecha RFC 3339"})
			return
		}
	}
	if p.NotAfter != "" {
		if noDespuesDe, err = time.Parse(time.RFC3339, p.NotAfter); err != nil {
			h.responderError(c, domain.ErrDatosInvalidos{Motivo: "not_after tiene que ser una fecha RFC 3339"})
			return
		}
	}
	res, err := h.casos.Asignar(c.Request.Context(), domain.PedidoDeSlot{
		VueloID:       p.FlightID,
		TipoOperacion: domain.TipoOperacion(p.FlightType),
		PistaID:       p.RunwayID,
		InicioBloque:  inicio,
		NoAntesDe:     noAntesDe,
		NoDespuesDe:   noDespuesDe,
	})
	if err != nil {
		h.responderError(c, err)
		return
	}
	// 200 tanto si se acaba de asignar como si el pedido se repitió (4.15).
	var desplazado *string
	if res.VueloDesplazadoID != "" {
		desplazado = &res.VueloDesplazadoID
	}
	c.JSON(http.StatusOK, asignacionJSON{
		FlightID:          res.Slot.VueloID,
		RunwayID:          res.Slot.PistaID,
		BlockStart:        res.Slot.InicioBloque.UTC(),
		DisplacedFlightID: desplazado,
	})
}

// responderError traduce los errores del núcleo a los códigos del contrato. Lo que no es un error
// de negocio se responde 503: es una falla pasajera (la base no responde, un choque que no se
// resolvió con los reintentos) y Vuelos la reintenta (4.5). Repetir el pedido es seguro (4.6).
func (h *handlers) responderError(c *gin.Context, err error) {
	var invalidos domain.ErrDatosInvalidos
	var ocupado domain.ErrSlotOcupado
	switch {
	case errors.As(err, &invalidos):
		responder(c, problema{Type: "/problems/invalid-request", Title: "Pedido inválido",
			Status: http.StatusBadRequest, Detail: invalidos.Motivo, Code: "INVALID_REQUEST"})
	case errors.Is(err, domain.ErrPistaInexistente):
		responder(c, problema{Type: "/problems/runway-not-found", Title: "Pista no encontrada",
			Status: http.StatusNotFound, Code: "RUNWAY_NOT_FOUND"})
	case errors.Is(err, domain.ErrPistaCerrada):
		responder(c, problema{Type: "/problems/runway-closed", Title: "Pista cerrada",
			Status: http.StatusConflict, Code: "RUNWAY_CLOSED"})
	case errors.Is(err, domain.ErrPistaYaExiste):
		responder(c, problema{Type: "/problems/runway-already-exists", Title: "La pista ya existe",
			Status: http.StatusConflict, Code: "RUNWAY_ALREADY_EXISTS"})
	case errors.Is(err, domain.ErrCerradaPorClima):
		responder(c, problema{Type: "/problems/runway-closed-by-weather", Title: "El clima no permite reabrir la pista",
			Status: http.StatusConflict, Detail: "Mientras Clima tenga datos y no permita operar, la pista no se reabre a mano.",
			Code: "RUNWAY_CLOSED_BY_WEATHER"})
	case errors.Is(err, domain.ErrAlternativoInexistente):
		responder(c, problema{Type: "/problems/alternate-not-found", Title: "Aeropuerto alternativo no encontrado",
			Status: http.StatusNotFound, Code: "ALTERNATE_NOT_FOUND"})
	case errors.Is(err, domain.ErrUltimoAlternativo):
		responder(c, problema{Type: "/problems/last-alternate-available", Title: "Tiene que quedar un alternativo disponible",
			Status: http.StatusConflict, Detail: "Es el último aeropuerto alternativo disponible: no se puede marcar como no disponible.",
			Code: "LAST_ALTERNATE_AVAILABLE"})
	case errors.Is(err, domain.ErrVueloConSlot):
		responder(c, problema{Type: "/problems/flight-already-has-slot", Title: "El vuelo ya tiene un slot",
			Status: http.StatusConflict, Code: "FLIGHT_ALREADY_HAS_SLOT"})
	case errors.As(err, &ocupado):
		responder(c, problema{Type: "/problems/slot-taken", Title: "Slot ocupado",
			Status: http.StatusConflict, Code: "SLOT_TAKEN",
			NearestFreeSlots: slotsJSON(ocupado.Libres), LaterFreeSlots: slotsJSON(ocupado.Posteriores)})
	default:
		h.log.ErrorContext(c.Request.Context(), "falla al atender el pedido", "error", err,
			"correlation_id", aplicacion.CorrelacionDe(c.Request.Context()))
		responder(c, problema{Type: "/problems/unavailable", Title: "Pistas no está disponible",
			Status: http.StatusServiceUnavailable, Detail: "Se puede reintentar.", Code: "UNAVAILABLE"})
	}
}

func responder(c *gin.Context, p problema) {
	c.Header("Content-Type", "application/problem+json")
	c.JSON(p.Status, p)
}

func slotsJSON(libres []domain.SlotLibre) []slotJSON {
	out := make([]slotJSON, len(libres))
	for i, l := range libres {
		out[i] = slotJSON{RunwayID: l.PistaID, BlockStart: l.InicioBloque.UTC()}
	}
	return out
}
