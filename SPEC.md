# SPEC — Gestión de arribos y despegues de un aeropuerto

Alcance, reglas de negocio y criterios de aceptación del sistema.

- **Versión:** 0.19, para la defensa final (11/12/2026).
- **De dónde sale:** de las decisiones del equipo registradas en [docs/decisiones.md](docs/decisiones.md), puntos 1, 2.1 a 2.9, 6.7, 6.18, 6.19, 14.1, 14.2, 14.4, 14.8, 14.9, 17.1, 18, 23.4, 23.9, 23.11, 23.12, 23.15, 23.17, 23.18, 23.19, 23.21, 23.22, 23.23, 23.24 y 27.1. Este documento las desarrolla; no agrega decisiones nuevas.
- **Qué no cubre:** cómo se construye. Los servicios, las bases de datos y la comunicación están en `docs/ARCHITECTURE.md` y en los ADR de `docs/adr/`.
- **Bonus:** no se toma ninguno de los bonus del enunciado (decisión 17.1).

## 1. Propósito

El sistema administra el uso de las pistas de **un aeropuerto**, el de Córdoba. Las aerolíneas publican sus vuelos y piden, para cada uno, un turno de pista; el aeropuerto administra las pistas; cualquier persona puede consultar el tablero de arribos y partidas.

La pista es un recurso escaso: en un mismo momento, una pista admite un solo avión. El problema central del sistema es **asignar ese recurso sin que dos vuelos queden con el mismo turno**, incluso cuando varios lo piden a la vez, y resolver qué pasa cuando el clima obliga a cerrar una pista.

No es un sistema de altas, bajas y consultas: la acción principal, pedir un slot, tiene restricciones (un slot, un vuelo), prioridades (los arribos sobre los despegues), estados (el ciclo de vida del vuelo) y consecuencias (demoras y desvíos).

## 2. Glosario

| Término | Significado |
|---|---|
| **Vuelo** | Una operación de una aerolínea en nuestro aeropuerto. Es un arribo o un despegue. |
| **Despegue** | Vuelo que sale de nuestro aeropuerto. Nuestro aeropuerto es su origen. |
| **Arribo** | Vuelo que viene de otro aeropuerto y aterriza en el nuestro. Nuestro aeropuerto es su destino. |
| **Tipo de operación** | Si el vuelo es un arribo o un despegue. |
| **Número de vuelo** | El código con que la aerolínea identifica el vuelo, por ejemplo `AR1550`. |
| **Pista** | Recurso físico donde se aterriza y se despega. Puede estar abierta o cerrada. |
| **Bloque** | Cada una de las partes de 15 minutos en que se divide el día de una pista. |
| **Slot** | El derecho de un vuelo a usar una pista durante un bloque. Sirve igual para aterrizar que para despegar. |
| **Aptitud operativa** | Lo que informa el servicio de clima: si las condiciones permiten operar o no. Es una sola para todo el aeropuerto, y vale igual para aterrizar que para despegar. |
| **Aeropuerto alternativo** | Aeropuerto cercano al que va un arribo desviado. |
| **Tablero** | La vista pública de arribos y partidas. |

## 3. Roles

| Rol | Inicia sesión | Qué hace |
|---|---|---|
| **Aerolínea** | Sí | Publica sus arribos y despegues, y pide un slot para cada uno. Ve y opera solo sus propios vuelos. |
| **Operador del aeropuerto** | Sí | Administra las pistas: las da de alta, las cierra y las reabre. Indica qué aeropuertos alternativos están disponibles. |
| **Visitante** | No | Consulta el tablero de arribos y partidas. Es el caso del pasajero. |

No existe una cuenta de pasajero: quien quiere saber de un vuelo lo busca en el tablero.

Las cuentas no se registran desde el sistema: se cargan al arrancar. Hay un operador y dos aerolíneas de prueba.

## 4. Funcionalidades

### Aerolínea

| ID | Funcionalidad |
|---|---|
| F-01 | Iniciar sesión. |
| F-02 | Publicar un vuelo con los datos de la sección 5 ("Datos de un vuelo"). |
| F-03 | Pedir un slot para un vuelo, eligiendo pista y bloque. |
| F-04 | Ver los 3 slots libres más cercanos cuando el que pidió no está disponible. |
| F-05 | Pedir un slot nuevo para un vuelo demorado. |
| F-06 | Cancelar uno de sus vuelos. |
| F-07 | Ver el estado de sus vuelos. |

### Operador del aeropuerto

| ID | Funcionalidad |
|---|---|
| F-08 | Iniciar sesión. |
| F-09 | Dar de alta una pista. |
| F-10 | Cerrar una pista a mano. |
| F-11 | Reabrir una pista. |
| F-12 | Forzar una condición climática, para probar y demostrar el cierre de pistas, y quitarla. Afecta solo a nuestro sistema: no cambia lo que se publica a otros grupos. |
| F-20 | Marcar un aeropuerto alternativo como no disponible, y volver a habilitarlo. |
| F-21 | Ver un aviso cuando el servicio de clima no puede obtener los datos. |

### Visitante

