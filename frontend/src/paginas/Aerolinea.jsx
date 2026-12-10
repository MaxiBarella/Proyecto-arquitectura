import { useCallback, useEffect, useState } from 'react';
import { pedir } from '../api.js';
import Aviso from '../componentes/Aviso.jsx';
import EstadoVuelo from '../componentes/EstadoVuelo.jsx';
import TipoVuelo from '../componentes/TipoVuelo.jsx';
import { useSesion } from '../sesion.js';
import { CUARTOS, DE_A_CINCO, HORAS_POR_TURNO, TIPOS, aUTC, bloqueEnVentana, formatoHora, primerBloque, ventanaDelSlot, fecha, fechaYHora, hora, hoy, turnoDe } from '../horarios.js';

// Pantalla de la aerolínea (22.1): publicar vuelos (F-02), ver los suyos (F-07), pedir slot
// (F-03, F-05) y cancelar (F-06). Solo entra el rol airline (SoloRol en App.jsx); el
// gateway y Vuelos controlan además que cada aerolínea opere solo sus vuelos (RN-30, RN-31).

// Nuestro aeropuerto (RN-01): un despegue sale de acá y un arribo llega acá.
const CORDOBA = 'Córdoba';

// Las pistas con las que arranca el sistema (RN-02). Se eligen de una lista; con "Otra…"
// se escribe una que haya dado de alta el operador.
const PISTAS = ['05-23', '18-36'];
const OTRA = 'otra';

// Vuelos (RN-07, RN-12) pide slot de pendiente o, si es un despegue, de demorado.
function puedePedirSlot(v) {
  return v.status === 'pending_slot' || (v.status === 'delayed' && v.type === 'departure');
}

// Se cancela si no está en un estado final (RN-21).
function puedeCancelar(v) {
  return ['pending_slot', 'scheduled', 'delayed'].includes(v.status);
}

// Mensajes para los códigos de error del contrato de Vuelos.
const MENSAJES = {
  SLOT_TAKEN: 'Ese slot ya está ocupado. Estos son los libres más cercanos:',
  RUNWAY_CLOSED: 'La pista está cerrada. Elegí otra.',
  RUNWAY_NOT_FOUND: 'Esa pista no existe.',
  RUNWAYS_UNAVAILABLE: 'No se pudo pedir el slot porque Pistas no responde. El vuelo sigue como estaba; probá de nuevo en un momento.',
  INVALID_TRANSITION: 'El vuelo ya no está en un estado que permita esa acción.',
  FLIGHT_NUMBER_TAKEN:
    'Ya publicaste un vuelo con ese número para ese día. Usá otro número u otra fecha, o cancelá el anterior.',
};

function conMensaje(e) {
  if (MENSAJES[e.codigo]) e.message = MENSAJES[e.codigo];
  return e;
}

// Slot ocupado sin ningún libre en la ventana del vuelo: se informan los primeros de después, que
// no se pueden pedir sin publicar el vuelo de nuevo con ese horario (23.24, RN-28).
function sinLibresEnLaVentana(ventana, despues) {
  const desde = fechaYHora(new Date(ventana.primero).toISOString());
  const hasta = fechaYHora(new Date(ventana.ultimo).toISOString());
  const lleno = `Ese slot ya está ocupado y no quedan slots libres entre las ${desde} y las ${hasta}.`;
  if (despues.length === 0) return `${lleno} Probá de nuevo en un rato.`;
  const lista = despues.map((s) => `pista ${s.runway_id} a las ${fechaYHora(s.block_start)}`).join('; ');
  return `${lleno} Los primeros libres después son: ${lista}. Para usar uno, cancelá el vuelo y publicalo de nuevo con ese horario.`;
}

