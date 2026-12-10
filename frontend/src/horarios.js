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

// El bloque que empieza a la hora "HH:MM" de Argentina más cerca de referencia: del día
// anterior, del mismo o del siguiente (23.16). Así, para un vuelo de las 23:30, la 01:00 es la
// del día siguiente y las 22:00, la del mismo día. Nunca uno que ya empezó: entre los que
// todavía no empezaron, el más cercano. Devuelve el instante en UTC.
export function bloqueMasCercano(referencia, horaYMinutos, ahora = Date.now()) {
  const ref = new Date(referencia).getTime();
  const mediodia = new Date(`${new Date(referencia).toLocaleDateString('en-CA', { timeZone: ZONA })}T12:00:00-03:00`);
  const candidatos = [-1, 0, 1].map((dias) => {
    const dia = new Date(mediodia.getTime() + dias * 24 * 60 * 60 * 1000).toLocaleDateString('en-CA', { timeZone: ZONA });
    return aUTC(dia, horaYMinutos);
  }).filter((c) => new Date(c).getTime() > ahora);
  return candidatos.reduce((mejor, c) =>
    Math.abs(new Date(c).getTime() - ref) < Math.abs(new Date(mejor).getTime() - ref) ? c : mejor);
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
export const AMBITOS = { domestic: 'Nacional', international: 'Internacional' };
