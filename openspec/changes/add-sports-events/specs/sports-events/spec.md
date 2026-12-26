# Spec Delta

## Purpose

Ofrecer una cartelera de eventos deportivos obtenida de fútbol en la TV y mapear sus canales principales a los canales en directo del proveedor IPTV activo del usuario, con una sección web propia.

## ADDED Requirements

### Requirement: Cartelera de eventos acotada y autenticada
La API SHALL exponer `GET /api/v1/sources/{id}/events` solo para una sesión y fuente propias, consultando la fuente pública fija de fútbol en la TV con destino permitido, timeout, tamaño y número de filas/días/eventos acotados. SHALL devolver días con eventos que tengan hora, deporte, competición, equipos y al menos un canal reconocido por el mapeo histórico, omitiendo anuncios y filas sin canales mapeados.

#### Scenario: Cartelera disponible
- **WHEN** el usuario autenticado consulta los eventos de su fuente y la página pública devuelve tablas de fechas con partidos y canales conocidos
- **THEN** la API responde 200 con días ordenados, eventos con hora/deporte/competición/equipos y canales normalizados, IDs estables y cabecera `Cache-Control: private, no-store`

#### Scenario: Filas publicitarias o sin mapeo
- **WHEN** una fila únicamente tiene enlaces promocionales, canales no mapeados o datos inválidos
- **THEN** no se incluye en la respuesta y no se expone ningún texto o URL de anuncio como canal del evento

#### Scenario: Fuente caída o página inválida
- **WHEN** la descarga falla, supera los límites o la página no contiene tablas válidas y no hay caché utilizable
- **THEN** la API responde 502/504 saneado sin inventar eventos y la web muestra un estado recuperable

### Requirement: Mapeo de eventos a canales del proveedor activo
La API SHALL reutilizar los recursos históricos de mapeo y variantes para resolver cada canal de evento contra los canales `live` de la generación activa de la fuente del usuario, tanto Xtream como M3U. SHALL normalizar prefijos de proveedor, acentos, calidad y variantes `M+/M.`, devolver todas las variantes distintas por ID en `variants` ordenadas por prioridad/calidad y conservar la mejor como `provider`; los canales sin coincidencia permanecerán sin `provider`. La web SHALL permitir escoger entre todas las variantes (calidades o señales repetidas) antes de reproducir.

#### Scenario: Canal principal presente en el proveedor
- **WHEN** el evento tiene un canal como `M+ LIGA DE CAMPEONES` y la fuente activa contiene variantes `M. LIGA DE CAMPEONES 1 HD` o `M+ LIGA DE CAMPEONES 2 FHD`
- **THEN** el evento devuelve el canal canónico con todas sus variantes disponibles (hasta 16) ordenadas por alias y calidad, con el mejor `provider` primero y un `Item` opaco reproducible por variante

#### Scenario: Variantes de calidad y proveedor alternativo
- **WHEN** el proveedor nombra el mismo canal con prefijo de país/operador, marca `Movistar` o varias calidades
- **THEN** se conservan las variantes distintas del grupo (incluidas entradas repetidas con distinto ID) ordenadas por prioridad y calidad, sin fusionar señales distintas ni consultar URLs de reproducción

#### Scenario: Canal no disponible y catálogo no listo
- **WHEN** un canal mapeado no existe en la generación activa o el catálogo aún se está preparando
- **THEN** un canal ausente se devuelve sin `provider` para mostrarse como no disponible; un catálogo no listo responde `503 CATALOG_NOT_READY` sin listar canales ajenos

#### Scenario: Evento UFC
- **WHEN** un evento contiene UFC y fase Prelims o Main
- **THEN** se añaden las preferencias históricas de canales UFC deduplicadas contra los canales ya mapeados

### Requirement: Caché y degradación de la cartelera
La API SHALL cachear la cartelera en memoria con descarga única en vuelo, TTL corto y conservación acotada del último resultado válido ante fallos, sin bloquear ni exponer credenciales o URLs privadas.

#### Scenario: Consultas repetidas
- **WHEN** dos usuarios o peticiones consultan la cartelera dentro del TTL
- **THEN** se reutiliza la caché y no se repite la descarga al origen

#### Scenario: Fallo temporal tras datos válidos
- **WHEN** la fuente pública falla después de una descarga correcta todavía dentro de la ventana de gracia
- **THEN** la API devuelve la última cartelera con `stale:true` hasta que expire la gracia, y después responde error saneado

### Requirement: Sección web Eventos
La web SHALL mostrar la cartelera en una ruta `/eventos` accesible desde la navegación, cargada bajo demanda y solo con la capacidad `sports-events`, con la composición «Sintonizador»: lista de eventos a la izquierda y panel fijo de sintonía a la derecha (hoja inferior en móvil). SHALL permitir cambiar de día, filtrar por deporte, buscar por equipo/competición/canal y filtrar solo eventos con algún canal disponible. Si un canal tiene varias calidades o señales repetidas SHALL ofrecer un selector accesible para elegir la variante activa antes de reproducir; cada canal resuelto SHALL abrir el reproductor de directo existente con la navegación propia y los no resueltos SHALL indicarse como no disponibles. Al abrir el día actual, SHALL desplazar automáticamente la lista al evento más cercano a la hora actual que haya empezado hace poco (hasta 180 min) o esté a punto de empezar (hasta 60 min), preseleccionarlo en el sintonizador y respetar `prefers-reduced-motion`.

#### Scenario: Navegación y filtros
- **WHEN** el usuario abre Eventos con una fuente activa y la API anuncia `sports-events`
- **THEN** ve los días disponibles, la lista con hora/deporte/competición/equipos/canales y el sintonizador del evento seleccionado; puede cambiar de día, buscar y filtrar sin recargar la página ni desbordar el documento en móvil

#### Scenario: Desplazamiento automático al evento próximo o recién empezado
- **WHEN** el usuario abre Eventos en el día actual y hay eventos dentro de la ventana de 60 min antes / 180 min después de la hora actual
- **THEN** la lista se desplaza automáticamente al evento más cercano a la hora actual, queda seleccionado en el sintonizador y la animación se desactiva con movimiento reducido; si no hay eventos en esa ventana no fuerza un desplazamiento

#### Scenario: Abrir un canal del evento
- **WHEN** el usuario pulsa un canal resuelto de una tarjeta
- **THEN** navega a la ruta de directo del canal con su origen y contexto de navegación y puede volver a Eventos conservando la sección

#### Scenario: Estados y accesibilidad
- **WHEN** los eventos están cargando, vacíos, obsoletos, fallan o la API no anuncia la capacidad
- **THEN** se muestran estados claros y accionables con foco visible, objetivos táctiles de 44 px y atribución visible a Fútbol en la TV sin simular eventos ni canales