| ID | Funcionalidad |
|---|---|
| F-13 | Ver el tablero de arribos y partidas sin iniciar sesión. |
| F-14 | Buscar vuelos en el tablero con los filtros, la búsqueda por texto, los órdenes y la paginación de la sección 5 ("Tablero"). |

### El sistema, sin intervención de nadie

| ID | Funcionalidad |
|---|---|
| F-15 | Cerrar las pistas cuando el clima deja de permitir la operación, y reabrir las que cerró el clima cuando vuelve a permitirla. |
| F-16 | Demorar los despegues y desviar los arribos afectados por el cierre de una pista, indicando a qué aeropuerto alternativo va cada arribo. |
| F-17 | Mantener el tablero al día con cada cambio de estado de un vuelo. |
| F-22 | Dar por finalizado un vuelo programado cuando pasa su bloque. |

### Hacia otros grupos

| ID | Funcionalidad |
|---|---|
| F-18 | Ofrecer a otro grupo las condiciones del clima y la aptitud operativa. El detalle está en `docs/contracts/`. |
| F-19 | Avisarle por email a la aerolínea cuando el clima le demora o le desvía un vuelo, con las notificaciones que publica el grupo proveedor (Recién hecho). |

## 5. Reglas de negocio

### Pistas y slots

| ID | Regla |
|---|---|
| RN-01 | El sistema administra las pistas de un solo aeropuerto: el de Córdoba, código ICAO `SACO`. |
| RN-02 | Las pistas se cargan como datos; el sistema arranca con dos. |
| RN-03 | El día de cada pista se divide en bloques fijos de **15 minutos**. |
| RN-04 | Un slot es una pista más un bloque. **Un slot admite un solo vuelo.** |
| RN-05 | Un slot sirve igual para un arribo que para un despegue. |

### Asignación

| ID | Regla |
|---|---|
| RN-06 | Todo vuelo necesita un slot para quedar programado. Un vuelo recién publicado no tiene slot. |
| RN-07 | La aerolínea pide un slot exacto: una pista y un bloque. El sistema no elige por ella, salvo en el caso de RN-11: un arribo puede ir a otra pista libre del mismo bloque. |
| RN-08 | Si el slot está libre, el vuelo se lo queda. |
| RN-09 | Si el slot está ocupado y no corresponde aplicar la prioridad de RN-11, el pedido se rechaza y se informan **los 3 slots libres más cercanos** al pedido, en cualquier pista y sin límite de distancia, dentro de la ventana del vuelo (RN-38). Si en la ventana no queda ningún libre, se informan en cambio los 3 primeros libres **después** de la ventana. Esos no se pueden pedir para el vuelo: sirven para que la aerolínea sepa a qué hora cancelarlo y publicarlo de nuevo (RN-28). |
| RN-10 | Si dos pedidos por el mismo slot llegan al mismo tiempo, uno solo lo obtiene. El otro recibe la respuesta que le corresponda según RN-09 o RN-11. Nunca quedan dos vuelos con el mismo slot, y ninguna asignación se pierde. |
| RN-27 | No se puede pedir un slot en una pista cerrada. El pedido se rechaza. |
| RN-28 | El slot de un vuelo programado no se cambia. Para cambiarlo, la aerolínea cancela el vuelo y lo publica de nuevo. |
| RN-38 | El bloque que pide la aerolínea tiene que empezar dentro de la ventana del vuelo. Pendiente de slot: desde el horario publicado hasta una hora después; para un vuelo publicado a las 11:55, de las 12:00 a las 12:45. Demorado: desde el momento del pedido, o desde su horario publicado si todavía no llegó, hasta seis horas después de eso; así nunca sale antes de su horario y, si la aerolínea tarda en reprogramarlo, sigue teniendo seis horas. Con una tormenta de 14:00 a 14:30, un vuelo de las 14:15 que se reprograma a las 14:30 puede elegir de 14:30 a 20:30, y a las 16:00, de 16:00 a 22:00. Nunca un bloque que ya empezó. Si un vuelo pendiente ya no tiene bloques en su ventana, no puede pedir slot: se cancela y se publica de nuevo (RN-28). Una vez asignado el slot, el horario que vale es el del bloque. |

### Prioridad de los arribos

| ID | Regla |
|---|---|
| RN-11 | **Los arribos tienen prioridad sobre los despegues.** Si un arribo pide un slot ocupado por un despegue y otra pista abierta está libre en ese mismo bloque, el arribo va a esa otra pista y el despegue conserva su slot. Si no hay ninguna libre, el arribo se queda con el slot y el despegue lo pierde. |
| RN-12 | El despegue que pierde su slot por RN-11 pasa a demorado. |
| RN-13 | La prioridad vale solo de arribo sobre despegue. Entre dos arribos, o entre dos despegues, el slot es del que lo obtuvo primero. |
| RN-14 | Un despegue nunca le quita el slot a otro vuelo. |

### Cierre de pistas

