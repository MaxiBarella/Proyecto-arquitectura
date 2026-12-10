package aplicacion

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/domain"
	"github.com/MaxiBarella/Proyecto-arquitectura/services/pistas/internal/ports"
)

// repoEnMemoria implementa ports.Repositorio sin base de datos. Cada transacción trabaja sobre una
// copia y solo se aplica si termina sin error, como una transacción real.
type repoEnMemoria struct {
	pistas       []domain.Pista
	clima        domain.EstadoClima
	alternativos []domain.Alternativo
	slots        []domain.Slot
	eventos      []domain.Evento
	procesados   map[string]bool
	proximoID    int64
	conflictos   int // cuántas veces Ocupar va a fallar con ErrConflicto antes de funcionar
	// fotoVieja hace que SlotDelVuelo no vea los slots, como una lectura sin bloqueo que todavía no
	// ve lo que guardó un pedido simultáneo.
	fotoVieja bool
}

func nuevoRepo() *repoEnMemoria {
	return &repoEnMemoria{
		pistas: []domain.Pista{
			{ID: "05-23", Abierta: true},
			{ID: "18-36", Abierta: true},
		},
		clima: domain.EstadoClima{ConDatos: true},
		alternativos: []domain.Alternativo{
			{ICAO: "SAOU", Nombre: "San Luis", Disponible: true},
			{ICAO: "SAAR", Nombre: "Rosario", Disponible: true},
		},
	}
}

func (r *repoEnMemoria) EnTransaccion(ctx context.Context, fn func(context.Context, ports.Transaccion) error) error {
	tx := &txEnMemoria{
		repo:       r,
		pistas:     append([]domain.Pista(nil), r.pistas...),
		clima:      r.clima,
		slots:      append([]domain.Slot(nil), r.slots...),
		eventos:    append([]domain.Evento(nil), r.eventos...),
		procesados: map[string]bool{},
		id:         r.proximoID,
	}
	for k := range r.procesados {
		tx.procesados[k] = true
	}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	r.slots, r.eventos, r.procesados, r.proximoID = tx.slots, tx.eventos, tx.procesados, tx.id
	r.pistas, r.clima = tx.pistas, tx.clima
	return nil
}

func (r *repoEnMemoria) Pistas(context.Context) ([]domain.Pista, error) { return r.pistas, nil }

func (r *repoEnMemoria) Alternativos(context.Context) ([]domain.Alternativo, error) {
	return r.alternativos, nil
}

func (r *repoEnMemoria) ClimaActual(context.Context) (domain.EstadoClima, error) { return r.clima, nil }

func (r *repoEnMemoria) SlotsOcupados(_ context.Context, desde, hasta time.Time) ([]domain.Slot, error) {
	return filtrar(r.slots, desde, hasta), nil
}

type txEnMemoria struct {
	repo       *repoEnMemoria
	pistas     []domain.Pista
	clima      domain.EstadoClima
	slots      []domain.Slot
	eventos    []domain.Evento
	procesados map[string]bool
	id         int64
}

func (t *txEnMemoria) MarcarProcesado(_ context.Context, mensajeID string) (bool, error) {
	if t.procesados[mensajeID] {
		return false, nil
	}
	t.procesados[mensajeID] = true
	return true, nil
}

func (t *txEnMemoria) Pistas(context.Context) ([]domain.Pista, error) { return t.pistas, nil }

func (t *txEnMemoria) PistasConBloqueo(context.Context) ([]domain.Pista, error) {
	return append([]domain.Pista(nil), t.pistas...), nil
}

func (t *txEnMemoria) GuardarPista(_ context.Context, p domain.Pista) error {
	for i := range t.pistas {
		if t.pistas[i].ID == p.ID {
			t.pistas[i] = p
		}
	}
	return nil
}

func (t *txEnMemoria) SlotsDePista(_ context.Context, pistaID string) ([]domain.Slot, error) {
	var res []domain.Slot
	for _, s := range t.slots {
		if s.PistaID == pistaID {
			res = append(res, s)
		}
	}
	return res, nil
}

