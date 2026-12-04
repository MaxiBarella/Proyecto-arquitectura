// El nombre en castellano de cada código de error de la API, para la etiqueta de los avisos
// (23.10). El código en inglés es del contrato y sigue viajando en la respuesta; en la pantalla
// se muestra este nombre. Un código que no está acá no muestra etiqueta.
const NOMBRES = {
  // Comunes a los servicios y al gateway.
  INVALID_REQUEST: 'Datos inválidos',
  INVALID_BODY: 'Datos inválidos',
  MISSING_IDENTITY: 'Sin sesión',
  INVALID_TOKEN: 'Sesión vencida',
  FORBIDDEN_ROLE: 'Sin permiso',
  FORBIDDEN: 'Sin permiso',
  NOT_FOUND: 'No encontrado',
  RATE_LIMIT_EXCEEDED: 'Demasiados pedidos',
  UNAVAILABLE: 'Servicio no disponible',
  SERVICE_UNAVAILABLE: 'Servicio no disponible',
  INTERNAL_ERROR: 'Error interno',
  NETWORK_ERROR: 'Sin conexión',

  // Usuarios.
  INVALID_CREDENTIALS: 'Usuario o contraseña incorrectos',

  // Vuelos.
  FLIGHT_NOT_FOUND: 'Vuelo inexistente',
  NOT_FLIGHT_OWNER: 'Vuelo de otra aerolínea',
  INVALID_TRANSITION: 'Cambio de estado no permitido',
  FLIGHT_NUMBER_TAKEN: 'Número repetido',
  SLOT_BEFORE_SCHEDULE: 'Slot antes del horario',
  RUNWAYS_UNAVAILABLE: 'Pistas no responde',
  BOARD_UNAVAILABLE: 'Tablero no disponible',

  // Pistas.
  RUNWAY_NOT_FOUND: 'Pista inexistente',
  RUNWAY_ALREADY_EXISTS: 'Pista repetida',
  RUNWAY_CLOSED: 'Pista cerrada',
  RUNWAY_CLOSED_BY_WEATHER: 'Cerrada por el clima',
  SLOT_TAKEN: 'Slot ocupado',
  FLIGHT_ALREADY_HAS_SLOT: 'El vuelo ya tiene slot',
  ALTERNATE_NOT_FOUND: 'Alternativo inexistente',
  LAST_ALTERNATE_AVAILABLE: 'Último alternativo disponible',

  // Clima.
  INVALID_AIRPORT_CODE: 'Aeropuerto inválido',
  AIRPORT_NOT_SUPPORTED: 'Aeropuerto no soportado',
  WEATHER_SOURCE_UNAVAILABLE: 'Clima sin datos',
};

export function nombreDelError(codigo) {
  return NOMBRES[codigo] ?? null;
}