| ID | Regla |
|---|---|
| RN-15 | Cuando el clima informa que no se puede operar, se cierran solas todas las pistas, para arribos y para despegues. La aptitud es una sola para todo el aeropuerto. |
| RN-16 | El operador también puede cerrar una pista a mano, por cualquier motivo. Una pista cerrada a mano no se reabre sola cuando el clima lo permite: la reabre el operador. |
| RN-17 | Cuando se cierra una pista, pierden su slot y pasan a demorado solo los **despegues** que iban a operar con la pista cerrada: al cerrarse, el del próximo bloque; y mientras siga cerrada, el sistema revisa cada minuto y van cayendo los siguientes, de a un bloque. Si la pista se reabre, los de más adelante conservan su slot. El vuelo cuyo bloque ya empezó conserva su slot. |
| RN-18 | Cuando se cierra una pista, los **arribos** que iban a operar con la pista cerrada, como en RN-17, pasan a desviado: aterrizan en un aeropuerto alternativo (RN-25) y dejan de ser una operación del nuestro. |
| RN-19 | Un vuelo demorado vuelve a quedar programado cuando la aerolínea le consigue un slot nuevo, con las mismas reglas de asignación. |
| RN-24 | Si el servicio de clima no puede obtener los datos, las pistas no se cierran ni se reabren solas: el operador ve un aviso y decide a mano. |
| RN-29 | Una condición climática forzada por el operador dura hasta que el operador la quita. Mientras dura, manda sobre el dato real. |
| RN-42 | Una pista cerrada por el clima solo la reabre a mano el operador cuando el servicio de clima no tiene datos (RN-24). Mientras haya datos, la reabre el clima. Una condición forzada cuenta como dato: mientras esté puesta, tampoco se reabre a mano. Para abrir o cerrar las pistas en contra del dato real, el operador fuerza una condición (RN-29). Mientras haya datos y el clima no permita operar, tampoco se reabre a mano una pista cerrada por el operador. |

### Desvíos

| ID | Regla |
|---|---|
| RN-25 | La lista de aeropuertos alternativos, ordenada por distancia desde Córdoba, es: San Luis (`SAOU`), Rosario (`SAAR`), Mendoza (`SAME`), Aeroparque (`SABE`) y Ezeiza (`SAEZ`). Un arribo desviado va al primero de la lista que esté disponible. Siempre hay uno disponible (RN-26). |
| RN-26 | El operador puede marcar un aeropuerto alternativo como no disponible, y entonces se saltea. El sistema no consulta el estado de los otros aeropuertos. Nunca quedan todos no disponibles: si el operador marca el último disponible, San Luis (`SAOU`), el más cercano, vuelve a quedar disponible; y si el último disponible es San Luis, no se puede marcar. |

### Vuelos

| ID | Regla |
|---|---|
| RN-20 | Todo vuelo es un arribo o un despegue. El tipo no cambia. |
| RN-21 | Un vuelo solo cambia de estado por las transiciones de la sección 6. Cualquier otra se rechaza. |
| RN-22 | Solo un arribo puede quedar desviado. |
| RN-23 | Cuando un vuelo se cancela, su slot queda libre. |
| RN-30 | Cada aerolínea ve y opera solo sus vuelos: publicarlos, pedirles slot y cancelarlos. El tablero público muestra los de todas. |
| RN-31 | Solo la aerolínea dueña de un vuelo puede cancelarlo. |
| RN-32 | Un vuelo programado pasa solo a finalizado cuando pasa su bloque. |
| RN-40 | Un vuelo no puede tener el mismo origen y destino. |
| RN-41 | No se puede publicar un vuelo con horario en el pasado. Se compara con el momento en que se publica. |
| RN-43 | El número de vuelo empieza con el código de la aerolínea dueña, seguido de 1 a 4 números. La aerolínea escribe solo los números y el sistema agrega el código: `1550` de AR queda `AR1550`. |
| RN-44 | Una aerolínea no puede tener dos vuelos con el mismo número el mismo día, en hora de Argentina. Otro día sí. Un vuelo cancelado no cuenta, así se puede volver a publicar (RN-28). |
| RN-45 | El origen y el destino se guardan con la primera letra de cada palabra en mayúscula, salvo los conectores como "de" o "del" que no van primeros, y sin espacios de más: `rio de janeiro` queda `Rio de Janeiro`. |

### Datos de un vuelo

| Dato | Qué es |
|---|---|
| Número de vuelo | El código de la aerolínea y de 1 a 4 números, por ejemplo `AR1550` (RN-43). |
| Aerolínea | La dueña del vuelo. |
| Tipo de operación | Arribo o despegue. |
| Origen | Nombre de la ciudad, con la primera letra de cada palabra en mayúscula (RN-45). |
| Destino | Nombre de la ciudad, como el origen. |
| Horario | Cuándo la aerolínea quiere operar. Cuando el vuelo tiene slot, vale el horario del bloque (RN-38). |
| Estado | Uno de los de la sección 6. |

### Tablero

