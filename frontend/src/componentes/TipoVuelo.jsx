import { TIPOS } from '../horarios.js';

// El tipo de un vuelo con su ícono: un avión que baja (arribo) o que sube (despegue).
export default function TipoVuelo({ tipo }) {
  const arribo = tipo === 'arrival';
  return (
    <span className="tipo">
      <svg viewBox="0 0 24 24" aria-hidden="true" style={{ transform: `rotate(${arribo ? 135 : 45}deg)` }}>
        <path
          fill="currentColor"
          d="M21 16v-2l-8-5V3.5a1.5 1.5 0 0 0-3 0V9l-8 5v2l8-2.5V19l-2 1.5V22l3.5-1 3.5 1v-1.5L13 19v-5.5l8 2.5Z"
        />
      </svg>
      {TIPOS[tipo] || tipo}
    </span>
  );
}