func (t *txEnMemoria) Alternativos(context.Context) ([]domain.Alternativo, error) {
	return t.repo.alternativos, nil
}

func (t *txEnMemoria) ClimaActual(context.Context) (domain.EstadoClima, error) { return t.clima, nil }

func (t *txEnMemoria) CrearPista(_ context.Context, p domain.Pista) error {
	for _, o := range t.pistas {
		if o.ID == p.ID {
			return domain.ErrPistaYaExiste
		}
	}
	t.pistas = append(t.pistas, p)
	return nil
}

func (t *txEnMemoria) AlternativosConBloqueo(context.Context) ([]domain.Alternativo, error) {
	return t.repo.alternativos, nil
}

// GuardarAlternativo cambia la lista del repositorio directo: alcanza para los tests, que no
// deshacen estos cambios.
func (t *txEnMemoria) GuardarAlternativo(_ context.Context, icao string, disponible bool) (domain.Alternativo, error) {
	for i, a := range t.repo.alternativos {
		if a.ICAO == icao {
			t.repo.alternativos[i].Disponible = disponible
			return t.repo.alternativos[i], nil
		}
	}
	return domain.Alternativo{}, domain.ErrAlternativoInexistente
}

func (t *txEnMemoria) Clima(context.Context) (domain.EstadoClima, error) { return t.clima, nil }

func (t *txEnMemoria) GuardarClima(_ context.Context, c domain.EstadoClima) error {
	t.clima = c
	return nil
}

func (t *txEnMemoria) SlotsOcupados(_ context.Context, desde, hasta time.Time) ([]domain.Slot, error) {
	return filtrar(t.slots, desde, hasta), nil
}

func (t *txEnMemoria) Pista(_ context.Context, id string) (domain.Pista, error) {
	for _, p := range t.pistas {
		if p.ID == id {
			return p, nil
		}
	}
	return domain.Pista{}, domain.ErrPistaInexistente
}

func (t *txEnMemoria) SlotDelVuelo(_ context.Context, vueloID string) (*domain.Slot, error) {
	if t.repo.fotoVieja {
		return nil, nil
	}
	for _, s := range t.slots {
		if s.VueloID == vueloID {
			return &s, nil
		}
	}
	return nil, nil
}

func (t *txEnMemoria) OcupanteConBloqueo(_ context.Context, pistaID string, inicio time.Time) (*domain.Slot, error) {
	for _, s := range t.slots {
		if s.MismoLugar(pistaID, inicio) {
			return &s, nil
		}
	}
	return nil, nil
}

func (t *txEnMemoria) Ocupar(_ context.Context, s *domain.Slot) error {
	if t.repo.conflictos > 0 {
		t.repo.conflictos--
		return ports.ErrConflicto
	}
	for _, o := range t.slots {
		if o.MismoLugar(s.PistaID, s.InicioBloque) || o.VueloID == s.VueloID {
			return ports.ErrConflicto
		}
	}
	t.id++
	s.ID = t.id
	t.slots = append(t.slots, *s)
	return nil
}

func (t *txEnMemoria) Liberar(_ context.Context, slotID int64) error {
	for i, s := range t.slots {
		if s.ID == slotID {
			t.slots = append(t.slots[:i], t.slots[i+1:]...)
			return nil
		}
	}
	return nil
}

func (t *txEnMemoria) GuardarEvento(_ context.Context, e domain.Evento) error {
	t.eventos = append(t.eventos, e)
	return nil
}

func filtrar(slots []domain.Slot, desde, hasta time.Time) []domain.Slot {
	var res []domain.Slot
	for _, s := range slots {
		if !s.InicioBloque.Before(desde) && s.InicioBloque.Before(hasta) {
			res = append(res, s)
		}
	}
	return res
}

var catorce = time.Date(2026, 10, 23, 17, 0, 0, 0, time.UTC)

