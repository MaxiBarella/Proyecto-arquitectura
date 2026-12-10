package domain

import (
	"errors"
	"testing"
	"time"
)

func hora(h, m int) time.Time {
	return time.Date(2026, 10, 23, h, m, 0, 0, time.UTC)
}

func TestInicioDeBloqueValido(t *testing.T) {
	casos := []struct {
		nombre string
		t      time.Time
		valido bool
	}{
		{"en punto", hora(14, 0), true},
		{"y cuarto", hora(14, 15), true},
		{"menos cuarto", hora(14, 45), true},
		{"minuto suelto", hora(14, 10), false},
		{"con segundos", hora(14, 15).Add(30 * time.Second), false},
		{"otra zona, mismo instante", hora(14, 15).In(time.FixedZone("ART", -3*3600)), true},
		{"vacío", time.Time{}, false},
	}
	for _, c := range casos {
		if got := InicioDeBloqueValido(c.t); got != c.valido {
			t.Errorf("%s: InicioDeBloqueValido = %v, se esperaba %v", c.nombre, got, c.valido)
		}
	}
}

func TestValidarPedido(t *testing.T) {
	bueno := PedidoDeSlot{VueloID: "v1", TipoOperacion: Arribo, PistaID: "05-23", InicioBloque: hora(10, 0)}
	if err := ValidarPedido(bueno); err != nil {
		t.Fatalf("un pedido completo no debería fallar: %v", err)
	}

	malos := map[string]func(p *PedidoDeSlot){
		"sin vuelo":      func(p *PedidoDeSlot) { p.VueloID = " " },
		"tipo inválido":  func(p *PedidoDeSlot) { p.TipoOperacion = "arribo" },
		"sin pista":      func(p *PedidoDeSlot) { p.PistaID = "" },
		"bloque partido": func(p *PedidoDeSlot) { p.InicioBloque = hora(10, 7) },
	}
	for nombre, romper := range malos {
		p := bueno
		romper(&p)
		var e ErrDatosInvalidos
		if err := ValidarPedido(p); !errors.As(err, &e) {
			t.Errorf("%s: se esperaba ErrDatosInvalidos, vino %v", nombre, err)
		}
	}
}

// La prioridad de los arribos: RN-11, RN-13 y RN-14.
func TestDecidir(t *testing.T) {
	arribo := &Slot{TipoOperacion: Arribo}
	despegue := &Slot{TipoOperacion: Despegue}
	casos := []struct {
		nombre   string
		pedido   TipoOperacion
		ocupante *Slot
		esperado Decision
	}{
		{"arribo pide un slot libre", Arribo, nil, Ocupar},
		{"despegue pide un slot libre", Despegue, nil, Ocupar},
		{"arribo pide el slot de un despegue: se lo queda (RN-11)", Arribo, despegue, Ceder},
		{"arribo pide el slot de otro arribo: gana el primero (RN-13)", Arribo, arribo, Rechazar},
		{"despegue pide el slot de otro despegue: gana el primero (RN-13)", Despegue, despegue, Rechazar},
		{"despegue pide el slot de un arribo: nunca quita (RN-14)", Despegue, arribo, Rechazar},
	}
	for _, c := range casos {
		if got := Decidir(c.pedido, c.ocupante); got != c.esperado {
			t.Errorf("%s: Decidir = %v, se esperaba %v", c.nombre, got, c.esperado)
		}
	}
}

