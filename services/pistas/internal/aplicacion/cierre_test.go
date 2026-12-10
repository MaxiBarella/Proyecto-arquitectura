package aplicacion

import (
	"context"
	"testing"
	"time"

	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/domain"
)

// conVuelosCadaQuinceMinutos arma 05-23 con un vuelo en cada uno de los cuatro bloques que siguen a
// "las 14:00" (catorce): un despegue a las 14:15, un arribo a las 14:30 y despegues a las 14:45 y
// a las 15:00. El reloj arranca a las 14:00.
func conVuelosCadaQuinceMinutos(t *testing.T) (*repoEnMemoria, *Pistas, *time.Time) {
	t.Helper()
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	for _, pd := range []domain.PedidoDeSlot{
		pedido("D1415", domain.Despegue, "05-23", catorce.Add(15*time.Minute)),
		pedido("A1430", domain.Arribo, "05-23", catorce.Add(30*time.Minute)),
		pedido("D1445", domain.Despegue, "05-23", catorce.Add(45*time.Minute)),
		pedido("D1500", domain.Despegue, "05-23", catorce.Add(time.Hour)),
	} {
		if _, err := p.Asignar(context.Background(), pd); err != nil {
			t.Fatal(err)
		}
	}
	repo.eventos = nil
	ahora := catorce
	p.reloj = func() time.Time { return ahora }
	return repo, p, &ahora
}

func conSlot(repo *repoEnMemoria) map[string]bool {
	res := map[string]bool{}
	for _, s := range repo.slots {
		res[s.VueloID] = true
	}
	return res
}

// 23.21: con una tormenta de 14:00 a 14:30 solo pierden el slot los vuelos que iban a operar con la
// pista cerrada (14:15 y 14:30); los de 14:45 y 15:00 salen como estaban.
func TestCierreSoloAfectaALosComprometidos(t *testing.T) {
	repo, p, ahora := conVuelosCadaQuinceMinutos(t)
	ctx := context.Background()
	revisar := func(hora time.Duration) {
		t.Helper()
		*ahora = catorce.Add(hora)
		if err := p.LiberarProximos(ctx); err != nil {
			t.Fatal(err)
		}
	}

	// 14:00: empieza la tormenta. Cae solo el próximo bloque, el de las 14:15.
	if err := p.ProcesarEvento(ctx, aptitud("m1", false)); err != nil {
		t.Fatal(err)
	}
	if s := conSlot(repo); s["D1415"] || !s["A1430"] || !s["D1445"] || !s["D1500"] {
		t.Fatalf("a las 14:00 solo tenía que perder el slot el de las 14:15: %v", s)
	}

	// 14:05: sigue la tormenta; el de las 14:30 todavía no está por operar.
	revisar(5 * time.Minute)
	if s := conSlot(repo); !s["A1430"] {
		t.Fatalf("a las 14:05 el de las 14:30 todavía conserva el slot: %v", s)
	}

	// 14:15: sigue la tormenta; el arribo de las 14:30 se desvía.
	revisar(15 * time.Minute)
	if d := liberados(repo.eventos)["A1430"]; d == nil || *d != "SAOU" {
		t.Fatalf("a las 14:15 el arribo de las 14:30 tenía que desviarse a San Luis: %v", liberados(repo.eventos))
	}

	// 14:30: se levanta la tormenta. Los de 14:45 y 15:00 no se ven comprometidos.
	*ahora = catorce.Add(30 * time.Minute)
	if err := p.ProcesarEvento(ctx, aptitud("m2", true)); err != nil {
		t.Fatal(err)
	}
	revisar(31 * time.Minute)
	revisar(46 * time.Minute)
	if s := conSlot(repo); !s["D1445"] || !s["D1500"] {
		t.Errorf("con la pista abierta, los de 14:45 y 15:00 conservan el slot: %v", s)
	}
}

// 23.21: el operador que cierra a mano libera lo mismo que la tormenta: solo el próximo bloque.
func TestCierreDelOperadorSoloAfectaAlProximo(t *testing.T) {
	repo, p, _ := conVuelosCadaQuinceMinutos(t)
	if _, err := p.CerrarPista(context.Background(), "05-23"); err != nil {
		t.Fatal(err)
	}
	if s := conSlot(repo); s["D1415"] || !s["A1430"] || !s["D1445"] || !s["D1500"] {
		t.Errorf("solo tenía que perder el slot el de las 14:15: %v", s)
	}
}
