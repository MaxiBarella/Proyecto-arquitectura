// Horarios en hora de Argentina (UTC−3, sin horario de verano), que es la del aeropuerto
// (14.9, RN-33). La API manda y recibe en UTC; las pantallas muestran y piden en hora de
// Argentina, sin importar la zona ni el idioma de la computadora del que mira. Se muestran
// con la fecha completa y la hora de 12 horas con el turno entre paréntesis (23.13).

const ZONA = 'America/Argentina/Cordoba';

// "23/10/2026"
export function fecha(iso) {
  return new Date(iso).toLocaleDateString('es-AR', { timeZone: ZONA, day: '2-digit', month: '2-digit', year: 'numeric' });
}

// "2:30 (PM)" para las 14:30, "12:05 (AM)" para las 00:05.
export function hora(iso) {
  const [h, m] = soloHora(iso).split(':');
  const numero = Number(h);
  return `${numero % 12 || 12}:${m} (${turnoDe(h)})`;
}

// "11:45 (PM)" para "23" y "45", las listas del formulario.
export function formatoHora(hh, mm) {
  return `${Number(hh) % 12 || 12}:${mm} (${turnoDe(hh)})`;
}

// "23/10/2026 2:30 (PM)", para cuando la fecha y la hora van juntas.
export function fechaYHora(iso) {
  return `${fecha(iso)} ${hora(iso)}`;
}

// "14:30", en 24 horas: para cálculos, no para mostrar.
export function soloHora(iso) {
  return new Date(iso).toLocaleTimeString('es-AR', { timeZone: ZONA, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
}

// La fecha de hoy en Argentina, como AAAA-MM-DD (para los <input type="date">).
export function hoy() {
  return new Date().toLocaleDateString('en-CA', { timeZone: ZONA });
}

// Une una fecha (AAAA-MM-DD) y una hora (HH:MM) de Argentina en un instante UTC, con el
// formato que pide la API.
export function aUTC(fecha, hora) {
  return new Date(`${fecha}T${hora}:00-03:00`).toISOString().replace('.000Z', 'Z');
}

const QUINCE_MINUTOS = 15 * 60 * 1000;
const UNA_HORA = 60 * 60 * 1000;

// Los bloques que se pueden pedir para un vuelo, como Vuelos los controla (23.18, 23.19, 23.20):
// pendiente de slot, desde su horario publicado hasta una hora después; demorado, desde el
// bloque que perdió (lost_block_start) hasta seis horas después, o desde ahora si no lo trae.
// Nunca un bloque que ya empezó. Devuelve el primero y el último (instantes en milisegundos), o
// null si ya no se puede pedir ninguno.
export function ventanaDelSlot(vuelo, ahora = Date.now()) {
  let desde;
  let hasta;
  if (vuelo.status === 'delayed') {
    desde = vuelo.lost_block_start ? new Date(vuelo.lost_block_start).getTime() : ahora;
    hasta = desde + 6 * UNA_HORA;
  } else {
    desde = new Date(vuelo.scheduled_at).getTime();
    hasta = desde + UNA_HORA;
  }
  desde = Math.max(desde, ahora);
  const primero = Math.ceil(desde / QUINCE_MINUTOS) * QUINCE_MINUTOS;
  const ultimo = Math.floor(hasta / QUINCE_MINUTOS) * QUINCE_MINUTOS;
  return primero <= ultimo ? { primero, ultimo } : null;
}

// El primer bloque de la ventana, como ["HH", "MM"] de Argentina.
export function primerBloque(ventana) {
  return bloqueDe(new Date(ventana.primero).toISOString());
}

// El bloque que empieza a la hora "HH:MM" de Argentina dentro de la ventana, en UTC, o null si
// esa hora no cae en la ventana. La fecha sale sola: para un vuelo de las 23:30, la 00:15 es
// del día siguiente (23.16).
export function bloqueEnVentana(ventana, horaYMinutos) {
  const dia = new Date(ventana.primero).toLocaleDateString('en-CA', { timeZone: ZONA });
  const siguiente = new Date(new Date(`${dia}T12:00:00-03:00`).getTime() + 24 * UNA_HORA)
    .toLocaleDateString('en-CA', { timeZone: ZONA });
  for (const d of [dia, siguiente]) {
    const bloque = aUTC(d, horaYMinutos);
    const t = new Date(bloque).getTime();
    if (t >= ventana.primero && t <= ventana.ultimo) {
      return bloque;
    }
  }
  return null;
}

// Los bloques son de 15 minutos (RN-03): se eligen con el turno, la hora y el cuarto de hora,
// así cada lista es corta. AM va de 00 a 11 y PM de 12 a 23, en formato de 24 horas.
const hasta = (desde) => Array.from({ length: 12 }, (_, i) => String(desde + i).padStart(2, '0'));
export const HORAS_POR_TURNO = { AM: hasta(0), PM: hasta(12) };
export const CUARTOS = ['00', '15', '30', '45'];
// Para el horario publicado, que no tiene que coincidir con un bloque (RN-38): de a 5 minutos
// en la pantalla (22.11), así la lista es corta.
export const DE_A_CINCO = Array.from({ length: 12 }, (_, i) => String(i * 5).padStart(2, '0'));

// El turno de una hora "HH": AM antes de las 12, PM desde las 12.
export function turnoDe(hora) {
  return Number(hora) < 12 ? 'AM' : 'PM';
}

// El bloque que contiene un instante, en hora de Argentina: "14:37" da ["14", "30"].
export function bloqueDe(iso) {
  const [h, m] = soloHora(iso).split(':');
  return [h, CUARTOS[Math.floor(Number(m) / 15)]];
}

// Nombres para mostrar.
export const TIPOS = { arrival: 'Arribo', departure: 'Despegue' };