func TestSlotsLibresCercanos(t *testing.T) {
	pistas := []Pista{{ID: "18-36", Abierta: true}, {ID: "05-23", Abierta: true}}
	pedido := SlotLibre{PistaID: "05-23", InicioBloque: hora(14, 0)}

	t.Run("primero el mismo horario en otra pista, después antes y después", func(t *testing.T) {
		ocupados := []Slot{{PistaID: "05-23", InicioBloque: hora(14, 0)}}
		got := SlotsLibresCercanos(pedido, pistas, ocupados, 3, 24*time.Hour, time.Time{}, time.Time{})
		esperado := []SlotLibre{
			{PistaID: "18-36", InicioBloque: hora(14, 0)},
			{PistaID: "05-23", InicioBloque: hora(13, 45)},
			{PistaID: "18-36", InicioBloque: hora(13, 45)},
		}
		compararLibres(t, got, esperado)
	})

	t.Run("saltea los ocupados y las pistas cerradas", func(t *testing.T) {
		conCerrada := []Pista{{ID: "05-23", Abierta: true}, {ID: "18-36", Abierta: false}}
		ocupados := []Slot{
			{PistaID: "05-23", InicioBloque: hora(14, 0)},
			{PistaID: "05-23", InicioBloque: hora(13, 45)},
		}
		got := SlotsLibresCercanos(pedido, conCerrada, ocupados, 3, 24*time.Hour, time.Time{}, time.Time{})
		esperado := []SlotLibre{
			{PistaID: "05-23", InicioBloque: hora(14, 15)},
			{PistaID: "05-23", InicioBloque: hora(13, 30)},
			{PistaID: "05-23", InicioBloque: hora(14, 30)},
		}
		compararLibres(t, got, esperado)
	})

	t.Run("no pasa del límite", func(t *testing.T) {
		soloUna := []Pista{{ID: "05-23", Abierta: true}}
		got := SlotsLibresCercanos(pedido, soloUna, nil, 3, 15*time.Minute, time.Time{}, time.Time{})
		if len(got) != 2 {
			t.Fatalf("con un límite de un bloque para cada lado hay 2 libres, vinieron %d: %v", len(got), got)
		}
	})

	// 23.18: con el horario publicado a las 14:00, no se sugiere nada que empiece antes.
	t.Run("solo desde el horario publicado", func(t *testing.T) {
		ocupados := []Slot{{PistaID: "05-23", InicioBloque: hora(14, 0)}}
		got := SlotsLibresCercanos(pedido, pistas, ocupados, 3, 24*time.Hour, hora(14, 0), time.Time{})
		esperado := []SlotLibre{
			{PistaID: "18-36", InicioBloque: hora(14, 0)},
			{PistaID: "05-23", InicioBloque: hora(14, 15)},
			{PistaID: "18-36", InicioBloque: hora(14, 15)},
		}
		compararLibres(t, got, esperado)
	})

	// 23.19: tampoco después del final de la ventana del vuelo.
	t.Run("solo dentro de la ventana", func(t *testing.T) {
		ocupados := []Slot{{PistaID: "05-23", InicioBloque: hora(14, 0)}, {PistaID: "18-36", InicioBloque: hora(14, 0)}}
		got := SlotsLibresCercanos(pedido, pistas, ocupados, 3, 24*time.Hour, hora(14, 0), hora(14, 15))
		esperado := []SlotLibre{
			{PistaID: "05-23", InicioBloque: hora(14, 15)},
			{PistaID: "18-36", InicioBloque: hora(14, 15)},
		}
		compararLibres(t, got, esperado)
	})

	t.Run("no ofrece el slot pedido aunque esté libre", func(t *testing.T) {
		got := SlotsLibresCercanos(pedido, pistas, nil, 3, 24*time.Hour, time.Time{}, time.Time{})
		for _, l := range got {
			if l.PistaID == pedido.PistaID && l.InicioBloque.Equal(pedido.InicioBloque) {
				t.Fatalf("ofreció el mismo slot que se pidió: %v", got)
			}
		}
	})
}

func compararLibres(t *testing.T, got, esperado []SlotLibre) {
	t.Helper()
	if len(got) != len(esperado) {
		t.Fatalf("vinieron %d libres, se esperaban %d: %v", len(got), len(esperado), got)
	}
	for i := range esperado {
		if got[i].PistaID != esperado[i].PistaID || !got[i].InicioBloque.Equal(esperado[i].InicioBloque) {
			t.Errorf("libre %d: vino pista %s a las %s, se esperaba pista %s a las %s", i,
				got[i].PistaID, got[i].InicioBloque.Format("15:04"),
				esperado[i].PistaID, esperado[i].InicioBloque.Format("15:04"))
		}
	}
}

// Pendiente 3 y 23.21: pierde el slot solo el próximo bloque; el que ya empezó lo conserva.
// 23.23: el primer bloque que empieza estrictamente después del final de la ventana.
func TestPrimerBloqueDespuesDe(t *testing.T) {
	casos := map[string]string{
		"2026-10-23T10:00:00Z": "2026-10-23T10:15:00Z", // ventana de un vuelo de las 6:00 (hora de Argentina)
		"2026-10-23T15:55:00Z": "2026-10-23T16:00:00Z", // de un vuelo publicado a las 11:55
		"2026-10-23T23:45:00Z": "2026-10-24T00:00:00Z",
	}
	for fin, esperado := range casos {
		t0, _ := time.Parse(time.RFC3339, fin)
		if got := PrimerBloqueDespuesDe(t0).Format(time.RFC3339); got != esperado {
			t.Errorf("después de %s: se esperaba %s, vino %s", fin, esperado, got)
		}
	}
}