export default function Aerolinea() {
  const sesion = useSesion();
  const [estado, setEstado] = useState('');
  const [pagina, setPagina] = useState(1);
  const [lista, setLista] = useState(null);
  const [error, setError] = useState(null);
  const [aviso, setAviso] = useState(null);

  const cargar = useCallback(async () => {
    const consulta = new URLSearchParams({ page: String(pagina) });
    if (estado) consulta.set('status', estado);
    try {
      setLista(await pedir(`/vuelos/flights?${consulta}`));
      setError(null);
    } catch (e) {
      setError(e);
    }
  }, [estado, pagina]);

  useEffect(() => {
    cargar();
  }, [cargar]);

  // Después de un cambio: el slot asignado llega con un evento de Pistas (4.1), así que se
  // vuelve a pedir la lista un par de veces para que se vea sin recargar.
  function refrescar() {
    cargar();
    setTimeout(cargar, 1500);
    setTimeout(cargar, 4000);
  }

  const paginas = lista ? Math.max(1, Math.ceil(lista.total / lista.page_size)) : 1;

  return (
    <section>
      <div className="cabecera-pagina">
        <h1>Vuelos de {sesion.aerolinea}</h1>
        <p className="ayuda">Publicá tus vuelos y pedí un slot de pista para cada uno. Los horarios están en hora de Argentina.</p>
      </div>

      <Publicar
        aerolinea={sesion.aerolinea}
        alPublicar={(v) => {
          setAviso(`Vuelo ${v.flight_number} publicado. Queda pendiente de slot hasta que pidas uno.`);
          refrescar();
        }}
      />

      <h2>Mis vuelos</h2>
      <Aviso tipo="ok">{aviso}</Aviso>
      <Aviso error={error} />
      <div className="fila">
        <label className="campo">
          Estado
          <select value={estado} onChange={(e) => { setEstado(e.target.value); setPagina(1); }}>
            <option value="">Todos</option>
            <option value="pending_slot">Pendiente de slot</option>
            <option value="scheduled">Programado</option>
            <option value="delayed">Demorado</option>
            <option value="completed">Finalizado</option>
            <option value="diverted">Desviado</option>
            <option value="cancelled">Cancelado</option>
          </select>
        </label>
        <button type="button" className="boton boton-secundario" onClick={cargar}>Actualizar</button>
      </div>

      {lista && lista.items.length === 0 && <p className="vacio">No hay vuelos{estado ? ' en ese estado' : ' publicados'}.</p>}
      {lista && lista.items.length > 0 && (
        <div className="tabla-envoltura">
          <table className="tabla">
          <thead>
            <tr>
              <th>Vuelo</th>
              <th>Fecha</th>
              <th>Horario</th>
              <th>Tipo</th>
              <th>Origen</th>
              <th>Destino</th>
              <th>Slot</th>
              <th>Estado</th>
              <th>Acciones</th>
            </tr>
          </thead>
          <tbody>
            {lista.items.map((v) => (
              <FilaVuelo
                key={v.id}
                vuelo={v}
                alCambiar={(mensaje) => {
                  setAviso(mensaje);
                  refrescar();
                }}
              />
            ))}
          </tbody>
        </table>
          </div>
      )}
      {lista && paginas > 1 && (
        <div className="paginado">
          <button type="button" className="boton boton-secundario" disabled={pagina <= 1} onClick={() => setPagina(pagina - 1)}>
            Anterior
          </button>
          <span>Página {pagina} de {paginas}</span>
          <button type="button" className="boton boton-secundario" disabled={pagina >= paginas} onClick={() => setPagina(pagina + 1)}>
            Siguiente
          </button>
        </div>
      )}
    </section>
  );
}