func pedido(vuelo string, tipo domain.TipoOperacion, pista string, inicio time.Time) domain.PedidoDeSlot {
	return domain.PedidoDeSlot{VueloID: vuelo, TipoOperacion: tipo, PistaID: pista, InicioBloque: inicio}
}

func tiposDeEvento(eventos []domain.Evento) []string {
	var tipos []string
	for _, e := range eventos {
		tipos = append(tipos, e.Tipo)
	}
	return tipos
}

// CA-02: un slot libre se asigna y se guarda "slot.asignado" en la misma transacción.
func TestAsignarSlotLibre(t *testing.T) {
	repo := nuevoRepo()
	ctx := ConTraza(context.Background(), "traza-1", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

	res, err := NuevoPistas(repo).Asignar(ctx, pedido("AR1550", domain.Despegue, "05-23", catorce))
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if res.YaAsignado || res.VueloDesplazadoID != "" || res.Slot.ID == 0 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if len(repo.eventos) != 1 || repo.eventos[0].Tipo != domain.EventoSlotAsignado {
		t.Fatalf("se esperaba un slot.asignado, vino %v", tiposDeEvento(repo.eventos))
	}
	if repo.eventos[0].CorrelacionID != "traza-1" {
		t.Fatalf("el evento tiene que llevar la correlación del pedido, vino %q", repo.eventos[0].CorrelacionID)
	}
	if repo.eventos[0].TraceParent != "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" {
		t.Fatalf("el evento tiene que guardar la traza del pedido (11.6), vino %q", repo.eventos[0].TraceParent)
	}
}

// CA-06 y 4.6: repetir el mismo pedido no ocupa otro slot ni publica de nuevo.
func TestPedidoRepetidoEsIdempotente(t *testing.T) {
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	primero, _ := p.Asignar(context.Background(), pedido("AR1550", domain.Despegue, "05-23", catorce))

	segundo, err := p.Asignar(context.Background(), pedido("AR1550", domain.Despegue, "05-23", catorce))
	if err != nil {
		t.Fatalf("el pedido repetido no debería fallar: %v", err)
	}
	if !segundo.YaAsignado || segundo.Slot.ID != primero.Slot.ID {
		t.Fatalf("se esperaba el mismo slot marcado como ya asignado: %+v", segundo)
	}
	if len(repo.slots) != 1 || len(repo.eventos) != 1 {
		t.Fatalf("se esperaba 1 slot y 1 evento, hay %d y %d", len(repo.slots), len(repo.eventos))
	}
}

// CA-06: la copia simultánea de un pedido que no llega a ver el slot del vuelo, pero lo encuentra
// ocupando el slot pedido, es un pedido repetido y no un rechazo.
func TestCopiaSimultaneaDelMismoPedido(t *testing.T) {
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	_, _ = p.Asignar(context.Background(), pedido("AR1550", domain.Arribo, "05-23", catorce))
	repo.fotoVieja = true

	res, err := p.Asignar(context.Background(), pedido("AR1550", domain.Arribo, "05-23", catorce))
	if err != nil || !res.YaAsignado {
		t.Fatalf("se esperaba el slot ya asignado, vino %+v, %v", res, err)
	}
	if len(repo.eventos) != 1 {
		t.Fatalf("no tiene que publicar de nuevo: hay %d eventos", len(repo.eventos))
	}
}

// RN-28: un vuelo con slot no puede pedir otro.
func TestVueloConSlotNoPidaOtro(t *testing.T) {
	p := NuevoPistas(nuevoRepo())
	_, _ = p.Asignar(context.Background(), pedido("AR1550", domain.Despegue, "05-23", catorce))

	_, err := p.Asignar(context.Background(), pedido("AR1550", domain.Despegue, "18-36", catorce))
	if !errors.Is(err, domain.ErrVueloConSlot) {
		t.Fatalf("se esperaba ErrVueloConSlot, vino %v", err)
	}
}

// CA-03: un despegue no le quita el slot a nadie, y recibe los libres más cercanos.
func TestDespegueRechazadoConLibresCercanos(t *testing.T) {
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	_, _ = p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))

	_, err := p.Asignar(context.Background(), pedido("LA2000", domain.Despegue, "05-23", catorce))
	var ocupado domain.ErrSlotOcupado
	if !errors.As(err, &ocupado) {
		t.Fatalf("se esperaba ErrSlotOcupado, vino %v", err)
	}
	if len(ocupado.Libres) != domain.CantidadDeLibresCercanos {
		t.Fatalf("se esperaban %d libres, vinieron %d", domain.CantidadDeLibresCercanos, len(ocupado.Libres))
	}
	if l := ocupado.Libres[0]; l.PistaID != "18-36" || !l.InicioBloque.Equal(catorce) {
		t.Fatalf("el más cercano es la pista 18-36 a la misma hora, vino %+v", l)
	}
	if repo.slots[0].VueloID != "AR1000" {
		t.Fatalf("el slot tiene que seguir con su vuelo original")
	}
}

