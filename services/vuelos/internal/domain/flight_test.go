package domain

import (
	"errors"
	"testing"
	"time"
)

var (
	now     = time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)
	block   = time.Date(2026, 10, 23, 14, 30, 0, 0, time.UTC)
	slot05  = Slot{RunwayID: "05-23", BlockStart: block}
	allStat = []Status{PendingSlot, Scheduled, Delayed, Completed, Diverted, Cancelled}
)

func departureData() NewFlightData {
	return NewFlightData{
		Number:      "1550",
		Type:        Departure,
		Origin:      "Córdoba",
		Destination: "Buenos Aires",
		ScheduledAt: block,
	}
}

func arrivalData() NewFlightData {
	return NewFlightData{
		Number:      "4021",
		Type:        Arrival,
		Origin:      "Santiago",
		Destination: "Córdoba",
		ScheduledAt: block,
	}
}

func newFlight(t *testing.T, d NewFlightData, status Status) *Flight {
	t.Helper()
	f, err := NewFlight("id-1", "AR", d, now)
	if err != nil {
		t.Fatalf("NewFlight: %v", err)
	}
	f.Status = status
	if status == Scheduled {
		s := slot05
		f.Slot = &s
	}
	return f
}

// La tabla completa de la sección 6 del SPEC: cada par de estados, para cada tipo.
func TestCanTransition(t *testing.T) {
	valid := map[FlightType]map[[2]Status]bool{
		Departure: {
			{PendingSlot, Scheduled}: true,
			{PendingSlot, Cancelled}: true,
			{Scheduled, Delayed}:     true,
			{Scheduled, Completed}:   true,
			{Scheduled, Cancelled}:   true,
			{Delayed, Scheduled}:     true,
			{Delayed, Cancelled}:     true,
		},
		Arrival: {
			{PendingSlot, Scheduled}: true,
			{PendingSlot, Cancelled}: true,
			{Scheduled, Diverted}:    true,
			{Scheduled, Completed}:   true,
			{Scheduled, Cancelled}:   true,
			{Delayed, Cancelled}:     true,
		},
	}
	for typ, pairs := range valid {
		for _, from := range allStat {
			for _, to := range allStat {
				want := pairs[[2]Status{from, to}]
				if got := CanTransition(from, to, typ); got != want {
					t.Errorf("%s de %s a %s: got %v, want %v", typ, from, to, got, want)
				}
			}
		}
	}
}

func TestNewFlight(t *testing.T) {
	f, err := NewFlight("id-1", "AR", departureData(), now)
	if err != nil {
		t.Fatalf("NewFlight: %v", err)
	}
	if f.Status != PendingSlot || f.Slot != nil {
		t.Errorf("un vuelo nuevo tiene que quedar pendiente y sin slot (RN-06), got %s %v", f.Status, f.Slot)
	}
	if f.Number != "AR1550" {
		t.Errorf("el número tiene que llevar adelante el código de la aerolínea (23.11), got %s", f.Number)
	}

	if _, err := NewFlight("id-2", "LA", arrivalData(), now); err != nil {
		t.Errorf("arribo válido: %v", err)
	}
}

func TestNewFlightRejectsInvalidData(t *testing.T) {
	cases := map[string]func(*NewFlightData){
		"número de vuelo inválido":             func(d *NewFlightData) { d.Number = "ar-1550" },
		"número con el código de la aerolínea": func(d *NewFlightData) { d.Number = "AR1550" }, // 23.11
		"número de otra aerolínea":             func(d *NewFlightData) { d.Number = "LA1550" },
		"número con letras":                    func(d *NewFlightData) { d.Number = "15A0" },
		"número de más de 4 cifras":            func(d *NewFlightData) { d.Number = "15500" },
		"número vacío":                         func(d *NewFlightData) { d.Number = "" },
		"tipo inválido":                        func(d *NewFlightData) { d.Type = "transit" },
		"sin destino":                          func(d *NewFlightData) { d.Destination = " " },
		"sin horario":                          func(d *NewFlightData) { d.ScheduledAt = time.Time{} },
		"despegue que no sale de acá":          func(d *NewFlightData) { d.Origin = "Rosario" },
		"arribo que no llega acá":              func(d *NewFlightData) { d.Type = Arrival },
		"despegue con origen en blanco":        func(d *NewFlightData) { d.Origin = "" },
		"origen igual al destino":              func(d *NewFlightData) { d.Destination = "cordoba" },             // RN-40, CA-34
		"horario en el pasado":                 func(d *NewFlightData) { d.ScheduledAt = now.Add(-time.Minute) }, // RN-41, CA-35
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			d := departureData()
			change(&d)
			if _, err := NewFlight("id-1", "AR", d, now); !errors.Is(err, ErrInvalidFlight) {
				t.Errorf("got %v, want ErrInvalidFlight", err)
			}
		})
	}

	if _, err := NewFlight("id-1", "", departureData(), now); !errors.Is(err, ErrInvalidFlight) {
		t.Errorf("sin aerolínea: got %v, want ErrInvalidFlight", err)
	}
}