| ID | Regla |
|---|---|
| RN-33 | El tablero se filtra por tipo de operación, estado, aerolínea y fecha. La fecha es el día en hora de Argentina (UTC−3). Si no se filtra por fecha, se muestran los vuelos de hoy en adelante. |
| RN-34 | Se puede buscar por texto en el número de vuelo y en la ciudad. La búsqueda encuentra por el comienzo y no distingue mayúsculas ni tildes: "ar15" encuentra AR1550 y "cordoba", Córdoba. |
| RN-35 | El orden por defecto es por horario. También se puede ordenar por aerolínea. Si dos vuelos empatan en el orden elegido, va primero el de horario más temprano y, si siguen empatados, el que va primero por número de vuelo. |
| RN-36 | Los resultados se muestran de a 20 vuelos por página. |
| RN-37 | Un cambio en un vuelo llega al índice de búsqueda en 60 segundos como máximo. El tablero guarda cada consulta otros 60 segundos, así que el visitante lo ve en 2 minutos como máximo. |
| RN-39 | En el tablero, el horario de un vuelo es el de su bloque si tiene slot, y el publicado si no. Con ese horario se muestra, se ordena y se filtra por fecha. |

## 6. Estados de un vuelo

| Estado | Qué significa | ¿Es final? |
|---|---|---|
| **Pendiente de slot** | El vuelo fue publicado y todavía no tiene slot. | No |
| **Programado** | Tiene un slot asignado. | No |
| **Demorado** | Tenía slot y lo perdió. Espera uno nuevo. | No |
| **Finalizado** | La operación ocurrió. En el tablero se muestra como "Despegó" o "Aterrizó". | Sí |
| **Desviado** | El arribo no pudo aterrizar acá y fue a un aeropuerto alternativo. | Sí |
| **Cancelado** | El vuelo no se va a realizar. | Sí |

### Transiciones válidas

| De | A | Cuándo | Vale para |
|---|---|---|---|
| — | Pendiente de slot | La aerolínea publica el vuelo. | Arribos y despegues |
| Pendiente de slot | Programado | Se le asigna un slot. | Arribos y despegues |
| Programado | Demorado | Se cierra su pista (RN-17), o un arribo se queda con su slot (RN-12). | Solo despegues |
| Demorado | Programado | Se le asigna un slot nuevo. | Solo despegues |
| Programado | Desviado | Se cierra su pista (RN-18). | Solo arribos |
| Programado | Finalizado | Pasa su bloque (RN-32). Es automático. | Arribos y despegues |
| Pendiente de slot, Programado o Demorado | Cancelado | La aerolínea dueña cancela el vuelo (RN-31). | Arribos y despegues |

Con las reglas actuales, un arribo nunca queda demorado: no pierde su slot ante otro vuelo (RN-13, RN-14) y, si se cierra su pista, se desvía (RN-18).

### Ejemplos de transiciones que se rechazan

- De Cancelado, Finalizado o Desviado a cualquier otro estado. En particular, un arribo desviado no se cancela.
- De Pendiente de slot a Finalizado: no se puede operar sin slot.
- De Demorado a Finalizado: primero necesita un slot nuevo.
- Un despegue a Desviado.

## 7. Criterios de aceptación

Cada criterio indica la regla que comprueba.

### Asignación de slots

| ID | Regla | Criterio |
|---|---|---|
| CA-01 | RN-06 | Dado que una aerolínea publica un vuelo, entonces el vuelo queda en "Pendiente de slot" y aparece en el tablero. |
| CA-02 | RN-08 | Dado un vuelo pendiente y un slot libre, cuando la aerolínea pide ese slot, entonces el vuelo queda "Programado" y el slot figura ocupado por ese vuelo. |
| CA-03 | RN-09, RN-14 | Dado un slot ocupado por un vuelo cualquiera, cuando un despegue lo pide, entonces el pedido se rechaza, el slot sigue con su vuelo original y la respuesta incluye los 3 slots libres más cercanos. |
| CA-04 | RN-09, RN-13 | Dado un slot ocupado por un arribo, cuando otro arribo lo pide, entonces el pedido se rechaza y el primer arribo conserva el slot. |
| CA-05 | RN-10 | Dados dos despegues que piden el mismo slot libre al mismo tiempo, entonces exactamente uno queda "Programado" con ese slot y el otro recibe un rechazo. |
| CA-06 | RN-10 | Dado un mismo pedido de slot enviado dos veces por un reintento, entonces el vuelo queda con un solo slot y no se ocupa ningún otro. |
| CA-23 | RN-27 | Dada una pista cerrada, cuando una aerolínea pide un slot en ella, entonces el pedido se rechaza. |

### Prioridad de los arribos

| ID | Regla | Criterio |
|---|---|---|
| CA-07 | RN-11, RN-12 | Dado un slot ocupado por un despegue programado y ninguna otra pista libre a esa hora, cuando un arribo pide ese slot, entonces el arribo queda "Programado" con el slot y el despegue pasa a "Demorado" sin slot. |
| CA-50 | RN-11 | Dado un slot de 05-23 a las 10:00 ocupado por un despegue y la 18-36 libre a las 10:00, cuando un arribo pide el de 05-23, entonces el arribo queda "Programado" en la 18-36 a las 10:00 y el despegue sigue "Programado" con su slot. |
| CA-08 | RN-10, RN-11 | Dados un arribo y un despegue que piden el mismo slot libre al mismo tiempo, entonces el arribo termina con un slot a esa hora (el pedido o, si estaba libre, el de otra pista) y nunca quedan dos vuelos con el mismo slot. Sin otra pista libre, el slot termina siendo del arribo y el despegue queda rechazado o demorado. |
| CA-09 | RN-12 | Dado un despegue que perdió su slot ante un arribo, entonces el tablero lo muestra como "Demorado". |