// Publicar un vuelo (F-02). El vuelo queda pendiente de slot (RN-06).
function Publicar({ aerolinea, alPublicar }) {
  const vacio = {
    numero: '', tipo: 'departure', ciudad: '', fecha: hoy(),
    turno: 'AM', hora: '', minutos: '00',
  };
  const [datos, setDatos] = useState(vacio);
  const [error, setError] = useState(null);
  const [enviando, setEnviando] = useState(false);

  const despegue = datos.tipo === 'departure';
  const cambiar = (campo) => (e) => setDatos({ ...datos, [campo]: e.target.value });

  async function publicar(evento) {
    evento.preventDefault();
    setError(null);
    setEnviando(true);
    try {
      const vuelo = await pedir('/vuelos/flights', {
        metodo: 'POST',
        cuerpo: {
          flight_number: datos.numero,
          type: datos.tipo,
          origin: despegue ? CORDOBA : datos.ciudad.trim(),
          destination: despegue ? datos.ciudad.trim() : CORDOBA,
          scheduled_at: aUTC(datos.fecha, `${datos.hora}:${datos.minutos}`),
        },
      });
      setDatos(vacio);
      alPublicar(vuelo);
    } catch (e) {
      setError(conMensaje(e));
    } finally {
      setEnviando(false);
    }
  }

  return (
    <form className="formulario tarjeta" onSubmit={publicar}>
      <h2>Publicar un vuelo</h2>
      <div className="fila">
        <label className="campo">
          Número
          {/* El código de la aerolínea queda fijo: se escriben solo los números y Vuelos lo
              agrega adelante (23.11). */}
          <span className="con-prefijo">
            <span className="prefijo">{aerolinea}</span>
            <input
              value={datos.numero}
              onChange={(e) => setDatos({ ...datos, numero: e.target.value.replace(/\D/g, '').slice(0, 4) })}
              placeholder="1550"
              inputMode="numeric"
              pattern="[0-9]{1,4}"
              title="De 1 a 4 números"
              required
              size={5}
            />
          </span>
        </label>
        <label className="campo">
          Tipo
          <select value={datos.tipo} onChange={cambiar('tipo')}>
            {Object.entries(TIPOS).map(([v, n]) => <option key={v} value={v}>{n}</option>)}
          </select>
        </label>
        <label className="campo">
          {despegue ? 'Destino' : 'Origen'}
          <input value={datos.ciudad} onChange={cambiar('ciudad')} placeholder="Buenos Aires" required />
        </label>
        <label className="campo">
          Fecha
          <input type="date" value={datos.fecha} min={hoy()} onChange={cambiar('fecha')} required />
        </label>
        <CamposDeHora
          turno={datos.turno}
          hora={datos.hora}
          minutos={datos.minutos}
          posibles={DE_A_CINCO}
          alCambiar={(cambios) => setDatos({ ...datos, ...cambios })}
        />
      </div>
      <p className="ayuda">{despegue ? `Sale de ${CORDOBA}.` : `Llega a ${CORDOBA}.`}</p>
      <Aviso error={error} />
      <button type="submit" className="boton" disabled={enviando}>{enviando ? 'Publicando…' : 'Publicar'}</button>
    </form>
  );
}

// Un vuelo de la lista, con sus acciones.
function FilaVuelo({ vuelo, alCambiar }) {
  const [pidiendo, setPidiendo] = useState(false);
  const [error, setError] = useState(null);

  async function cancelar() {
    if (!window.confirm(`¿Cancelar el vuelo ${vuelo.flight_number}? No se puede deshacer.`)) return;
    setError(null);
    try {
      await pedir(`/vuelos/flights/${vuelo.id}/cancel`, { metodo: 'POST' });
      alCambiar(`Vuelo ${vuelo.flight_number} cancelado.`);
    } catch (e) {
      setError(conMensaje(e));
    }
  }

  return (
    <>
      <tr>
        <td className="vuelo">{vuelo.flight_number}</td>
        <td className="sin-corte">{fecha(vuelo.scheduled_at)}</td>
        <td className="sin-corte">{hora(vuelo.scheduled_at)}</td>
        <td><TipoVuelo tipo={vuelo.type} /></td>
        <td>{vuelo.origin}</td>
        <td>{vuelo.destination}</td>
        {/* En dos líneas, la pista y el horario, para que la tabla entre en la página. */}
        <td className="sin-corte">
          {vuelo.slot ? (
            <>
              <div className="slot-pista">{vuelo.slot.runway_id}</div>
              <div>{fechaYHora(vuelo.slot.block_start)}</div>
            </>
          ) : '—'}
        </td>
        <td className="sin-corte">
          <EstadoVuelo estado={vuelo.status} />
          {vuelo.diverted_to && <span className="ayuda"> a {vuelo.diverted_to}</span>}
        </td>
        <td>
          <div className="acciones">
            {puedePedirSlot(vuelo) && (
              <button type="button" className="boton" onClick={() => setPidiendo(!pidiendo)}>
                {pidiendo ? 'Cerrar' : 'Pedir slot'}
              </button>
            )}
            {puedeCancelar(vuelo) && (
              <button type="button" className="boton boton-peligro" onClick={cancelar}>Cancelar</button>
            )}
          </div>
        </td>
      </tr>
      {(pidiendo || error) && (
        <tr>
          <td colSpan={9}>
            <Aviso error={error} />
            {pidiendo && (
              <PedirSlot
                vuelo={vuelo}
                alAsignar={(slot, pedida) => {
                  setPidiendo(false);
                  // Un arribo puede ir a otra pista libre a la misma hora, en vez de desplazar a un despegue (23.23).
                  const otraPista = pedida && slot.runway_id !== pedida
                    ? ` La ${pedida} la tenía un despegue y la ${slot.runway_id} estaba libre a la misma hora, así que no se demoró a nadie.`
                    : '';
                  alCambiar(`Slot pedido para ${vuelo.flight_number}: pista ${slot.runway_id} el ${fechaYHora(slot.block_start)}.${otraPista} En unos segundos pasa a programado.`);
                }}
              />
            )}
          </td>
        </tr>
      )}
    </>
  );
}

