import { nombreDelError } from '../errores.js';

// Muestra un error de la API (ErrorApi) o cualquier mensaje, con el estilo común. La etiqueta del
// error es su nombre en castellano, no el código del contrato (23.10).
//   <Aviso error={error} />          rojo, con el mensaje del error
//   <Aviso tipo="ok">Listo</Aviso>  verde
//   <Aviso tipo="info">...</Aviso>  azul
export default function Aviso({ error, tipo = 'error', children }) {
  if (!error && !children) {
    return null;
  }
  return (
    <p className={`aviso aviso-${tipo}`} role={tipo === 'error' ? 'alert' : 'status'}>
      {children || error.message}
      {nombreDelError(error?.codigo) && <span className="aviso-codigo">{nombreDelError(error.codigo)}</span>}
    </p>
  );
}