### Cierre de pistas

| ID | Regla | Criterio |
|---|---|---|
| CA-10 | RN-15 | Dadas las pistas abiertas, cuando el clima pasa a no permitir la operación, entonces todas quedan cerradas sin que intervenga el operador. |
| CA-11 | RN-16 | Dada una pista abierta, cuando el operador la cierra a mano, entonces la pista queda cerrada aunque el clima permita operar. |
| CA-12 | RN-17 | Dada una pista con un despegue programado, cuando la pista se cierra, entonces el despegue pasa a "Demorado" y su slot queda libre. |
| CA-13 | RN-18 | Dada una pista con un arribo programado, cuando la pista se cierra, entonces el arribo pasa a "Desviado". |
| CA-14 | RN-19 | Dado un despegue demorado, cuando la aerolínea le pide un slot libre, entonces vuelve a "Programado". |
| CA-20 | RN-24 | Dado que el servicio de clima no puede obtener los datos, entonces ninguna pista cambia de estado sola, el operador ve un aviso y puede cerrar o reabrir pistas a mano. |
| CA-21 | RN-25 | Dado un arribo que pasa a "Desviado" con todos los alternativos disponibles, entonces se le asigna San Luis (`SAOU`), el más cercano de la lista. |
| CA-22 | RN-26 | Dado que el operador marcó como no disponible el alternativo más cercano, cuando un arribo pasa a "Desviado", entonces se le asigna el siguiente de la lista. |
| CA-43 | RN-26 | Dado que el único alternativo disponible es Rosario (`SAAR`), cuando el operador lo marca como no disponible, entonces Rosario queda no disponible y San Luis (`SAOU`) vuelve a quedar disponible. Dado que el único disponible es San Luis, cuando el operador intenta marcarlo, entonces se rechaza y sigue disponible. |
| CA-24 | RN-16 | Dada una pista cerrada a mano, cuando el clima permite operar, entonces la pista sigue cerrada hasta que el operador la reabre. |
| CA-25 | RN-29 | Dada una condición forzada por el operador que no permite operar, cuando el dato real sí lo permite, entonces las pistas siguen cerradas hasta que el operador quita la condición. |
| CA-40 | RN-42 | Dada una pista cerrada por el clima y el servicio de clima con datos, cuando el operador intenta reabrirla, entonces se rechaza y la pista sigue cerrada. |
| CA-41 | RN-17 | Dado un despegue cuyo bloque ya empezó, cuando se cierra su pista, entonces conserva su slot y sigue "Programado". |
| CA-49 | RN-17, RN-18 | Dada una pista con vuelos a las 14:15, 14:30, 14:45 y 15:00, cuando se cierra a las 14:00 por tormenta y se reabre a las 14:30, entonces pierden el slot solo los de 14:15 y 14:30 (el despegue queda demorado y el arribo, desviado), y los de 14:45 y 15:00 siguen "Programado". |
| CA-42 | RN-42 | Dada una pista cerrada por el operador y el servicio de clima con datos que no permiten operar, cuando el operador intenta reabrirla, entonces se rechaza y la pista sigue cerrada. |

### Estados y roles

