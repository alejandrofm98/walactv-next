# Proposal

## Why

Tras la primera pasada de navegación y paleta, el usuario pidió completar el resto de mejoras de experiencia: pulir textos y colores, preferencias de navegación, guía de directo más viva, búsqueda con historial, selector de categorías en mosaico con recuento, Multivista 2×2 y Picture-in-Picture para el reproductor.

## What Changes

- Nueva paleta grafito frío + rosa coral en todos los estilos, y limpieza de textos de relleno en acceso, conexión, Inicio, catálogo, ajustes, ficha y reproductor.
- Barra inferior móvil, buscador global con atajos e historial de búsquedas recientes, filtros rápidos en chips, orden por sección (predeterminado, A-Z, Z-A), sección inicial configurable y vista de canales recordada.
- Guía TV en línea de tiempo con bloques de programa, línea «Ahora», carga automática al acercarse al final y refresco periódico de la guía en cliente.
- Selector de grupos/categorías en mosaico con recuento por categoría y orden alfabético.
- Multivista 2×2 en `/multivista`: hasta cuatro canales en directo, audio exclusivo por recuadro, selector de canal con búsqueda, pantalla completa por recuadro y cierre de reproducciones al salir o cambiar de canal. Depende de las conexiones simultáneas que permita el proveedor; un límite del proveedor se muestra como error recuperable del recuadro.
- Picture-in-Picture nativo en el reproductor VOD y de directo cuando el navegador lo permite.
- Guía por lotes (`GET /sources/{id}/live/guides`) con `programs` y recuento opcional `count` en categorías del catálogo persistido.

Fuera de alcance: catch-up si el proveedor no expone un contrato de archivo verificable, Multivista con más de cuatro canales, reproducción simultánea por encima de `max_connections` del proveedor y mini-reproductor persistente entre rutas fuera del Picture-in-Picture nativo.

## Capabilities

### New Capabilities

- `live-multiview`: rejilla 2×2 de canales en directo con audio exclusivo, selector de canal y gestión de conexiones del proveedor.

### Modified Capabilities

- `catalog-navigation`: preferencias de orden por sección y sección inicial; mosaico de categorías con recuento.
- `live-program-guide`: carga por lotes con programas, refresco en cliente y carga automática en la guía TV.

## Impact

API Go: `live_guide.go` (programas y lote de guía), `discovery_catalog.go`/`sources.go` (recuento de categorías) y `api.go` (capacidad `live-guide-batch`). Web Angular: estilos globales y de componentes (paleta), `library.*`, `library-live-guide`, `library-categories`, `library-search`, `player.*`, componentes nuevos `features/multiview/*`, ruta `/multivista` e iconos locales. Documentación: `DESIGN.md`, `docs/api-contract.md`. Sin migraciones de base de datos ni cambios de secretos.