func TestNewFlightAcceptsScheduleRightNow(t *testing.T) {
	d := departureData()
	d.ScheduledAt = now
	if _, err := NewFlight("id-1", "AR", d, now); err != nil {
		t.Errorf("un horario igual al momento de publicar no está en el pasado: %v", err)
	}
}

func TestNewFlightAcceptsHomeCityWrittenAnyWay(t *testing.T) {
	for _, city := range []string{"CÓRDOBA", "Cordoba", "cordoba", " córdoba "} {
		d := departureData()
		d.Origin = city
		f, err := NewFlight("id-1", "AR", d, now)
		if err != nil {
			t.Errorf("%q: got %v", city, err)
			continue
		}
		if f.Origin != HomeCity {
			t.Errorf("%q: se tiene que guardar como %q, got %q", city, HomeCity, f.Origin)
		}
	}
}

func TestValidateSlot(t *testing.T) {
	if err := ValidateSlot(slot05); err != nil {
		t.Errorf("slot válido: %v", err)
	}
	if err := ValidateSlot(Slot{RunwayID: "05-23", BlockStart: block.Add(7 * time.Minute)}); !errors.Is(err, ErrInvalidFlight) {
		t.Errorf("bloque fuera de un múltiplo de 15 minutos: got %v", err)
	}
	if err := ValidateSlot(Slot{BlockStart: block}); !errors.Is(err, ErrInvalidFlight) {
		t.Errorf("sin pista: got %v", err)
	}
	if err := ValidateSlot(Slot{RunwayID: "05-23"}); !errors.Is(err, ErrInvalidFlight) {
		t.Errorf("sin bloque: got %v", err)
	}
	// 11:30 en Córdoba (UTC-3) es 14:30 UTC: tiene que valer igual.
	cordoba := time.FixedZone("ART", -3*60*60)
	if err := ValidateSlot(Slot{RunwayID: "05-23", BlockStart: block.In(cordoba)}); err != nil {
		t.Errorf("bloque en otra zona horaria: %v", err)
	}
}

func TestCanRequestSlot(t *testing.T) {
	cases := []struct {
		status Status
		ok     bool
	}{
		{PendingSlot, true},
		{Delayed, true},
		{Scheduled, false}, // RN-28
		{Completed, false},
		{Diverted, false},
		{Cancelled, false},
	}
	for _, c := range cases {
		f := newFlight(t, departureData(), c.status)
		err := f.CanRequestSlot()
		if c.ok && err != nil {
			t.Errorf("%s: got %v, want nil", c.status, err)
		}
		if !c.ok && !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s: got %v, want ErrInvalidTransition", c.status, err)
		}
	}
}

func TestAssignSlot(t *testing.T) {
	later := now.Add(time.Minute)
	f := newFlight(t, departureData(), PendingSlot)
	if err := f.AssignSlot(slot05, later); err != nil {
		t.Fatalf("AssignSlot: %v", err)
	}
	if f.Status != Scheduled || f.Slot == nil || *f.Slot != slot05 || !f.UpdatedAt.Equal(later) {
		t.Errorf("el vuelo tiene que quedar programado con el slot (CA-02), got %s %v", f.Status, f.Slot)
	}

	// Un despegue demorado vuelve a programado con un slot nuevo (RN-19, CA-14).
	d := newFlight(t, departureData(), Delayed)
	d.LostBlockStart = block
	if err := d.AssignSlot(slot05, later); err != nil || d.Status != Scheduled || !d.LostBlockStart.IsZero() {
		t.Errorf("demorado: got %s, %v, bloque perdido %v", d.Status, err, d.LostBlockStart)
	}

	// Un vuelo cancelado no recibe slot (CA-15).
	c := newFlight(t, departureData(), Cancelled)
	if err := c.AssignSlot(slot05, later); !errors.Is(err, ErrInvalidTransition) || c.Slot != nil {
		t.Errorf("cancelado: got %v, slot %v", err, c.Slot)
	}
}

