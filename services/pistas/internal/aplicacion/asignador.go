package aplicacion

import (
	"context"
	"errors"
	"time"

	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/domain"
	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/ports"
)

// intentosPorConflicto es cuántas veces se corre la asignación si choca con otra simultánea.
// La segunda vez ya ve lo que guardó la otra y decide con eso (RN-10, CA-08).
const intentosPorConflicto = 3

// ventanasDeBusqueda son los rangos, hacia cada lado, en que se buscan los libres cercanos. Se
// agranda solo si no alcanzan; RN-09 dice "sin límite de distancia" y un año lo es en la práctica.
var ventanasDeBusqueda = []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 365 * 24 * time.Hour}

// Pistas reúne los casos de uso del servicio.
type Pistas struct {
	repo    ports.Repositorio
	reloj   func() time.Time
	nuevoID func() string
}

// NuevoPistas arma los casos de uso sobre un repositorio.
func NuevoPistas(repo ports.Repositorio) *Pistas {
	return &Pistas{repo: repo, reloj: time.Now, nuevoID: NuevoUUID}
}

// ConReloj cambia la hora que usan los casos de uso. Es para los tests contra MySQL, que simulan
// el paso del tiempo con una pista cerrada (23.21).
func (a *Pistas) ConReloj(reloj func() time.Time) *Pistas {
	a.reloj = reloj
	return a
}

// Asignar atiende un pedido de slot de Vuelos (4.1, 4.15).
func (a *Pistas) Asignar(ctx context.Context, p domain.PedidoDeSlot) (domain.Resultado, error) {
	if err := domain.ValidarPedido(p); err != nil {
		return domain.Resultado{}, err
	}
	p.InicioBloque = p.InicioBloque.UTC()

	var res domain.Resultado
	var err error
	for intento := 1; intento <= intentosPorConflicto; intento++ {
		err = a.repo.EnTransaccion(ctx, func(ctx context.Context, tx ports.Transaccion) error {
			var errTx error
			res, errTx = a.asignarEn(ctx, tx, p)
			return errTx
		})
		if !errors.Is(err, ports.ErrConflicto) {
			break
		}
	}
	return res, err
}

func (a *Pistas) asignarEn(ctx context.Context, tx ports.Transaccion, p domain.PedidoDeSlot) (domain.Resultado, error) {
	pista, err := tx.Pista(ctx, p.PistaID)
	if err != nil {
		return domain.Resultado{}, err
	}
	if !pista.Abierta {
		return domain.Resultado{}, domain.ErrPistaCerrada
	}

	actual, err := tx.SlotDelVuelo(ctx, p.VueloID)
	if err != nil {
		return domain.Resultado{}, err
	}
	if actual != nil {
		if actual.MismoLugar(p.PistaID, p.InicioBloque) {
			return domain.Resultado{Slot: *actual, YaAsignado: true}, nil
		}
		repetido, err := a.repetidoEnOtraPista(ctx, tx, p, *actual)
		if err != nil {
			return domain.Resultado{}, err
		}
		if repetido {
			return domain.Resultado{Slot: *actual, YaAsignado: true}, nil
		}
		return domain.Resultado{}, domain.ErrVueloConSlot
	}

	ocupante, err := tx.OcupanteConBloqueo(ctx, p.PistaID, p.InicioBloque)
	if err != nil {
		return domain.Resultado{}, err
	}
	// Si dos copias del mismo pedido llegan a la vez, la segunda puede ver el slot recién guardado
	// por la primera: es el mismo vuelo, así que es un pedido repetido (CA-06).
	if ocupante != nil && ocupante.VueloID == p.VueloID {
		return domain.Resultado{Slot: *ocupante, YaAsignado: true}, nil
	}

	switch domain.Decidir(p.TipoOperacion, ocupante) {
	case domain.Rechazar:
		libres, err := a.libresCercanos(ctx, tx, p, p.NoAntesDe, p.NoDespuesDe)
		if err != nil {
			return domain.Resultado{}, err
		}
		// Si en la ventana no queda ningún libre, se informan los primeros de después, para que
		// la aerolínea sepa a qué hora publicar el vuelo de nuevo (23.24). Solo después: un vuelo
		// no sale antes de su horario publicado (23.18).
		var posteriores []domain.SlotLibre
		if len(libres) == 0 && !p.NoDespuesDe.IsZero() {
			posteriores, err = a.libresCercanos(ctx, tx, p, domain.PrimerBloqueDespuesDe(p.NoDespuesDe), time.Time{})
			if err != nil {
				return domain.Resultado{}, err
			}
		}
		return domain.Resultado{}, domain.ErrSlotOcupado{Libres: libres, Posteriores: posteriores}

	case domain.Ceder:
		// Si otra pista abierta está libre en el mismo bloque, el arribo va ahí y el despegue
		// conserva su slot: nadie se demora sin necesidad (23.23). Solo si no hay ninguna, el
		// arribo se queda con el slot del despegue (RN-11).
		otra, err := a.otraPistaLibre(ctx, tx, p)
		if err != nil {
			return domain.Resultado{}, err
		}
		if otra != "" {
			enOtra := p
			enOtra.PistaID = otra
			nuevo, err := a.ocupar(ctx, tx, enOtra)
			if err != nil {
				return domain.Resultado{}, err
			}
			return domain.Resultado{Slot: nuevo}, nil
		}
		if err := tx.Liberar(ctx, ocupante.ID); err != nil {
			return domain.Resultado{}, err
		}
		cedido := a.evento(ctx, domain.EventoSlotCedido, domain.DatosSlotCedido{
			VueloID:        ocupante.VueloID,
			PistaID:        ocupante.PistaID,
			InicioBloque:   ocupante.InicioBloque.UTC(),
			CedidoAVueloID: p.VueloID,
		})
		if err := tx.GuardarEvento(ctx, cedido); err != nil {
			return domain.Resultado{}, err
		}
		nuevo, err := a.ocupar(ctx, tx, p)
		if err != nil {
			return domain.Resultado{}, err
		}
		return domain.Resultado{Slot: nuevo, VueloDesplazadoID: ocupante.VueloID}, nil

	default:
		nuevo, err := a.ocupar(ctx, tx, p)
		if err != nil {
			return domain.Resultado{}, err
		}
		return domain.Resultado{Slot: nuevo}, nil
	}
}

