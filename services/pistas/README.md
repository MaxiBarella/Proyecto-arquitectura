# Servicio Pistas

Organización interna: **hexagonal** (decisión 7.3 de [docs/decisiones.md](../../docs/decisiones.md)).

Asigna slots de pista sin que se pisen: un slot por vuelo, prioridad de los arribos sobre los despegues y pedidos simultáneos.

- **Endpoints:** el contrato es [openapi.yaml](openapi.yaml).
  - `POST /internal/slots`: el pedido de slot de Vuelos (4.15). El gateway no lo expone (15.19).
  - Las rutas del operador (23.2, 23.3): `GET` y `POST /runways`, `POST /runways/{id}/close` y `/reopen`, `GET /alternate-airports` y `POST /alternate-airports/{icao}/disable` y `/enable`. Piden `X-User-Id` y `X-User-Role: operator`, que pone el gateway (15.6): sin identidad responden `401` y con otro rol, `403`. Cerrar a mano usa el mismo cierre que el clima; una pista cerrada por el clima solo se reabre a mano sin datos de Clima (RN-42), y mientras Clima tenga datos que no permiten operar no se reabre ninguna (23.6).
- **Tablas:** las crea [db/001_schema.sql](db/001_schema.sql) la primera vez que arranca MySQL, junto con las pistas `05-23` y `18-36` (RN-02, 4.11, 5.6), el estado del clima y la lista de aeropuertos alternativos (RN-25). Si el script cambia, hay que borrar solo el volumen de la base de Pistas: `docker compose rm -sf mysql-pistas` y después `docker volume rm proyecto-arquitectura_mysql-pistas-data`. `docker compose down -v` también sirve, pero borra las bases de todos los servicios.
- **Consume** la cola `pistas.eventos` (4.18, 4.19). `vuelos.vuelo.cancelado` libera el slot del vuelo (RN-23). `clima.aptitud.cambio` cierra o reabre las pistas, y `clima.sin_datos` deja de cambiarlas solas (ver abajo). Cada mensaje se aplica una sola vez (4.9); una falla pasajera se reintenta 3 veces, a 1, 2 y 4 segundos, y después el mensaje va a `pistas.eventos.fallidos` (4.20, 4.24).
- **Observabilidad:** logs en JSON, métricas y trazas con OpenTelemetry hacia Grafana, con la carpeta `internal/observability` copiada de Vuelos (11.1). La traza que llega de Vuelos sigue en el evento: se guarda en el outbox y viaja en el encabezado `traceparent` del mensaje (11.6).
- **Eventos:** publica `pistas.slot.asignado`, `pistas.slot.cedido`, `pistas.slot.liberado_por_cierre`, `pistas.pista.cerrada` y `pistas.pista.reabierta` en el exchange `aeropuerto.eventos` (4.10, 4.12, 4.14). Si ninguna cola recibe un evento, queda en el outbox hasta que exista una (4.13).

| Carpeta | Para qué es |
|---|---|
| `cmd/api` | Punto de entrada: lee la configuración, conecta los adaptadores con el núcleo y levanta el servidor y el relay. |
| `internal/domain` | Las reglas: validez de un bloque, prioridad de los arribos y slots libres más cercanos. No conoce ni la base ni el framework. |
| `internal/aplicacion` | Los casos de uso (asignar un slot y procesar los eventos recibidos) y el relay del outbox. Coordina las reglas con los puertos. |
| `internal/ports` | Las interfaces por las que el núcleo habla con el exterior: repositorio, outbox y publicador. |
| `internal/adapters/http` | Adaptador de entrada: expone los casos de uso por HTTP con Gin. |
| `internal/adapters/mysql` | Adaptador de salida: guarda pistas, slots y el outbox en MySQL con GORM. |
| `internal/adapters/rabbitmq` | Publica los eventos en RabbitMQ (salida) y consume la cola de Pistas (entrada). |
| `internal/observability` | Logs, métricas y trazas. Es la copia de la de Vuelos y Clima: se copia, no se importa. |