func TestLoseSlotToArrival(t *testing.T) {
	f := newFlight(t, departureData(), Scheduled)
	if err := f.LoseSlotToArrival(now); err != nil {
		t.Fatalf("LoseSlotToArrival: %v", err)
	}
	if f.Status != Delayed || f.Slot != nil {
		t.Errorf("el despegue tiene que quedar demorado y sin slot (CA-07), got %s %v", f.Status, f.Slot)
	}
	if !f.LostBlockStart.Equal(block) {
		t.Errorf("tiene que guardar el bloque que perdió (23.20), got %v", f.LostBlockStart)
	}

	// Un arribo nunca cede su slot (RN-13).
	a := newFlight(t, arrivalData(), Scheduled)
	if err := a.LoseSlotToArrival(now); !errors.Is(err, ErrInvalidTransition) || a.Status != Scheduled {
		t.Errorf("arribo: got %v, %s", err, a.Status)
	}
}

func TestReleaseByClosure(t *testing.T) {
	d := newFlight(t, departureData(), Scheduled)
	if err := d.ReleaseByClosure("", now); err != nil {
		t.Fatalf("despegue: %v", err)
	}
	if d.Status != Delayed || d.Slot != nil {
		t.Errorf("el despegue tiene que quedar demorado y sin slot (CA-12), got %s %v", d.Status, d.Slot)
	}
	if !d.LostBlockStart.Equal(block) {
		t.Errorf("tiene que guardar el bloque que perdió (23.20), got %v", d.LostBlockStart)
	}

	a := newFlight(t, arrivalData(), Scheduled)
	if err := a.ReleaseByClosure("SAOU", now); err != nil {
		t.Fatalf("arribo: %v", err)
	}
	if a.Status != Diverted || a.DivertedTo != "SAOU" {
		t.Errorf("el arribo tiene que quedar desviado a SAOU (CA-13, CA-21), got %s %q", a.Status, a.DivertedTo)
	}

	bad := newFlight(t, arrivalData(), Scheduled)
	if err := bad.ReleaseByClosure("", now); !errors.Is(err, ErrInvalidFlight) || bad.Status != Scheduled {
		t.Errorf("arribo sin alternativo: got %v, %s", err, bad.Status)
	}

	pending := newFlight(t, departureData(), PendingSlot)
	if err := pending.ReleaseByClosure("", now); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("vuelo sin slot: got %v", err)
	}
}

func TestComplete(t *testing.T) {
	f := newFlight(t, departureData(), Scheduled)
	if err := f.Complete(block.Add(10 * time.Minute)); !errors.Is(err, ErrInvalidTransition) || f.Status != Scheduled {
		t.Errorf("antes de que termine el bloque: got %v, %s", err, f.Status)
	}
	if err := f.Complete(block.Add(BlockDuration)); err != nil || f.Status != Completed {
		t.Errorf("al terminar el bloque (CA-27): got %v, %s", err, f.Status)
	}

	// Sin slot no se finaliza.
	for _, s := range []Status{PendingSlot, Delayed} {
		p := newFlight(t, departureData(), s)
		if err := p.Complete(block.Add(time.Hour)); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s: got %v", s, err)
		}
	}
}

func TestCancel(t *testing.T) {
	for _, s := range []Status{PendingSlot, Scheduled, Delayed} {
		f := newFlight(t, departureData(), s)
		if err := f.Cancel("AR", now); err != nil {
			t.Errorf("%s: %v", s, err)
		}
		if f.Status != Cancelled || f.Slot != nil {
			t.Errorf("%s: tiene que quedar cancelado y sin slot (CA-17), got %s %v", s, f.Status, f.Slot)
		}
	}

	// Otra aerolínea no lo cancela (RN-31, CA-26).
	other := newFlight(t, departureData(), Scheduled)
	if err := other.Cancel("FO", now); !errors.Is(err, ErrNotOwner) || other.Status != Scheduled {
		t.Errorf("otra aerolínea: got %v, %s", err, other.Status)
	}

	// Los estados finales no se cancelan, tampoco un arribo desviado (CA-15).
	for _, s := range []Status{Completed, Diverted, Cancelled} {
		f := newFlight(t, arrivalData(), s)
		if err := f.Cancel("AR", now); !errors.Is(err, ErrInvalidTransition) || f.Status != s {
			t.Errorf("%s: got %v, %s", s, err, f.Status)
		}
	}
}