// repetidoEnOtraPista dice si un arribo que ya tiene slot en el mismo bloque, en otra pista, está
// repitiendo un pedido que la primera vez se mandó a esa otra pista porque el slot pedido lo tenía
// un despegue (23.23). Así repetir el pedido sigue siendo seguro (CA-06).
func (a *Pistas) repetidoEnOtraPista(ctx context.Context, tx ports.Transaccion, p domain.PedidoDeSlot, actual domain.Slot) (bool, error) {
	if p.TipoOperacion != domain.Arribo || !actual.InicioBloque.Equal(p.InicioBloque) {
		return false, nil
	}
	ocupante, err := tx.OcupanteConBloqueo(ctx, p.PistaID, p.InicioBloque)
	if err != nil {
		return false, err
	}
	return ocupante != nil && ocupante.TipoOperacion == domain.Despegue, nil
}

// otraPistaLibre busca, en orden por nombre, otra pista abierta con el mismo bloque libre, y lo
// bloquea hasta el final de la transacción para que nadie lo ocupe mientras tanto (ADR-004).
// Devuelve "" si no hay ninguna.
func (a *Pistas) otraPistaLibre(ctx context.Context, tx ports.Transaccion, p domain.PedidoDeSlot) (string, error) {
	pistas, err := tx.Pistas(ctx)
	if err != nil {
		return "", err
	}
	for _, otra := range pistas {
		if otra.ID == p.PistaID || !otra.Abierta {
			continue
		}
		ocupante, err := tx.OcupanteConBloqueo(ctx, otra.ID, p.InicioBloque)
		if err != nil {
			return "", err
		}
		if ocupante == nil {
			return otra.ID, nil
		}
	}
	return "", nil
}

// ocupar guarda el slot y su evento "slot asignado".
func (a *Pistas) ocupar(ctx context.Context, tx ports.Transaccion, p domain.PedidoDeSlot) (domain.Slot, error) {
	s := domain.Slot{
		PistaID:       p.PistaID,
		InicioBloque:  p.InicioBloque,
		VueloID:       p.VueloID,
		TipoOperacion: p.TipoOperacion,
	}
	if err := tx.Ocupar(ctx, &s); err != nil {
		return domain.Slot{}, err
	}
	e := a.evento(ctx, domain.EventoSlotAsignado, domain.DatosSlotAsignado{
		VueloID:      s.VueloID,
		PistaID:      s.PistaID,
		InicioBloque: s.InicioBloque.UTC(),
	})
	if err := tx.GuardarEvento(ctx, e); err != nil {
		return domain.Slot{}, err
	}
	return s, nil
}

// libresCercanos busca los libres más cercanos al pedido que empiezan entre desde y hasta (cero
// es sin límite de ese lado).
func (a *Pistas) libresCercanos(ctx context.Context, tx ports.Transaccion, p domain.PedidoDeSlot, desde, hasta time.Time) ([]domain.SlotLibre, error) {
	pistas, err := tx.Pistas(ctx)
	if err != nil {
		return nil, err
	}
	pedido := domain.SlotLibre{PistaID: p.PistaID, InicioBloque: p.InicioBloque}
	var libres []domain.SlotLibre
	for _, ventana := range ventanasDeBusqueda {
		ocupados, err := tx.SlotsOcupados(ctx, p.InicioBloque.Add(-ventana), p.InicioBloque.Add(ventana+domain.DuracionBloque))
		if err != nil {
			return nil, err
		}
		libres = domain.SlotsLibresCercanos(pedido, pistas, ocupados, domain.CantidadDeLibresCercanos, ventana, desde, hasta)
		if len(libres) == domain.CantidadDeLibresCercanos {
			break
		}
	}
	return libres, nil
}

func (a *Pistas) evento(ctx context.Context, tipo string, datos any) domain.Evento {
	return domain.Evento{
		ID:            a.nuevoID(),
		Tipo:          tipo,
		Fecha:         a.reloj().UTC(),
		CorrelacionID: CorrelacionDe(ctx),
		TraceParent:   TraceParentDe(ctx),
		Datos:         datos,
	}
}
