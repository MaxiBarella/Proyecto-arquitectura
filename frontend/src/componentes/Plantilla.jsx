import { NavLink, Outlet, useNavigate } from 'react-router';
import { cerrarSesion, useSesion } from '../sesion.js';
import ClimaActual from './ClimaActual.jsx';

// El marco común de todas las pantallas (22.3): el encabezado con el menú y el clima de
// Córdoba arriba a la derecha y, abajo, la pantalla que corresponda a la ruta.
export default function Plantilla() {
  const sesion = useSesion();
  const navegar = useNavigate();

  function salir() {
    cerrarSesion();
    navegar('/');
  }

  return (
    <>
      <header className="encabezado">
        <div className="contenedor encabezado-fila">
          <NavLink to="/" className="marca" aria-label="Aeropuerto SACO, ir al tablero">
            <svg className="marca-icono" viewBox="0 0 24 24" aria-hidden="true">
              <path
                fill="currentColor"
                d="M21 16v-2l-8-5V3.5a1.5 1.5 0 0 0-3 0V9l-8 5v2l8-2.5V19l-2 1.5V22l3.5-1 3.5 1v-1.5L13 19v-5.5l8 2.5Z"
              />
            </svg>
            <span>
              <span className="marca-nombre">Aeropuerto SACO</span>
              <span className="marca-lugar">Córdoba · Ing. Taravella</span>
            </span>
          </NavLink>
          <nav className="menu">
            <NavLink to="/" end>Tablero</NavLink>
            {sesion?.rol === 'airline' && <NavLink to="/aerolinea">Mis vuelos</NavLink>}
            {sesion?.rol === 'operator' && <NavLink to="/operador">Operación</NavLink>}
          </nav>
          <div className="encabezado-derecha">
            <ClimaActual />
            <div className="usuario">
              {sesion ? (
                <>
                  <span className="usuario-nombre">
                    {sesion.rol === 'airline' ? `Aerolínea ${sesion.aerolinea}` : 'Operador'}
                  </span>
                  <button type="button" className="boton boton-claro" onClick={salir}>
                    Salir
                  </button>
                </>
              ) : (
                <NavLink to="/ingreso" className="boton boton-claro">Ingresar</NavLink>
              )}
            </div>
          </div>
        </div>
      </header>
      <main className="contenedor contenido">
        <Outlet />
      </main>
    </>
  );
}