// ventanaDeUnaHora es el pedido de un vuelo publicado a las 14:00 (hora de Argentina), que puede
// pedir de las 14:00 a las 15:00 (RN-38).
func ventanaDeUnaHora(vuelo string, tipo domain.TipoOperacion) domain.PedidoDeSlot {
	p := pedido(vuelo, tipo, "05-23", catorce)
	p.NoAntesDe, p.NoDespuesDe = catorce, catorce.Add(time.Hour)
	return p
}

// ocuparVentana llena con arribos los 10 slots de las 14:00 a las 15:00, en las dos pistas, salvo
// los que se indiquen.
func ocuparVentana(t *testing.T, p *Pistas, salvo ...domain.SlotLibre) {
	t.Helper()
	n := 0
	for inicio := catorce; !inicio.After(catorce.Add(time.Hour)); inicio = inicio.Add(domain.DuracionBloque) {
		for _, pista := range []string{"05-23", "18-36"} {
			libre := false
			for _, s := range salvo {
				libre = libre || (s.PistaID == pista && s.InicioBloque.Equal(inicio))
			}
			if libre {
				continue
			}
			n++
			if _, err := p.Asignar(context.Background(), pedido(fmt.Sprintf("AR%d", n), domain.Arribo, pista, inicio)); err != nil {
				t.Fatalf("no se pudo ocupar %s %s: %v", pista, inicio, err)
			}
		}
	}
}

// RN-09, 23.24: si en la ventana del vuelo no queda ningún libre, se informan los primeros de
// después, empezando por el primer bloque posterior a la ventana.
func TestVentanaLlenaInformaLosLibresDeDespues(t *testing.T) {
	p := NuevoPistas(nuevoRepo())
	ocuparVentana(t, p)
	// El primero de después en la 05-23 también está ocupado: no se sugiere.
	_, _ = p.Asignar(context.Background(), pedido("AR99", domain.Arribo, "05-23", catorce.Add(75*time.Minute)))

	_, err := p.Asignar(context.Background(), ventanaDeUnaHora("LA2000", domain.Despegue))
	var ocupado domain.ErrSlotOcupado
	if !errors.As(err, &ocupado) {
		t.Fatalf("se esperaba ErrSlotOcupado, vino %v", err)
	}
	if len(ocupado.Libres) != 0 {
		t.Fatalf("en la ventana no hay libres, vinieron %v", ocupado.Libres)
	}
	quince15, quince30 := catorce.Add(75*time.Minute), catorce.Add(90*time.Minute)
	esperados := []domain.SlotLibre{
		{PistaID: "18-36", InicioBloque: quince15},
		{PistaID: "05-23", InicioBloque: quince30},
		{PistaID: "18-36", InicioBloque: quince30},
	}
	if len(ocupado.Posteriores) != len(esperados) {
		t.Fatalf("se esperaban %v, vinieron %v", esperados, ocupado.Posteriores)
	}
	for i, e := range esperados {
		if l := ocupado.Posteriores[i]; l.PistaID != e.PistaID || !l.InicioBloque.Equal(e.InicioBloque) {
			t.Fatalf("posterior %d: se esperaba %+v, vino %+v", i, e, l)
		}
	}
}