func TestEffectiveTime(t *testing.T) {
	f := newFlight(t, departureData(), PendingSlot)
	if !f.EffectiveTime().Equal(block) {
		t.Errorf("sin slot vale el horario publicado, got %v", f.EffectiveTime())
	}

	// Publicado para las 14:30 y con el bloque de las 18:00 (CA-33).
	evening := Slot{RunwayID: "18-36", BlockStart: time.Date(2026, 10, 23, 18, 0, 0, 0, time.UTC)}
	if err := f.AssignSlot(evening, now); err != nil {
		t.Fatalf("AssignSlot: %v", err)
	}
	if !f.EffectiveTime().Equal(evening.BlockStart) {
		t.Errorf("con slot vale el horario del bloque, got %v", f.EffectiveTime())
	}
}

// 23.15: el nombre de la ciudad se guarda con la primera letra de cada palabra en mayúscula,
// salvo los conectores.
func TestCityName(t *testing.T) {
	casos := map[string]string{
		"buenos aires":            "Buenos Aires",
		"  BUENOS   aires ":       "Buenos Aires",
		"rio de janeiro":          "Rio de Janeiro",
		"SAN CARLOS DE BARILOCHE": "San Carlos de Bariloche",
		"santiago de chile":       "Santiago de Chile",
		"são paulo":               "São Paulo",
		"ñuñoa":                   "Ñuñoa",
		"de la plata":             "De la Plata",
		"córdoba":                 "Córdoba",
	}
	for entrada, esperado := range casos {
		if got := CityName(entrada); got != esperado {
			t.Errorf("CityName(%q) = %q, se esperaba %q", entrada, got, esperado)
		}
	}
	d := departureData()
	d.Destination = "buenos aires"
	f, err := NewFlight("id-1", "AR", d, now)
	if err != nil || f.Destination != "Buenos Aires" {
		t.Errorf("el destino tenía que guardarse como Buenos Aires: %+v %v", f, err)
	}
}

// 23.18 y 23.19: desde y hasta cuándo puede empezar el bloque que se pide.
func TestSlotWindow(t *testing.T) {
	pending := newFlight(t, departureData(), PendingSlot) // publicado para block, a las 14:30 UTC
	// Un despegue publicado para block que perdió su slot de dos días después.
	lostBlock := block.Add(48 * time.Hour)
	lost := newFlight(t, departureData(), Delayed)
	lost.LostBlockStart = lostBlock
	cases := []struct {
		name  string
		f     *Flight
		now   time.Time
		block time.Time
		ok    bool
	}{
		{"pendiente, el horario publicado", pending, now, block, true},
		{"pendiente, una hora después", pending, now, block.Add(time.Hour), true},
		{"pendiente, antes del horario", pending, now, block.Add(-15 * time.Minute), false},
		{"pendiente, más de una hora después", pending, now, block.Add(75 * time.Minute), false},
		{"pendiente, un bloque que ya empezó", pending, block.Add(20 * time.Minute), block.Add(15 * time.Minute), false},
		{"pendiente, después de ahora dentro de la hora", pending, block.Add(20 * time.Minute), block.Add(30 * time.Minute), true},
		{"pendiente, pasó la hora para pedir", pending, block.Add(2 * time.Hour), block.Add(2 * time.Hour), false},
		// 23.20: el demorado cuenta desde el bloque que perdió, aunque sea de otro día.
		{"demorado, el bloque que perdió", lost, now, lostBlock, true},
		{"demorado, seis horas después del que perdió", lost, now, lostBlock.Add(6 * time.Hour), true},
		{"demorado, antes del que perdió", lost, now, lostBlock.Add(-15 * time.Minute), false},
		{"demorado, más de seis horas después del que perdió", lost, now, lostBlock.Add(6*time.Hour + 15*time.Minute), false},
		{"demorado, un bloque que ya empezó", lost, lostBlock.Add(time.Hour), lostBlock.Add(45 * time.Minute), false},
		{"demorado, pasaron las seis horas", lost, lostBlock.Add(7 * time.Hour), lostBlock.Add(7 * time.Hour), false},
		// Sin el bloque perdido guardado (un vuelo de antes de la 23.20), desde ahora.
		{"demorado sin bloque perdido, seis horas desde ahora", newFlight(t, departureData(), Delayed), block.Add(time.Hour), block.Add(7 * time.Hour), true},
		{"demorado sin bloque perdido, más de seis horas", newFlight(t, departureData(), Delayed), block.Add(time.Hour), block.Add(7*time.Hour + 15*time.Minute), false},
		{"demorado sin bloque perdido, un bloque que ya empezó", newFlight(t, departureData(), Delayed), block.Add(time.Hour), block.Add(45 * time.Minute), false},
	}
	for _, c := range cases {
		err := c.f.CheckSlotWindow(Slot{RunwayID: "05-23", BlockStart: c.block}, c.now)
		if c.ok != (err == nil) || (err != nil && !errors.Is(err, ErrSlotOutOfWindow)) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}