// Pedir un slot: una pista y un bloque de 15 minutos (RN-03, RN-04). Si está ocupado,
// muestra los 3 libres más cercanos para pedir uno con un clic (RN-09).
function PedirSlot({ vuelo, alAsignar }) {
  // Los horarios que se pueden pedir para este vuelo (23.18, 23.19). Se calculan al abrir.
  const [ventana] = useState(() => ventanaDelSlot(vuelo));
  const [pista, setPista] = useState(PISTAS[0]);
  const [otraPista, setOtraPista] = useState('');
  // Arranca en el primer bloque que se puede pedir.
  const [hora, setHora] = useState(() => (ventana ? primerBloque(ventana)[0] : '00'));
  const [minutos, setMinutos] = useState(() => (ventana ? primerBloque(ventana)[1] : '00'));
  const [error, setError] = useState(null);
  const [libres, setLibres] = useState([]);
  const [enviando, setEnviando] = useState(false);
  // La fecha no se elige: es la del bloque con esa hora dentro de la ventana, y se muestra (23.16).
  const bloque = ventana ? bloqueEnVentana(ventana, `${hora}:${minutos}`) : null;
  // Si la hora elegida queda fuera de la ventana, se corrige sola al primer slot y se avisa.
  const [ajuste, setAjuste] = useState(null);
  function elegir(nuevaHora, nuevosMinutos) {
    if (bloqueEnVentana(ventana, `${nuevaHora}:${nuevosMinutos}`) === null) {
      const [h, m] = primerBloque(ventana);
      setAjuste(`${formatoHora(nuevaHora, nuevosMinutos)} está fuera del horario permitido: se ajustó al primer slot, ${fechaYHora(new Date(ventana.primero).toISOString())}.`);
      setHora(h);
      setMinutos(m);
      return;
    }
    setAjuste(null);
    setHora(nuevaHora);
    setMinutos(nuevosMinutos);
  }

  async function pedirSlot(slot) {
    setError(null);
    setLibres([]);
    setEnviando(true);
    try {
      const respuesta = await pedir(`/vuelos/flights/${vuelo.id}/slot-request`, { metodo: 'POST', cuerpo: slot });
      alAsignar(respuesta.slot, slot.runway_id);
    } catch (e) {
      const cercanos = e.problema?.nearest_free_slots || [];
      if (e.codigo === 'SLOT_TAKEN' && cercanos.length === 0) {
        e.message = sinLibresEnLaVentana(ventana, e.problema?.later_free_slots || []);
        setError(e);
      } else {
        setError(conMensaje(e));
      }
      setLibres(cercanos);
    } finally {
      setEnviando(false);
    }
  }

  // Solo le pasa a un vuelo pendiente: el demorado siempre tiene seis horas desde el pedido (23.22).
  if (!ventana) {
    return (
      <p className="ayuda ayuda-error">
        Ya pasó la hora para pedir slot para este vuelo: se puede hasta una hora después del horario
        publicado. Cancelalo y publicalo de nuevo con otro horario.
      </p>
    );
  }

  return (
    <form
      className="formulario"
      onSubmit={(e) => {
        e.preventDefault();
        pedirSlot({ runway_id: (pista === OTRA ? otraPista : pista).trim(), block_start: bloque });
      }}
    >
      <div className="fila">
        <label className="campo">
          Pista
          <select value={pista} onChange={(e) => setPista(e.target.value)}>
            {PISTAS.map((p) => <option key={p} value={p}>{p}</option>)}
            <option value={OTRA}>Otra…</option>
          </select>
        </label>
        {pista === OTRA && (
          <label className="campo">
            Nombre de la pista
            <input value={otraPista} onChange={(e) => setOtraPista(e.target.value)} placeholder="09-27" required size={8} autoFocus />
          </label>
        )}
        <div className="campo">
          Fecha
          <span className="valor-fijo" title="Se calcula sola: el día en que esa hora cae dentro del horario permitido">
            {fecha(bloque)}
          </span>
        </div>
        <CamposDeHora
          turno={turnoDe(hora)}
          hora={hora}
          minutos={minutos}
          posibles={CUARTOS}
          alCambiar={(cambios) => elegir(cambios.hora ?? hora, cambios.minutos ?? minutos)}
        />
        <button type="submit" className="boton" disabled={enviando}>{enviando ? 'Pidiendo…' : 'Pedir'}</button>
      </div>
      <p className="ayuda">
        {vuelo.status === 'delayed' ? 'Como está demorado, el' : 'El'} slot puede empezar entre las{' '}
        {fechaYHora(new Date(ventana.primero).toISOString())} y las {fechaYHora(new Date(ventana.ultimo).toISOString())}.
      </p>
      {ajuste && <p className="ayuda ayuda-error">{ajuste}</p>}
      <Aviso error={error} />
      {libres.length > 0 && (
        <div className="fila">
          {libres.map((s) => (
            <button
              key={`${s.runway_id}-${s.block_start}`}
              type="button"
              className="boton boton-secundario"
              disabled={enviando}
              onClick={() => pedirSlot(s)}
            >
              Pista {s.runway_id} · {fechaYHora(s.block_start)}
            </button>
          ))}
        </div>
      )}
    </form>
  );
}

