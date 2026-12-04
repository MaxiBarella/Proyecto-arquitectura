import { useEffect, useState } from 'react';
import { pedir } from '../api.js';
import { hora, soloHora } from '../horarios.js';
import { useSesion } from '../sesion.js';

// El clima de Córdoba, arriba a la derecha en todas las pantallas, con o sin sesión.
//
// Lee GET /api/clima/conditions: la API pública de Clima con la clave del frontend, que
// agrega NGINX (la clave no llega al navegador). Es siempre el dato real de Open-Meteo:
// una condición forzada no sale por ahí (6.18). Por eso, si el que mira es el operador,
// se compara con lo que sabe Pistas y se avisa cuando las pistas siguen otro clima.

// NGINX guarda la respuesta 60 segundos y Clima consulta a Open-Meteo cada 15 minutos (9.2):
// pedirla más seguido no trae nada nuevo.
const REFRESCO_MS = 60_000;
// Lo de Pistas cambia enseguida cuando el operador fuerza el clima.
const REFRESCO_PISTAS_MS = 10_000;

const MOTIVOS = {
  HIGH_WIND: 'viento fuerte',
  HIGH_GUSTS: 'ráfagas fuertes',
  LOW_VISIBILITY: 'poca visibilidad',
  THUNDERSTORM: 'tormenta eléctrica',
};

const RUMBOS = ['N', 'NE', 'E', 'SE', 'S', 'SO', 'O', 'NO'];

function rumbo(grados) {
  return RUMBOS[Math.round(grados / 45) % 8];
}

function visibilidad(metros) {
  if (metros >= 10_000) return 'más de 10 km';
  if (metros >= 1000) return `${(metros / 1000).toFixed(1).replace('.', ',')} km`;
  return `${Math.round(metros)} m`;
}

// De día en Córdoba, más o menos, para elegir el sol o la luna.
function esDeDia(iso) {
  const hora = Number(soloHora(iso).slice(0, 2));
  return hora >= 7 && hora < 20;
}

function icono(c, observado) {
  if (c.thunderstorm) return 'tormenta';
  if (c.precipitation_mm > 0) return 'lluvia';
  if (c.visibility_m < 5000) return 'niebla';
  return esDeDia(observado) ? 'sol' : 'luna';
}

export default function ClimaActual() {
  const sesion = useSesion();
  const operador = sesion?.rol === 'operator';
  const [dato, setDato] = useState(null);
  const [error, setError] = useState(null);
  const [pistas, setPistas] = useState(null);

  useEffect(() => {
    let vigente = true;
    async function cargar() {
      try {
        const respuesta = await pedir('/clima/conditions');
        if (vigente) {
          setDato(respuesta);
          setError(null);
        }
      } catch (e) {
        if (vigente) setError(e);
      }
    }
    cargar();
    const id = setInterval(cargar, REFRESCO_MS);
    return () => {
      vigente = false;
      clearInterval(id);
    };
  }, []);

  useEffect(() => {
    if (!operador) {
      setPistas(null);
      return undefined;
    }
    let vigente = true;
    async function cargar() {
      try {
        const respuesta = await pedir('/pistas/runways');
        if (vigente) setPistas(respuesta.weather);
      } catch {
        if (vigente) setPistas(null);
      }
    }
    cargar();
    const id = setInterval(cargar, REFRESCO_PISTAS_MS);
    return () => {
      vigente = false;
      clearInterval(id);
    };
  }, [operador]);

  if (!dato && !error) {
    return (
      <div className="clima clima-cargando" aria-busy="true">
        <span className="clima-lugar">Córdoba</span>
        <span className="clima-detalle">Cargando el clima…</span>
      </div>
    );
  }

  if (!dato) {
    return (
      <div className="clima clima-sin-datos" role="status">
        <Icono nombre="nube" />
        <div>
          <span className="clima-lugar">Córdoba</span>
          <span className="clima-detalle">Clima sin datos por ahora</span>
        </div>
      </div>
    );
  }

  const c = dato.conditions;
  const apto = dato.operability.operable;
  const motivos = dato.operability.reasons.map((m) => MOTIVOS[m] || m).join(', ');
  const aviso = operador ? avisoDePistas(pistas, apto) : null;

  return (
    <div className={`clima ${apto ? 'clima-apto' : 'clima-no-apto'}`}>
      <Icono nombre={icono(c, dato.observed_at)} />
      <div className="clima-datos">
        <div className="clima-linea">
          <span className="clima-temperatura">{Math.round(c.temperature_c)}°</span>
          <span className="clima-lugar">
            Córdoba{' '}
            <span
              className="clima-hora"
              title={error ? 'No se pudo actualizar: es el último dato que llegó.' : 'Hora de la observación'}
            >
              · {error ? 'sin actualizar desde las ' : ''}
              {hora(dato.observed_at)}
            </span>
          </span>
          <span className={`clima-estado ${apto ? 'clima-estado-apto' : 'clima-estado-no-apto'}`}>
            {apto ? 'Se puede operar' : 'No se puede operar'}
          </span>
        </div>
        <span className="clima-detalle">
          Viento {Math.round(c.wind_speed_kmh)} km/h {rumbo(c.wind_direction_deg)}, ráfagas{' '}
          {Math.round(c.wind_gust_kmh)} · Visibilidad {visibilidad(c.visibility_m)}
        </span>
        {!apto && <span className="clima-motivo">Por {motivos}.</span>}
        {aviso && <span className="clima-forzado">{aviso}</span>}
      </div>
    </div>
  );
}