// 23.24: si en la ventana queda aunque sea un libre, se sugiere ese y no los de después.
func TestVentanaConUnLibreNoInformaLosDeDespues(t *testing.T) {
	p := NuevoPistas(nuevoRepo())
	ultimo := domain.SlotLibre{PistaID: "18-36", InicioBloque: catorce.Add(time.Hour)}
	ocuparVentana(t, p, ultimo)

	_, err := p.Asignar(context.Background(), ventanaDeUnaHora("LA2000", domain.Despegue))
	var ocupado domain.ErrSlotOcupado
	if !errors.As(err, &ocupado) {
		t.Fatalf("se esperaba ErrSlotOcupado, vino %v", err)
	}
	if len(ocupado.Libres) != 1 || ocupado.Libres[0] != ultimo {
		t.Fatalf("se esperaba solo %+v, vinieron %v", ultimo, ocupado.Libres)
	}
	if len(ocupado.Posteriores) != 0 {
		t.Fatalf("no se esperaban libres de después, vinieron %v", ocupado.Posteriores)
	}
}

// CA-04: entre dos arribos gana el primero.
func TestArriboNoLeQuitaElSlotAOtroArribo(t *testing.T) {
	p := NuevoPistas(nuevoRepo())
	_, _ = p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))

	_, err := p.Asignar(context.Background(), pedido("AR2000", domain.Arribo, "05-23", catorce))
	var ocupado domain.ErrSlotOcupado
	if !errors.As(err, &ocupado) {
		t.Fatalf("se esperaba ErrSlotOcupado, vino %v", err)
	}
}

// CA-07: un arribo se queda con el slot de un despegue, y se guardan los dos eventos juntos.
func TestArriboLeQuitaElSlotAUnDespegue(t *testing.T) {
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	// La otra pista también está ocupada a esa hora: no hay adónde mandar al arribo (23.23).
	_, _ = p.Asignar(context.Background(), pedido("OTRO", domain.Despegue, "18-36", catorce))
	_, _ = p.Asignar(context.Background(), pedido("LA2000", domain.Despegue, "05-23", catorce))

	res, err := p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if res.VueloDesplazadoID != "LA2000" {
		t.Fatalf("se esperaba que desplace a LA2000, vino %q", res.VueloDesplazadoID)
	}
	for _, s := range repo.slots {
		if s.PistaID == "05-23" && s.VueloID != "AR1000" {
			t.Fatalf("el slot tiene que quedar solo para el arribo: %+v", repo.slots)
		}
	}
	tipos := tiposDeEvento(repo.eventos)
	esperado := []string{domain.EventoSlotAsignado, domain.EventoSlotAsignado, domain.EventoSlotCedido, domain.EventoSlotAsignado}
	if len(tipos) != len(esperado) {
		t.Fatalf("eventos: vino %v, se esperaba %v", tipos, esperado)
	}
	for i := range esperado {
		if tipos[i] != esperado[i] {
			t.Fatalf("eventos: vino %v, se esperaba %v", tipos, esperado)
		}
	}
	cedido := repo.eventos[2].Datos.(domain.DatosSlotCedido)
	if cedido.VueloID != "LA2000" || cedido.CedidoAVueloID != "AR1000" {
		t.Fatalf("datos del slot.cedido incorrectos: %+v", cedido)
	}
}