// La hora en tres listas cortas: el turno (AM de 00 a 11, PM de 12 a 23, en formato de 24
// horas), la hora y los minutos. alCambiar recibe solo lo que cambió: { turno, hora, minutos }.
// Sin hora elegida, la lista de horas pide elegir una.
function CamposDeHora({ turno, hora, minutos, posibles, alCambiar }) {
  // Al cambiar de turno se mantiene la hora del reloj: 03 AM pasa a 15 PM.
  function cambiarTurno(nuevo) {
    const cambios = { turno: nuevo };
    if (hora !== '') cambios.hora = String((Number(hora) % 12) + (nuevo === 'PM' ? 12 : 0)).padStart(2, '0');
    alCambiar(cambios);
  }

  return (
    <>
      <label className="campo">
        Turno
        <select value={turno} onChange={(e) => cambiarTurno(e.target.value)}>
          <option value="AM">AM (00 a 11)</option>
          <option value="PM">PM (12 a 23)</option>
        </select>
      </label>
      <label className="campo">
        Hora
        <select value={hora} onChange={(e) => alCambiar({ hora: e.target.value })} required>
          {hora === '' && <option value="">--</option>}
          {HORAS_POR_TURNO[turno].map((h) => <option key={h} value={h}>{h}</option>)}
        </select>
      </label>
      <label className="campo">
        Minutos
        <select value={minutos} onChange={(e) => alCambiar({ minutos: e.target.value })}>
          {posibles.map((m) => <option key={m} value={m}>{m}</option>)}
        </select>
      </label>
    </>
  );
}
