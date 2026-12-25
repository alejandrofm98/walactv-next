# Tasks

## 1. API

- [x] 1.1 Añadir `programs` a la respuesta de guía y mantener `current`/`next`; prueba determinista del lote.
- [x] 1.2 Mantener `GET /sources/{id}/live/guides` acotado (24 IDs, 8 sin caché, presupuesto 8 s, límites compartidos) y anunciar `live-guide-batch`.
- [x] 1.3 Añadir `count` opcional a las categorías del catálogo persistido (`dbCategories`) y al modelo web `Category`.

## 2. Web: navegación, paleta y textos

- [x] 2.1 Migrar la paleta global y de componentes a grafito + rosa coral; actualizar `DESIGN.md`.
- [x] 2.2 Barra inferior móvil, buscador global con atajos y historial reciente, filtros rápidos, orden por sección y sección inicial en Ajustes.
- [x] 2.3 Limpiar textos de relleno en acceso, conexión, Inicio, catálogo, ajustes, ficha y reproductor.
- [x] 2.4 Selector de categorías en mosaico con recuento y orden A-Z.
- [x] 2.5 Guía TV con línea de tiempo, carga automática al hacer scroll, cooldown y refresco de «Ahora» (TTL 180 s).

## 3. Multivista y Picture-in-Picture

- [x] 3.1 Componente de recuadro con apertura de playback, carga HLS/MP4, heartbeat, cierre y errores recuperables (incluido `PLAYBACK_LIMIT`).
- [x] 3.2 Pantalla `/multivista` 2×2 con selector de canal, búsqueda, canales ya elegidos deshabilitados, audio exclusivo, pantalla completa por recuadro y vaciado.
- [x] 3.3 Acceso a Multivista desde el catálogo de Directo y enlace de vuelta.
- [x] 3.4 Botón Picture-in-Picture nativo en reproductor VOD y directo cuando el navegador lo permite.

## 4. Verificación

- [x] 4.1 `npm run build` sin errores ni avisos de presupuesto CSS.
- [x] 4.2 Pruebas Go deterministas del lote de guía y categorías; `go vet` del paquete.
- [x] 4.3 Recorrido en navegador a 320/390/768/1440 px: login, Inicio, Directo, buscador, mosaico, guía TV, Multivista y Ajustes; sin desbordamiento horizontal. Verificado con API simulada: 0 px de desbordamiento en `/`, `/directo`, `/peliculas`, `/series`, `/mi-lista`, `/cuenta` y `/multivista` a 320/390/768/1440; buscador con historial, mosaico con recuento y A-Z, guía TV con carga automática 8→16, Multivista con 3 canales simultáneos, audio exclusivo, cierre al salir y PiP nativo activo en Chromium.
- [ ] 4.4 Comprobación real del proveedor (guía con varios programas, conexiones simultáneas de Multivista y PiP) coordinada por el agente principal. Comprobado en local: el proveedor responde rápido a `get_short_epg` y `get_simple_data_table` pero devuelve `empty` para los canales muestreados; catálogo activo con 928 categorías live con `count`; login/salud correctos.
- [ ] 4.5 Suite Go completa (`go test ./...`): el único fallo es `TestVODGatewayTranscodesMatroskaFixtureAndSeeksWithoutParallelUpstream` (rango de bytes upstream en transcode VOD, ajeno a estos cambios); pruebas nuevas y `go vet` pasan.