| ID | Regla | Criterio |
|---|---|---|
| CA-15 | RN-21 | Dado un vuelo cancelado, finalizado o desviado, cuando se intenta cambiar su estado o asignarle un slot, entonces la operación se rechaza y el vuelo no cambia. |
| CA-16 | RN-22 | Dado un despegue, entonces ninguna operación lo deja en "Desviado". |
| CA-17 | RN-23 | Dado un vuelo programado, cuando se cancela, entonces su slot queda libre y otro vuelo puede pedirlo. |
| CA-18 | Sección 3 | Dado un visitante sin sesión, entonces puede ver y buscar en el tablero, y no puede publicar vuelos, pedir slots ni administrar pistas. |
| CA-19 | Sección 3 | Dada una aerolínea con sesión, entonces no puede dar de alta, cerrar ni reabrir pistas. |
| CA-26 | RN-30, RN-31 | Dada una aerolínea con sesión, cuando intenta pedir un slot para un vuelo de otra aerolínea o cancelarlo, entonces la operación se rechaza y el vuelo no cambia. |
| CA-27 | RN-32 | Dado un vuelo programado, cuando pasa su bloque, entonces queda "Finalizado" sin que nadie lo marque. |
| CA-34 | RN-40 | Dado un vuelo con origen y destino iguales, cuando la aerolínea lo publica, entonces se rechaza. |
| CA-35 | RN-41 | Dado un vuelo con horario anterior al momento de publicarlo, cuando la aerolínea lo publica, entonces se rechaza. |
| CA-44 | RN-43 | Dada la aerolínea AR, cuando publica un vuelo con el número `1550`, entonces queda `AR1550`. Cuando lo publica con `AR1550`, `LA1550` o un número con letras o de más de 4 cifras, entonces se rechaza. |
| CA-45 | RN-44 | Dado un vuelo AR1550 publicado para un día, cuando la aerolínea publica otro AR1550 para ese mismo día, entonces se rechaza; para otro día, se acepta. Si el primero está cancelado, también se acepta el mismo día. |
| CA-46 | RN-45 | Dado un vuelo publicado con destino `buenos aires`, entonces el tablero lo muestra como `Buenos Aires`. |
| CA-47 | RN-38, RN-09 | Dado un vuelo pendiente publicado a las 11:55, cuando la aerolínea pide el slot de las 11:45 o el de las 13:00, entonces se rechaza; el de las 12:00 y el de las 12:45 se aceptan. Si el de las 12:00 está ocupado, los libres que se sugieren son de las 12:00 a las 12:45. |
| CA-48 | RN-38 | Dado un despegue de las 14:15 que quedó demorado, cuando la aerolínea pide un slot a las 16:00, entonces se acepta uno de las 16:00 a las 22:00 y se rechaza uno que ya empezó o uno de las 22:15. Si el despegue era para dentro de diez días y quedó demorado hoy, se acepta uno desde su horario publicado hasta seis horas después, y no uno anterior. |
| CA-51 | RN-09, RN-38 | Dado un despegue publicado a las 6:00 y los 10 slots de las 6:00 a las 7:00 ocupados, en las dos pistas, cuando la aerolínea pide uno de ellos, entonces se rechaza sin libres para pedir y se informan los 3 primeros libres desde las 7:15. Si queda uno libre entre las 6:00 y las 7:00, se sugiere solo ese. Pedir uno de los de después responde que está fuera del horario permitido. |
| CA-28 | RN-28 | Dado un vuelo programado, cuando la aerolínea pide otro slot para él, entonces el pedido se rechaza y el vuelo conserva su slot. |

### Tablero

| ID | Regla | Criterio |
|---|---|---|
| CA-29 | RN-33, RN-36 | Dado un tablero con más de 20 vuelos, cuando un visitante filtra por tipo de operación, entonces ve solo vuelos de ese tipo, de a 20 por página. |
| CA-30 | RN-34 | Dado un vuelo `AR1550`, cuando un visitante busca "AR1550" o el nombre de su ciudad de origen o destino, entonces el vuelo aparece en los resultados. |
| CA-31 | RN-35 | Dado un visitante que busca sin elegir orden, entonces los vuelos aparecen ordenados por horario. |
| CA-32 | RN-37 | Dado un vuelo que cambia de estado, entonces el cambio se ve en el tablero antes de que pasen 2 minutos. |
| CA-33 | RN-38, RN-39 | Dado un vuelo publicado para las 14:30, cuando la aerolínea pide un slot libre en el bloque de las 18:00, entonces se le asigna y el tablero lo muestra a las 18:00. |
| CA-36 | RN-34 | Dado un vuelo `AR1550` con origen Córdoba, cuando un visitante busca "ar15" o "cordoba", entonces el vuelo aparece en los resultados. |
| CA-37 | RN-33, RN-39 | Dado un vuelo con horario a las 23:30 del 23/10 en hora de Argentina, cuando un visitante filtra por el 23/10, entonces el vuelo aparece en los resultados, aunque en UTC sea el 24/10. |
| CA-38 | RN-33 | Dado un vuelo de ayer y uno de hoy, cuando un visitante abre el tablero sin elegir fecha, entonces ve solo el de hoy. |
| CA-39 | RN-35 | Dados dos vuelos de la misma aerolínea, uno a las 10:00 y otro a las 09:00, cuando un visitante ordena por aerolínea, entonces el de las 09:00 aparece primero. Si tuvieran el mismo horario, aparecería primero el que va antes por número de vuelo. |

## 8. Fuera de alcance

- **Ventas:** pasajes, reservas, pagos y cualquier cosa relacionada.
- **Pasajeros con cuenta:** no hay registro ni inicio de sesión de pasajeros, ni avisos personalizados.
- **Registro de cuentas:** las cuentas de aerolínea y de operador se cargan al arrancar.
- **Más de un aeropuerto:** no se coordinan slots con el aeropuerto del otro extremo del vuelo, ni se consulta el estado ni el clima de los aeropuertos alternativos.
- **Reasignación automática:** el sistema no le busca un slot nuevo a un vuelo demorado; lo pide la aerolínea.
- **Cambio de slot:** un vuelo programado no cambia de slot; se cancela y se publica de nuevo.
- **Operación del día del vuelo:** embarque, puertas, rodaje, equipaje y control de tráfico aéreo.
- **Slots de duración variable** según el tipo de avión o de operación.
- **Bonus del enunciado:** no se toma ninguno (decisión 17.1).

## 9. Pendiente de definir

Puntos que las decisiones tomadas no resuelven. Cada uno necesita una decisión del equipo antes de implementarse.