func TestAfectadoPorCierre(t *testing.T) {
	ahora := time.Date(2026, 11, 11, 14, 5, 0, 0, time.UTC)
	hasta := ahora.Add(VentanaDeCierre)
	casos := []struct {
		inicio time.Time
		quiere bool
	}{
		{time.Date(2026, 11, 11, 14, 0, 0, 0, time.UTC), false},  // ya empezó
		{time.Date(2026, 11, 11, 13, 45, 0, 0, time.UTC), false}, // ya terminó
		{time.Date(2026, 11, 11, 14, 15, 0, 0, time.UTC), true},  // el próximo
		{time.Date(2026, 11, 11, 14, 30, 0, 0, time.UTC), false}, // el siguiente: lo conserva por ahora
	}
	for _, c := range casos {
		if got := AfectadoPorCierre(Slot{InicioBloque: c.inicio}, ahora, hasta); got != c.quiere {
			t.Errorf("bloque %s: %v, se esperaba %v", c.inicio.Format("15:04"), got, c.quiere)
		}
	}
}

// RN-25, RN-26, CA-21 y CA-22: el primer alternativo disponible de la lista.
func TestDestinoDelDesvio(t *testing.T) {
	lista := []Alternativo{
		{ICAO: "SAOU", Disponible: true},
		{ICAO: "SAAR", Disponible: true},
	}
	if got := DestinoDelDesvio(lista); got != "SAOU" {
		t.Errorf("con todos disponibles: %s, se esperaba SAOU", got)
	}
	lista[0].Disponible = false
	if got := DestinoDelDesvio(lista); got != "SAAR" {
		t.Errorf("con SAOU no disponible: %s, se esperaba SAAR", got)
	}
	lista[1].Disponible = false
	if got := DestinoDelDesvio(lista); got != "SAOU" {
		t.Errorf("sin ninguno disponible: %s, se esperaba el primero de la lista", got)
	}
}

// 23.7: el nombre de una pista sigue el formato real de los dos rumbos.
func TestValidarNombreDePista(t *testing.T) {
	validos := []string{"05-23", "18-36", "09-27", "01-19", "18L-36R", "05R-23L", "13C-31C"}
	for _, id := range validos {
		if err := ValidarNombreDePista(id); err != nil {
			t.Errorf("%s: tenía que ser válido, vino %v", id, err)
		}
	}
	invalidos := map[string]string{
		"PRUEBA99": "letras",
		"09-12":    "rumbos que no difieren en 18",
		"23-05":    "el mayor primero",
		"00-18":    "rumbo 00",
		"19-37":    "rumbo mayor a 36",
		"5-23":     "un solo dígito",
		"05/23":    "con barra",
		"05L-23L":  "letras que no se corresponden",
		"05L-23":   "letra en un solo extremo",
		"05l-23r":  "minúsculas",
		"05-23 ":   "espacio al final",
		"":         "vacío",
	}
	for id, motivo := range invalidos {
		var e ErrDatosInvalidos
		if err := ValidarNombreDePista(id); !errors.As(err, &e) {
			t.Errorf("%q (%s): se esperaba ErrDatosInvalidos, vino %v", id, motivo, err)
		}
	}
}

// 23.9: nunca quedan todos los alternativos no disponibles; el respaldo es el más cercano.
func TestRespaldoAlDeshabilitar(t *testing.T) {
	lista := func(disponibles ...bool) []Alternativo {
		icaos := []string{"SAOU", "SAAR", "SAME"}
		res := make([]Alternativo, len(disponibles))
		for i, d := range disponibles {
			res[i] = Alternativo{ICAO: icaos[i], Disponible: d}
		}
		return res
	}
	casos := []struct {
		nombre   string
		lista    []Alternativo
		icao     string
		respaldo string
		err      error
	}{
		{"queda otro disponible", lista(true, true, false), "SAAR", "", nil},
		{"el último no es San Luis: vuelve San Luis", lista(false, true, false), "SAAR", "SAOU", nil},
		{"el último es San Luis: no se puede", lista(true, false, false), "SAOU", "", ErrUltimoAlternativo},
		{"San Luis con otro disponible: se puede", lista(true, true, false), "SAOU", "", nil},
		{"no está en la lista", lista(true, true, true), "SACO", "", ErrAlternativoInexistente},
	}
	for _, c := range casos {
		respaldo, err := RespaldoAlDeshabilitar(c.lista, c.icao)
		if respaldo != c.respaldo || !errors.Is(err, c.err) {
			t.Errorf("%s: vino (%q, %v), se esperaba (%q, %v)", c.nombre, respaldo, err, c.respaldo, c.err)
		}
	}
}
