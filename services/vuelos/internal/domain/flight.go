package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// HomeCity es la ciudad de nuestro aeropuerto (RN-01). Un despegue sale de acá y un
// arribo llega acá.
const HomeCity = "Córdoba"

// BlockDuration es la duración de un bloque de pista (RN-03).
const BlockDuration = 15 * time.Minute

// La aerolínea manda solo los números del vuelo, y Vuelos les agrega adelante el código de
// la aerolínea del token: 1550 de AR queda AR1550 (23.11).
var flightDigitsPattern = regexp.MustCompile(`^[0-9]{1,4}$`)

var airlineCodePattern = regexp.MustCompile(`^[A-Z0-9]{2}$`)

var icaoPattern = regexp.MustCompile(`^[A-Z]{4}$`)

// Slot es una pista más un bloque (RN-04).
type Slot struct {
	RunwayID   string
	BlockStart time.Time
}

// End es el momento en que termina el bloque.
func (s Slot) End() time.Time {
	return s.BlockStart.Add(BlockDuration)
}

// ValidateSlot revisa el formato de un slot pedido: que tenga pista y que el bloque
// empiece justo en un múltiplo de 15 minutos. Si la pista existe, está abierta o el
// slot está libre lo decide Pistas.
func ValidateSlot(s Slot) error {
	if strings.TrimSpace(s.RunwayID) == "" {
		return fmt.Errorf("%w: falta la pista", ErrInvalidFlight)
	}
	// Sin block_start en el JSON, llega el instante cero: falta el bloque (contrato, Slot).
	if s.BlockStart.IsZero() {
		return fmt.Errorf("%w: falta el bloque (block_start)", ErrInvalidFlight)
	}
	start := s.BlockStart.UTC()
	if !start.Truncate(BlockDuration).Equal(start) {
		return fmt.Errorf("%w: el bloque tiene que empezar en un múltiplo de 15 minutos", ErrInvalidFlight)
	}
	return nil
}

// NewFlightData son los datos que manda la aerolínea al publicar (F-02). Number son solo
// los números del vuelo, sin el código de la aerolínea (23.11).
type NewFlightData struct {
	Number      string
	Type        FlightType
	Origin      string
	Destination string
	ScheduledAt time.Time
}