// Lo que el operador tiene que saber si Pistas no sigue el mismo clima que el real.
function avisoDePistas(pistas, aptoReal) {
  if (!pistas) return null;
  if (!pistas.data_available) return 'Pistas no recibe datos de Clima: se decide a mano.';
  if (pistas.operable === false && aptoReal) return 'Clima forzado: las pistas están cerradas por mal tiempo.';
  if (pistas.operable === true && !aptoReal) return 'Clima forzado: las pistas operan con buen tiempo.';
  return null;
}

// Íconos propios, dibujados con SVG, para no sumar una librería (22.6).
function Icono({ nombre }) {
  const props = {
    className: 'clima-icono',
    viewBox: '0 0 32 32',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 2,
    strokeLinecap: 'round',
    strokeLinejoin: 'round',
    'aria-hidden': true,
  };
  const nube = <path d="M9 24h14a5 5 0 0 0 .6-9.96A7 7 0 0 0 10.1 14 5 5 0 0 0 9 24Z" />;

  switch (nombre) {
    case 'sol':
      return (
        <svg {...props}>
          <circle cx="16" cy="16" r="5.5" />
          {[0, 45, 90, 135, 180, 225, 270, 315].map((g) => (
            <line key={g} x1="16" y1="4" x2="16" y2="7" transform={`rotate(${g} 16 16)`} />
          ))}
        </svg>
      );
    case 'luna':
      return (
        <svg {...props}>
          <path d="M22 20.5A9 9 0 0 1 11.5 7a9 9 0 1 0 10.5 13.5Z" />
        </svg>
      );
    case 'lluvia':
      return (
        <svg {...props}>
          <path d="M9 19h14a5 5 0 0 0 .6-9.96A7 7 0 0 0 10.1 9 5 5 0 0 0 9 19Z" />
          <line x1="11" y1="23" x2="10" y2="27" />
          <line x1="16" y1="23" x2="15" y2="27" />
          <line x1="21" y1="23" x2="20" y2="27" />
        </svg>
      );
    case 'tormenta':
      return (
        <svg {...props}>
          <path d="M9 19h14a5 5 0 0 0 .6-9.96A7 7 0 0 0 10.1 9 5 5 0 0 0 9 19Z" />
          <path d="M17 20l-3 5h4l-3 5" />
        </svg>
      );
    case 'niebla':
      return (
        <svg {...props}>
          <line x1="6" y1="12" x2="26" y2="12" />
          <line x1="4" y1="17" x2="24" y2="17" />
          <line x1="8" y1="22" x2="28" y2="22" />
        </svg>
      );
    default:
      return <svg {...props}>{nube}</svg>;
  }
}