| # | Pendiente | Afecta a |
|---|---|---|
| 1 | **Resuelto en la versión 0.3:** un bloque dura 15 minutos (decisión 18). | RN-03 |
| 2 | **Resuelto en la versión 0.3:** se informan los 3 slots libres más cercanos (decisión 18). | RN-09, F-04 |
| 3 | **Resuelto en la versión 0.3:** el cierre alcanza a todos los vuelos con slot en esa pista de ahí en adelante (decisión 18). | RN-17, RN-18 |
| 4 | **Resuelto en la versión 0.3:** no se puede pedir un slot en una pista cerrada (decisión 18). | RN-27 |
| 5 | **Resuelto en la versión 0.3:** una pista cerrada a mano la reabre el operador (decisión 18). | RN-16, F-11 |
| 6 | **Resuelto en la versión 0.3:** un vuelo pasa a finalizado solo, al pasar su bloque (decisión 18). | RN-32, F-22 |
| 7 | **Resuelto en la versión 0.3:** cancela la aerolínea dueña; un arribo desviado no se cancela (decisión 18). | RN-31, F-06 |
| 8 | **Resuelto en la versión 0.3:** el slot de un vuelo programado no se cambia (decisión 18). | RN-28 |
| 9 | **Resuelto en la versión 0.3:** cada aerolínea ve y opera solo sus vuelos (decisión 18). | RN-30, F-07 |
| 10 | **Resuelto en la versión 0.3:** las cuentas se cargan al arrancar (decisión 18). | Sección 3 |
| 11 | **Resuelto en la versión 0.3:** filtros, búsqueda por texto, órdenes y paginación (decisiones 14.1 y 14.4). | RN-33 a RN-36, F-14 |
| 12 | **Resuelto en la versión 0.3:** se suman número de vuelo y ámbito (decisión 18). **En la versión 0.12** se saca el ámbito (decisión 23.17). | Sección 5, F-02 |
| 13 | **Resuelto en la versión 0.2:** la aptitud operativa es una sola (decisión 6.7). | RN-15, F-18 |
| 14 | **Resuelto en la versión 0.5:** se consumen las notificaciones por email de Recién hecho, para avisarle a la aerolínea cuando el clima le demora o le desvía un vuelo (decisión 27.1). | F-19 |
| 15 | **Resuelto en la versión 0.3:** la lista de alternativos es SAOU, SAAR, SAME, SABE y SAEZ (decisión 18). | RN-25, F-20 |
| 16 | **Resuelto en la versión 0.3:** no se contempla; se asume que siempre hay un alternativo disponible (decisión 18). **En la versión 0.8** el sistema lo garantiza: si se marca el último, vuelve San Luis (decisión 23.9). | RN-25, RN-26, CA-43 |
| 17 | **Resuelto en la versión 0.3:** la condición forzada dura hasta que el operador la quita y manda sobre el dato real (decisión 18). Cómo se entera el sistema de que Clima no tiene datos es de arquitectura: es el evento "Clima sin datos" de la sección 4 de decisiones.md, que se suma al ADR-005 en su validación. | RN-24, RN-29, F-12, F-21 |
| 18 | **Resuelto en la versión 0.3:** el bloque pedido no tiene que coincidir con el horario publicado; con slot, vale el horario del bloque (decisión 18). Apareció al escribir los endpoints de Vuelos. | RN-38, RN-39 |
| 19 | **Resuelto en la versión 0.3:** un vuelo no puede tener el mismo origen y destino (decisión 18). Apareció en la revisión del pull request #19. | RN-40 |
| 20 | **Resuelto en la versión 0.3:** no se publica un vuelo con horario en el pasado (decisión 18). Apareció en la revisión del pull request #19. | RN-41 |
| 21 | **Resuelto en la versión 0.5:** sin filtro de fecha se muestran los vuelos de hoy en adelante, y los empates se ordenan por horario y después por número de vuelo (decisión 18). Apareció al escribir el ADR-006. | RN-33, RN-35 |

## 10. Historial de cambios

Cuando una regla cambia, no se borra: se agrega una fila acá que dice qué cambió y por qué.

| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | 8/10/2026 | Primera versión, a partir de las decisiones del equipo del 7/10/2026. |
| 0.2 | 8/10/2026 | Incorpora las decisiones que entraron con el contrato de Clima. El aeropuerto es Córdoba (2.8, RN-01). La aptitud es una sola y cierra todas las pistas (6.7, RN-15, CA-10). Los arribos desviados van al alternativo más cercano disponible (2.9, RN-18, RN-25, RN-26, F-20). Si Clima no tiene datos, decide el operador (6.19, RN-24, F-21). El clima forzado no sale hacia otros grupos (6.18, F-12). Se cierra el pendiente 13 y se abren el 15, el 16 y el 17. |
| 0.3 | 19/10/2026 | Incorpora las decisiones 14.1, 14.2, 14.4, 17.1 y 18. Bloques de 15 minutos (RN-03). Se informan los 3 libres más cercanos (RN-09, F-04, CA-03). El cierre alcanza a los vuelos de ahí en adelante (RN-17, RN-18). Nuevas reglas: no se pide slot en pista cerrada (RN-27), no se cambia el slot (RN-28), duración de la condición forzada (RN-29), cada aerolínea opera solo sus vuelos (RN-30, RN-31), finalizado automático (RN-32, F-22) las del tablero (RN-33 a RN-37) el horario que vale cuando el vuelo tiene slot (RN-38, RN-39) y dos validaciones al publicar (RN-40, RN-41). El atraso del tablero queda en 2 minutos: 60 segundos del índice más 60 de la caché (RN-37, 10.3). Se suman los datos del vuelo, la lista de alternativos (RN-25), las cuentas cargadas al arrancar y los criterios CA-23 a CA-35. Se anuncia que no se toma ningún bonus. Se cierran todos los pendientes salvo el 14. |
| 0.4 | 22/10/2026 | Incorpora las decisiones 14.8 y 14.9. La búsqueda por texto encuentra por el comienzo y no distingue mayúsculas ni tildes (RN-34). La fecha del tablero es el día en hora de Argentina (RN-33). Se suman los criterios CA-36 y CA-37, y se abre el pendiente 21. |
| 0.5 | 30/10/2026 | Incorpora el pendiente 21 de la decisión 18. Sin filtro de fecha, el tablero muestra los vuelos de hoy en adelante (RN-33). Los empates se ordenan por horario y después por número de vuelo (RN-35). Se suman los criterios CA-38 y CA-39 y se cierra el pendiente 21. Incorpora también la 27.1: F-19 pasa a ser el aviso por email a la aerolínea cuando el clima le demora o le desvía un vuelo, y se cierra el pendiente 14. |
| 0.6 | 9/11/2026 | Incorpora la 23.4: una pista cerrada por el clima solo se reabre a mano cuando Clima no tiene datos (RN-42, CA-40). Lo pidió Male en la revisión del #53. Aclara que el cierre alcanza a los bloques que todavía no empezaron, como dice la decisión 18 (pendiente 3), en RN-17, RN-18 y CA-41. |
| 0.7 | 9/11/2026 | Incorpora la 23.6: mientras Clima tenga datos que no permiten operar, tampoco se reabre a mano una pista cerrada por el operador (RN-42, CA-42). Apareció en la revisión del #73: cerrar a mano una pista que cerró el clima y reabrirla dejaba una pista abierta con mal clima. |
| 0.8 | 4/12/2026 | Incorpora la 23.9: nunca quedan todos los alternativos no disponibles; si se marca el último, vuelve San Luis (RN-25, RN-26, CA-43). Deja de estar fuera de alcance el caso sin alternativo disponible, que el pendiente 16 había dejado como supuesto. |
| 0.9 | 4/12/2026 | Incorpora la 23.11: la aerolínea escribe solo los números del vuelo y el sistema agrega su código adelante (RN-43, CA-44). Antes se podía publicar un vuelo sin código, como `3500`, o con el de otra aerolínea. |
| 0.10 | 4/12/2026 | Incorpora la 23.12: no se repite un número de vuelo el mismo día, salvo que el anterior esté cancelado (RN-44, CA-45). |
| 0.11 | 4/12/2026 | Incorpora la 23.15: el origen y el destino se guardan con mayúscula inicial en cada palabra (RN-45, CA-46). |
| 0.12 | 4/12/2026 | Incorpora la 23.17: los vuelos dejan de tener ámbito (nacional o internacional), y el tablero ya no se ordena por ámbito (sección 5, RN-35). |
| 0.13 | 4/12/2026 | Incorpora la 23.18: el slot no puede empezar antes del horario publicado, y los libres que se sugieren tampoco (RN-38, RN-09, CA-47). |
| 0.14 | 10/12/2026 | Incorpora la 23.19: el slot tiene un límite hacia adelante (una hora después del horario publicado, o seis horas desde el pedido si el vuelo está demorado) y nunca puede ser un bloque que ya empezó (RN-38, CA-47, CA-48). |
| 0.15 | 10/12/2026 | Incorpora la 23.20: la ventana de un vuelo demorado se cuenta desde el bloque que perdió, no desde el pedido (RN-38, CA-48). |
| 0.16 | 10/12/2026 | Incorpora la 23.21: un cierre de pista ya no libera todos los slots de ahí en adelante, sino solo los de los vuelos que iban a operar con la pista cerrada, de a un bloque (RN-17, RN-18, CA-49). |
| 0.17 | 10/12/2026 | Incorpora la 23.22, que reemplaza a la 23.20: la ventana de un demorado se cuenta desde el pedido, o desde su horario publicado si todavía no llegó, y no desde el bloque que perdió (RN-38, CA-48). |
| 0.18 | 10/12/2026 | Incorpora la 23.23: un arribo que pide el slot de un despegue va a otra pista libre del mismo bloque, si la hay, y el despegue conserva su slot (RN-07, RN-11, CA-07, CA-08, CA-50). |
| 0.19 | 10/12/2026 | Incorpora la 23.24: si en la ventana del vuelo no queda ningún slot libre, se informan los 3 primeros libres de después, para publicarlo de nuevo con ese horario (RN-09, CA-51). |
