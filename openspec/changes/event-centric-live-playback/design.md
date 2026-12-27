# Design

## Contexto

`GET /api/v1/sources/{id}/events` ya devuelve cada evento con sus canales normalizados y todas las variantes de señal resueltas contra el catálogo activo. `LibraryEventsComponent` las presenta en el sintonizador y `HomeSportsComponent` abre directamente la primera señal disponible. Sin embargo, el reproductor de directo solo recibe el `CatalogItem` del canal y el contexto de catálogo; no sabe que forma parte de un evento.

## Decisiones

- **Contexto de navegación acotado y validado**: `buildLiveEventContext` crea un objeto `liveEvent` con usuario, fuente, datos públicos del evento y canales/señales (`CatalogItem` saneados, máx. 32 canales y 16 variantes por canal). Viaja en `history.state` junto a `catalogContext`, sobrevive a la canonicalización de la URL y a una recarga de la entrada, y se descarta si no coinciden usuario, fuente, evento o señal actual. No se persiste en servidor ni incluye URLs o credenciales.
- **Reproductor centrado en el evento**: si el contexto es válido, la cabecera muestra equipos como `h1`, deporte/competición/fase como entradilla, horario y canal como metadatos secundarios; si no lo es, conserva el título de canal actual. La Media Session usa el nombre del evento y el canal como artista.
- **Cambio de señal dentro del evento**: el botón «Otros canales» / «Otras señales» abre el panel de canales en la pestaña «Del evento», agrupado por canal y con calidad, título, opción para duplicados y marca «En emisión». Elegir otra señal navega con el contexto actualizado; el reproductor conserva el evento y la nueva selección. El panel también ofrece «Todos los canales» con la búsqueda existente.
- **Zapping general explícito**: los botones anterior/siguiente y la lista completa navegan sin `liveEvent`; el contexto se limpia y vuelve la cabecera de canal. Así nunca se atribuye a un evento un canal que no lo emite.
- **Accesibilidad y móvil**: panel con `role=tablist`/`tabpanel`, botones de 44 px, foco al abrir/cerrar y Escape; en móvil el sintonizador de Eventos se eleva sobre la barra inferior. El retorno contextual usa `/eventos` cuando el catálogo de origen era Eventos.

## Riesgos y límites

- Si el proveedor cambia los IDs entre la cartelera y la reproducción, el contexto se descarta y se muestra el canal; no se muestra un evento equivocado.
- La lista de canales del evento es una instantánea de la última cartelera cargada (TTL de 2 min en la API); las señales siguen autorizándose en cada reproducción en Go.
- Solo aplica a eventos deportivos; la guía EPG general no infiere eventos equivalentes por título.
