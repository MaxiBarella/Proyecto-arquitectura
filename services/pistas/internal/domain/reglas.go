package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// CantidadDeLibresCercanos es cuántos slots libres se informan al rechazar un pedido (RN-09).
const CantidadDeLibresCercanos = 3

// ValidarPedido revisa que el pedido esté completo y que el bloque exista.
func ValidarPedido(p PedidoDeSlot) error {
	switch {
	case strings.TrimSpace(p.VueloID) == "":
		return ErrDatosInvalidos{Motivo: "falta flight_id"}
	case !p.TipoOperacion.Valido():
		return ErrDatosInvalidos{Motivo: "flight_type tiene que ser arrival o departure"}
	case strings.TrimSpace(p.PistaID) == "":
		return ErrDatosInvalidos{Motivo: "falta runway_id"}
	case !InicioDeBloqueValido(p.InicioBloque):
		return ErrDatosInvalidos{Motivo: "block_start tiene que empezar en :00, :15, :30 o :45"}
	}
	return nil
}

// InicioDeBloqueValido indica si el horario es el comienzo de un bloque de 15 minutos.
func InicioDeBloqueValido(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	return t.UTC().Truncate(DuracionBloque).Equal(t)
}

// Decision es qué hacer con un pedido según quién ocupa el slot.
type Decision int

const (
	// Ocupar: el slot está libre y el vuelo se lo queda (RN-08).
	Ocupar Decision = iota
	// Ceder: un arribo le quita el slot a un despegue (RN-11).
	Ceder
	// Rechazar: el slot está ocupado y el que pide no tiene prioridad (RN-09, RN-13, RN-14).
	Rechazar
)

// Decidir aplica la prioridad de los arribos. ocupante es nil si el slot está libre.
func Decidir(tipoDelPedido TipoOperacion, ocupante *Slot) Decision {
	if ocupante == nil {
		return Ocupar
	}
	if tipoDelPedido == Arribo && ocupante.TipoOperacion == Despegue {
		return Ceder
	}
	return Rechazar
}

// SlotsLibresCercanos busca los n slots libres más cercanos al pedido, antes o después, en
// cualquier pista abierta (RN-09). No incluye el slot pedido. Busca hasta "limite" de distancia
// para cada lado. Solo sugiere los que empiezan entre desde y hasta, la ventana del vuelo
// (23.18, 23.19); cualquiera de los dos en cero es sin límite de ese lado.
//
// Orden: primero el más cercano en el tiempo; a igual distancia, el anterior antes que el
// posterior; en el mismo horario, las pistas por nombre.
func SlotsLibresCercanos(pedido SlotLibre, pistas []Pista, ocupados []Slot, n int, limite time.Duration, desde, hasta time.Time) []SlotLibre {
	abiertas := make([]Pista, 0, len(pistas))
	for _, p := range pistas {
		if p.Abierta {
			abiertas = append(abiertas, p)
		}
	}
	sort.Slice(abiertas, func(i, j int) bool { return abiertas[i].ID < abiertas[j].ID })

	tomado := make(map[SlotLibre]bool, len(ocupados))
	for _, s := range ocupados {
		tomado[SlotLibre{PistaID: s.PistaID, InicioBloque: s.InicioBloque.UTC()}] = true
	}

	origen := pedido.InicioBloque.UTC()
	libres := make([]SlotLibre, 0, n)
	agregar := func(t time.Time) {
		if t.Before(desde) || (!hasta.IsZero() && t.After(hasta)) {
			return
		}
		for _, p := range abiertas {
			if len(libres) == n {
				return
			}
			candidato := SlotLibre{PistaID: p.ID, InicioBloque: t}
			if tomado[candidato] || (p.ID == pedido.PistaID && t.Equal(origen)) {
				continue
			}
			libres = append(libres, candidato)
		}
	}

	agregar(origen)
	for paso := DuracionBloque; paso <= limite && len(libres) < n; paso += DuracionBloque {
		agregar(origen.Add(-paso))
		agregar(origen.Add(paso))
	}
	return libres
}

// PrimerBloqueDespuesDe es el primer bloque que empieza estrictamente después de t (23.24): para
// una ventana que termina a las 7:00, el de las 7:15; para una que termina a las 12:55, el de las
// 13:00.
func PrimerBloqueDespuesDe(t time.Time) time.Time {
	return t.UTC().Truncate(DuracionBloque).Add(DuracionBloque)
}

