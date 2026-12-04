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

// El primer momento en que se puede pedir un slot para un vuelo: su horario publicado (23.18),
// o ahora si ya pasó, porque no se pide un bloque que ya empezó (23.16).
function desdeCuando(horarioDelVuelo, ahora) {
  return Math.max(new Date(horarioDelVuelo).getTime(), ahora);
}

// El primer bloque que se puede pedir para el vuelo, como ["HH", "MM"] de Argentina: el que
// empieza en su horario o justo después. Para un vuelo de las 11:55 es el de las 12:00.
export function primerBloque(horarioDelVuelo, ahora = Date.now()) {
  const desde = desdeCuando(horarioDelVuelo, ahora);
  return bloqueDe(new Date(Math.ceil(desde / QUINCE_MINUTOS) * QUINCE_MINUTOS).toISOString());
}

// El bloque que empieza a la hora "HH:MM" de Argentina, el primero desde el horario del vuelo
// (23.16, 23.18). La fecha sale sola: para un vuelo de las 23:30, la 01:00 es del día siguiente.
// Devuelve el instante en UTC, o null si la hora es de hasta 12 horas antes del horario: para
// un vuelo de las 23:55, las 23:45 son "antes", no las del día siguiente.
export function bloqueDesde(horarioDelVuelo, horaYMinutos, ahora = Date.now()) {
  const desde = desdeCuando(horarioDelVuelo, ahora);
  const dia = new Date(desde).toLocaleDateString('en-CA', { timeZone: ZONA });
  const mismoDia = aUTC(dia, horaYMinutos);
  const diferencia = desde - new Date(mismoDia).getTime();
  if (diferencia <= 0) {
    return mismoDia;
  }
  if (diferencia <= 12 * 60 * 60 * 1000) {
    return null;
  }
  const siguiente = new Date(new Date(`${dia}T12:00:00-03:00`).getTime() + 24 * 60 * 60 * 1000)
    .toLocaleDateString('en-CA', { timeZone: ZONA });
  return aUTC(siguiente, horaYMinutos);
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