`internal/aplicacion` se sumó al programar: los casos de uso usan las interfaces de `ports`, y `ports` usa los tipos de `domain`, así que no podían ir en ninguno de los dos sin crear un import circular.

## Cómo garantiza "un slot, un solo vuelo"

1. La tabla `slots` tiene dos restricciones únicas: pista más bloque, y vuelo. La base no deja guardar dos vuelos en el mismo slot ni dos slots para el mismo vuelo (RN-04, 4.6).
2. Antes de decidir, se lee quién ocupa el slot con `SELECT ... FOR UPDATE`, así nadie lo cambia mientras se decide.
3. Si dos pedidos llegan a la vez por un slot libre, uno de los dos choca al insertar. Ese pedido se vuelve a correr, ve lo que guardó el otro y decide con eso: si es un arribo contra un despegue, se lo queda (RN-11); si es el mismo vuelo, es un pedido repetido (CA-06); si no, se rechaza.
   Las dos lecturas de la transacción usan `FOR UPDATE`, que ve lo último guardado y no la foto del comienzo de la transacción.
4. El cambio y su evento se guardan en la misma transacción (outbox, 4.4). Un relay los publica cada 1 segundo.

## Variables de entorno

| Variable | Ejemplo |
|---|---|
| `PORT` | `8080` |
| `MYSQL_DSN` | `pistas:clave@tcp(mysql-pistas:3306)/pistas?parseTime=true&loc=UTC`. En el Docker Compose se arma con `MYSQL_PISTAS_USER` y `MYSQL_PISTAS_PASSWORD`: Pistas no usa root (5.9). |
| `RABBITMQ_URL` | `amqp://usuario:clave@rabbitmq:5672/` |

Si RabbitMQ no está, el servicio arranca igual y atiende pedidos; los eventos esperan en el outbox hasta que se puedan publicar.

## Tests

```sh
go test ./...                                          # reglas, casos de uso y HTTP
go test -tags integration ./internal/adapters/mysql/   # pedidos simultáneos contra MySQL real; necesita Docker
```

En el arranque local no expone puerto: las rutas del operador se llaman por el gateway, en `http://localhost:8080/api/pistas/…`, con un token (15.7, 15.20). El pedido de slot (`/internal/slots`) solo se alcanza desde la red de Docker, como `http://pistas:8080` (15.19).

El contrato del pedido de slot que hace Vuelos está en [openapi.yaml](openapi.yaml) (4.15).
4. El pedido lee la pista con `SELECT ... FOR SHARE`. Varios pedidos pueden leerla a la vez, pero un cierre, que la bloquea con `FOR UPDATE`, espera a que terminen, y un pedido que llega durante un cierre espera a que termine y ve la pista cerrada (RN-27, ADR-004).

## Qué hace con el clima

Pistas guarda lo último que dijo Clima y no le consulta nada al asignar (4.2).

| Evento | Qué hace |
|---|---|
| `clima.aptitud.cambio` con `operable: false` | Cierra todas las pistas abiertas por el clima (RN-15). De cada una libera los slots del próximo bloque; el que ya empezó lo conserva (23.21, pendiente 3): el despegue queda demorado (RN-17) y el arribo se desvía al primer alternativo disponible (RN-18, RN-25). Publica `pista.cerrada` por pista y `slot.liberado_por_cierre` por vuelo. |
| `clima.aptitud.cambio` con `operable: true` | Reabre solo las pistas que cerró el clima; las que cerró el operador siguen cerradas (RN-16). Publica `pista.reabierta`. |
| `clima.sin_datos` | Guarda que Clima no tiene datos. Las pistas no se cierran ni se reabren solas hasta que vuelva un "aptitud cambió" (RN-24). |

Todo eso pasa en una sola transacción, con los eventos en el outbox: si algo falla, no se cierra nada y el mensaje se reintenta.

Mientras una pista siga cerrada, por el clima o por el operador, Pistas revisa cada minuto (`LiberarProximos`, que arranca en `cmd/api/main.go`) y libera los slots del bloque siguiente, con la misma transacción y los mismos eventos que el cierre. Si la pista se reabre antes, los vuelos de más adelante conservan su slot (23.21, RN-17, RN-18).