// VentanaDeCierre es cuánto hacia adelante pierden el slot los vuelos de una pista cerrada (23.21):
// solo el próximo bloque, el vuelo que está por salir o llegar con la pista cerrada. Mientras siga
// cerrada, se revisa cada minuto y van cayendo los siguientes; si se reabre, los de más adelante
// conservan su slot.
const VentanaDeCierre = 15 * time.Minute

// AfectadoPorCierre indica si un slot pierde su lugar por el cierre de su pista: los que empiezan
// después de ahora y hasta "hasta" (RN-17, RN-18, 23.21). El vuelo cuyo bloque ya empezó lo
// conserva (18, pendiente 3).
func AfectadoPorCierre(s Slot, ahora, hasta time.Time) bool {
	return s.InicioBloque.After(ahora) && !s.InicioBloque.After(hasta)
}

// DestinoDelDesvio es el alternativo al que va un arribo desviado: el primero disponible de la
// lista, que viene ordenada por distancia (RN-25, RN-26). Desde la 23.9 siempre hay uno; si igual
// no hubiera ninguno disponible, va al primero de la lista.
func DestinoDelDesvio(alternativos []Alternativo) string {
	for _, a := range alternativos {
		if a.Disponible {
			return a.ICAO
		}
	}
	if len(alternativos) > 0 {
		return alternativos[0].ICAO
	}
	return ""
}

// RespaldoAlDeshabilitar decide qué pasa cuando el operador marca icao como no disponible, para
// que nunca queden todos no disponibles (RN-26, 23.9). Si queda otro disponible, no pasa nada más y
// devuelve "". Si no queda ninguno, devuelve el más cercano de la lista, que se vuelve a habilitar.
// Si el que se quiere marcar es justamente el más cercano, no se puede: ErrUltimoAlternativo.
// La lista viene ordenada por distancia (RN-25).
func RespaldoAlDeshabilitar(alternativos []Alternativo, icao string) (string, error) {
	existe, quedaOtro := false, false
	for _, a := range alternativos {
		if a.ICAO == icao {
			existe = true
		} else if a.Disponible {
			quedaOtro = true
		}
	}
	switch {
	case !existe:
		return "", ErrAlternativoInexistente
	case quedaOtro:
		return "", nil
	case alternativos[0].ICAO == icao:
		return "", ErrUltimoAlternativo
	default:
		return alternativos[0].ICAO, nil
	}
}

// nombreDePista es el formato real del nombre de una pista: los dos rumbos de 01 a 36 separados
// por un guion, cada uno con L, C o R si hay pistas paralelas, como "05-23" o "18L-36R" (4.11, 23.7).
var nombreDePista = regexp.MustCompile(`^([0-9]{2})([LCR]?)-([0-9]{2})([LCR]?)$`)

// ladoOpuesto es la letra del otro extremo: la izquierda de un lado es la derecha del otro.
var ladoOpuesto = map[string]string{"": "", "L": "R", "C": "C", "R": "L"}

// ValidarNombreDePista revisa el nombre de una pista nueva (F-09, 23.7): los dos rumbos van de 01
// a 36, difieren en 18 y el menor va primero, así la misma pista no se carga dos veces como
// "05-23" y "23-05". Las letras de los extremos se corresponden: L con R y C con C.
func ValidarNombreDePista(id string) error {
	invalido := ErrDatosInvalidos{Motivo: "el nombre de la pista son los dos rumbos de 01 a 36, el menor primero, " +
		"que difieren en 18, separados por un guion y con L, C o R opcional, como 05-23 o 18L-36R"}
	partes := nombreDePista.FindStringSubmatch(id)
	if partes == nil {
		return invalido
	}
	menor, mayor := rumbo(partes[1]), rumbo(partes[3])
	if menor < 1 || menor > 18 || mayor != menor+18 || ladoOpuesto[partes[2]] != partes[4] {
		return invalido
	}
	return nil
}

// rumbo pasa a número los dos dígitos de un extremo, que el formato ya garantiza.
func rumbo(s string) int {
	return int(s[0]-'0')*10 + int(s[1]-'0')
}