// Flight es un vuelo de una aerolínea en nuestro aeropuerto.
type Flight struct {
	ID          string
	Number      string
	Airline     string
	Type        FlightType
	Origin      string
	Destination string
	ScheduledAt time.Time
	Status      Status
	Slot        *Slot
	DivertedTo  string
	// LostBlockStart es el comienzo del bloque que perdió un despegue demorado, por un arribo
	// con prioridad (RN-12) o por un cierre de pista (RN-17). Su ventana para pedir slot se
	// cuenta desde ahí (23.20). Cero si el vuelo no perdió un slot.
	LostBlockStart time.Time
	// Version sube con cada cambio guardado. Los eventos la llevan como versión
	// del dato, para que el que los recibe descarte uno viejo (4.8).
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewFlight valida los datos y crea el vuelo en "pendiente de slot", sin slot (RN-06).
// Rechaza origen igual al destino (RN-40) y un horario anterior a now (RN-41).
func NewFlight(id, airline string, d NewFlightData, now time.Time) (*Flight, error) {
	if !airlineCodePattern.MatchString(airline) {
		return nil, fmt.Errorf("%w: falta la aerolínea", ErrInvalidFlight)
	}
	if !flightDigitsPattern.MatchString(d.Number) {
		return nil, fmt.Errorf("%w: el número de vuelo son de 1 a 4 números, sin el código de la aerolínea, que se agrega solo", ErrInvalidFlight)
	}
	if d.Type != Arrival && d.Type != Departure {
		return nil, fmt.Errorf("%w: el tipo tiene que ser arrival o departure", ErrInvalidFlight)
	}
	origin := CityName(d.Origin)
	destination := CityName(d.Destination)
	if origin == "" || destination == "" {
		return nil, fmt.Errorf("%w: faltan el origen o el destino", ErrInvalidFlight)
	}
	if d.Type == Departure && !isHomeCity(origin) {
		return nil, fmt.Errorf("%w: un despegue tiene que salir de %s", ErrInvalidFlight, HomeCity)
	}
	if d.Type == Arrival && !isHomeCity(destination) {
		return nil, fmt.Errorf("%w: un arribo tiene que llegar a %s", ErrInvalidFlight, HomeCity)
	}
	// Nuestra ciudad se guarda siempre igual, para que la búsqueda la encuentre (RN-34).
	if isHomeCity(origin) {
		origin = HomeCity
	}
	if isHomeCity(destination) {
		destination = HomeCity
	}
	if strings.EqualFold(withoutAccents.Replace(origin), withoutAccents.Replace(destination)) {
		return nil, fmt.Errorf("%w: el origen y el destino no pueden ser iguales", ErrInvalidFlight)
	}
	if d.ScheduledAt.IsZero() {
		return nil, fmt.Errorf("%w: falta el horario", ErrInvalidFlight)
	}
	if d.ScheduledAt.Before(now) {
		return nil, fmt.Errorf("%w: el horario ya pasó", ErrInvalidFlight)
	}

	return &Flight{
		ID:          id,
		Number:      airline + d.Number,
		Airline:     airline,
		Type:        d.Type,
		Origin:      origin,
		Destination: destination,
		ScheduledAt: d.ScheduledAt.UTC(),
		Status:      PendingSlot,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// conectores son las palabras que van en minúscula dentro del nombre de una ciudad, como en
// "Río de Janeiro" o "San Carlos de Bariloche" (23.15).
var conectores = map[string]bool{
	"de": true, "del": true, "la": true, "las": true, "los": true, "el": true, "y": true,
	"da": true, "do": true, "das": true, "dos": true,
}

// CityName arregla cómo está escrito el nombre de una ciudad (23.15): saca los espacios de
// más y pone en mayúscula la primera letra de cada palabra, salvo los conectores que no van
// primeros. "  buenos   AIRES " queda "Buenos Aires" y "rio de janeiro", "Rio de Janeiro".
func CityName(s string) string {
	palabras := strings.Fields(s)
	for i, p := range palabras {
		runas := []rune(strings.ToLower(p))
		if i > 0 && conectores[string(runas)] {
			palabras[i] = string(runas)
			continue
		}
		runas[0] = unicode.ToUpper(runas[0])
		palabras[i] = string(runas)
	}
	return strings.Join(palabras, " ")
}

// withoutAccents saca los tildes, para aceptar "Cordoba" igual que "Córdoba".
var withoutAccents = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u",
	"Á", "A", "É", "E", "Í", "I", "Ó", "O", "Ú", "U",
)

func isHomeCity(city string) bool {
	return strings.EqualFold(withoutAccents.Replace(city), withoutAccents.Replace(HomeCity))
}

// CheckOwner rechaza la operación si el vuelo es de otra aerolínea (RN-30).
func (f *Flight) CheckOwner(airline string) error {
	if f.Airline != airline {
		return ErrNotOwner
	}
	return nil
}

// CanRequestSlot dice si se le puede pedir un slot a Pistas para este vuelo: solo en
// "pendiente de slot" o "demorado". Un vuelo programado no cambia de slot (RN-28).
func (f *Flight) CanRequestSlot() error {
	if !CanTransition(f.Status, Scheduled, f.Type) {
		return fmt.Errorf("%w: un vuelo %s no puede pedir slot", ErrInvalidTransition, f.Status)
	}
	return nil
}

// Cuánto después se puede pedir un slot (23.19): un vuelo pendiente, hasta una hora después de
// su horario publicado; uno demorado, hasta seis horas después del bloque que perdió (23.20).
const (
	PendingSlotWindow = time.Hour
	DelayedSlotWindow = 6 * time.Hour
)

// argentina es la hora de Argentina (UTC−3), para los mensajes (14.9).
var argentina = time.FixedZone("ART", -3*60*60)

// SlotWindow es desde y hasta cuándo puede empezar el bloque que se pide para el vuelo (23.18,
// 23.19, 23.20). Pendiente de slot: desde el horario publicado hasta una hora después.
// Demorado: desde el bloque que perdió hasta seis horas después, porque su horario publicado ya
// no vale; si no lo tiene guardado (un vuelo de antes de la 23.20), desde ahora. Nunca desde
// antes de ahora: un bloque que ya empezó no se puede pedir. Si desde queda después de hasta,
// ya no se puede pedir ninguno.
func (f *Flight) SlotWindow(now time.Time) (from, to time.Time) {
	switch {
	case f.Status == Delayed && !f.LostBlockStart.IsZero():
		from, to = f.LostBlockStart, f.LostBlockStart.Add(DelayedSlotWindow)
	case f.Status == Delayed:
		from, to = now, now.Add(DelayedSlotWindow)
	default:
		from, to = f.ScheduledAt, f.ScheduledAt.Add(PendingSlotWindow)
	}
	if from.Before(now) {
		from = now
	}
	return from.UTC(), to.UTC()
}

// CheckSlotWindow rechaza un bloque fuera de SlotWindow, con el rango en hora de Argentina.
func (f *Flight) CheckSlotWindow(s Slot, now time.Time) error {
	from, to := f.SlotWindow(now)
	if from.After(to) {
		return fmt.Errorf("%w: ya pasó la hora para pedir slot para este vuelo; cancelalo y publicalo de nuevo", ErrSlotOutOfWindow)
	}
	if s.BlockStart.Before(from) || s.BlockStart.After(to) {
		return fmt.Errorf("%w: el slot tiene que empezar entre las %s y las %s (hora de Argentina)",
			ErrSlotOutOfWindow, from.In(argentina).Format("02/01 15:04"), to.In(argentina).Format("02/01 15:04"))
	}
	return nil
}

// loseSlot saca el slot de un despegue que pasa a demorado y se guarda su bloque, desde el que
// se cuenta la ventana para pedir otro (23.20).
func (f *Flight) loseSlot() {
	if f.Slot != nil {
		f.LostBlockStart = f.Slot.BlockStart.UTC()
	}
	f.Slot = nil
}

// AssignSlot aplica el evento "slot asignado": el vuelo queda programado (RN-08, RN-19).
func (f *Flight) AssignSlot(s Slot, now time.Time) error {
	if err := f.moveTo(Scheduled, now); err != nil {
		return err
	}
	f.Slot = &Slot{RunwayID: s.RunwayID, BlockStart: s.BlockStart.UTC()}
	f.LostBlockStart = time.Time{}
	return nil
}

// LoseSlotToArrival aplica el evento "slot cedido a un arribo": el despegue pierde su
// slot y queda demorado (RN-11, RN-12).
func (f *Flight) LoseSlotToArrival(now time.Time) error {
	if f.Type != Departure {
		return fmt.Errorf("%w: solo un despegue cede su slot", ErrInvalidTransition)
	}
	if err := f.moveTo(Delayed, now); err != nil {
		return err
	}
	f.loseSlot()
	return nil
}

// ReleaseByClosure aplica el evento "slot liberado por cierre". El despegue queda
// demorado y sin slot (RN-17); el arribo queda desviado al alternativo que eligió
// Pistas (RN-18, RN-25).
func (f *Flight) ReleaseByClosure(alternate string, now time.Time) error {
	if f.Type == Departure {
		if err := f.moveTo(Delayed, now); err != nil {
			return err
		}
		f.loseSlot()
		return nil
	}
	if !icaoPattern.MatchString(alternate) {
		return fmt.Errorf("%w: %q no es un código ICAO", ErrInvalidFlight, alternate)
	}
	if err := f.moveTo(Diverted, now); err != nil {
		return err
	}
	f.DivertedTo = alternate
	return nil
}

// Complete da por finalizado un vuelo programado cuando termina su bloque (RN-32).
func (f *Flight) Complete(now time.Time) error {
	if f.Slot != nil && now.Before(f.Slot.End()) {
		return fmt.Errorf("%w: el bloque todavía no terminó", ErrInvalidTransition)
	}
	return f.moveTo(Completed, now)
}

// Cancel cancela el vuelo. Solo puede la aerolínea dueña (RN-31). El slot lo libera
// Pistas al recibir "vuelo cancelado" (RN-23).
func (f *Flight) Cancel(airline string, now time.Time) error {
	if err := f.CheckOwner(airline); err != nil {
		return err
	}
	if err := f.moveTo(Cancelled, now); err != nil {
		return err
	}
	f.Slot = nil
	return nil
}

// EffectiveTime es el horario que muestra el tablero: el del bloque si el vuelo tiene
// slot, y el publicado si no (RN-38, RN-39).
func (f *Flight) EffectiveTime() time.Time {
	if f.Slot != nil {
		return f.Slot.BlockStart
	}
	return f.ScheduledAt
}

func (f *Flight) moveTo(to Status, now time.Time) error {
	if !CanTransition(f.Status, to, f.Type) {
		return fmt.Errorf("%w: de %s a %s para un %s", ErrInvalidTransition, f.Status, to, f.Type)
	}
	f.Status = to
	f.UpdatedAt = now
	return nil
}