// 23.23: si otra pista está libre en el mismo bloque, el arribo va ahí y el despegue conserva su
// slot. Repetir el pedido del arribo devuelve lo mismo (CA-06).
func TestArriboVaAOtraPistaLibre(t *testing.T) {
	repo := nuevoRepo()
	p := NuevoPistas(repo)
	_, _ = p.Asignar(context.Background(), pedido("LA2000", domain.Despegue, "05-23", catorce))

	res, err := p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if res.VueloDesplazadoID != "" || res.Slot.PistaID != "18-36" || !res.Slot.InicioBloque.Equal(catorce) {
		t.Fatalf("el arribo tenía que ir a la 18-36 a la misma hora sin desplazar a nadie: %+v", res)
	}
	for _, s := range repo.slots {
		if s.VueloID == "LA2000" && s.PistaID != "05-23" {
			t.Fatalf("el despegue tenía que conservar su slot: %+v", repo.slots)
		}
	}
	for _, e := range repo.eventos {
		if e.Tipo == domain.EventoSlotCedido {
			t.Fatalf("no tenía que haber slot cedido: %v", tiposDeEvento(repo.eventos))
		}
	}

	otra, err := p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if err != nil || !otra.YaAsignado || otra.Slot.PistaID != "18-36" {
		t.Fatalf("repetir el pedido tenía que devolver el mismo slot: %+v %v", otra, err)
	}
}

// El despegue que perdió su slot puede pedir otro (RN-19, CA-14).
func TestDespegueDesplazadoPuedePedirOtro(t *testing.T) {
	p := NuevoPistas(nuevoRepo())
	_, _ = p.Asignar(context.Background(), pedido("OTRO", domain.Despegue, "18-36", catorce))
	_, _ = p.Asignar(context.Background(), pedido("LA2000", domain.Despegue, "05-23", catorce))
	_, _ = p.Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))

	if _, err := p.Asignar(context.Background(), pedido("LA2000", domain.Despegue, "18-36", catorce.Add(15*time.Minute))); err != nil {
		t.Fatalf("el despegue demorado tiene que poder pedir un slot nuevo: %v", err)
	}
}

// 18.4: no se puede pedir un slot en una pista cerrada.
func TestPistaCerrada(t *testing.T) {
	repo := nuevoRepo()
	repo.pistas[0].Abierta = false

	_, err := NuevoPistas(repo).Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if !errors.Is(err, domain.ErrPistaCerrada) {
		t.Fatalf("se esperaba ErrPistaCerrada, vino %v", err)
	}
}

func TestPistaInexistente(t *testing.T) {
	_, err := NuevoPistas(nuevoRepo()).Asignar(context.Background(), pedido("AR1000", domain.Arribo, "99-99", catorce))
	if !errors.Is(err, domain.ErrPistaInexistente) {
		t.Fatalf("se esperaba ErrPistaInexistente, vino %v", err)
	}
}

func TestPedidoInvalidoNoTocaLaBase(t *testing.T) {
	repo := nuevoRepo()
	_, err := NuevoPistas(repo).Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce.Add(7*time.Minute)))
	var invalidos domain.ErrDatosInvalidos
	if !errors.As(err, &invalidos) || len(repo.slots) != 0 {
		t.Fatalf("se esperaba ErrDatosInvalidos sin cambios, vino %v", err)
	}
}

// RN-10: si la asignación choca con otra simultánea, se reintenta y decide con lo que guardó la otra.
func TestReintentaAnteUnConflicto(t *testing.T) {
	repo := nuevoRepo()
	repo.conflictos = 1

	res, err := NuevoPistas(repo).Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if err != nil || res.Slot.ID == 0 {
		t.Fatalf("después de un conflicto tiene que reintentar y asignar: %+v, %v", res, err)
	}
}

func TestConflictoPersistenteSeDevuelve(t *testing.T) {
	repo := nuevoRepo()
	repo.conflictos = intentosPorConflicto

	_, err := NuevoPistas(repo).Asignar(context.Background(), pedido("AR1000", domain.Arribo, "05-23", catorce))
	if !errors.Is(err, ports.ErrConflicto) {
		t.Fatalf("agotados los intentos se esperaba ErrConflicto, vino %v", err)
	}
	if len(repo.slots) != 0 || len(repo.eventos) != 0 {
		t.Fatalf("una transacción fallida no puede dejar nada guardado")
	}
}
