# Proposal

## Why

La web y la API nuevas no ofrecen todavía una cartelera de eventos deportivos. La versión anterior sí consultaba `futbolenlatv.es/deporte` y mapeaba sus canales a los del proveedor mediante recursos del scraper Python (`walactv-scrapper`). El usuario quiere recuperar ese flujo en la API Go actual, reutilizando el mapeo histórico y resolviéndolo contra los canales que ya existen en la fuente IPTV activa de cada cuenta.

## What Changes

- Añadir `GET /api/v1/sources/{id}/events`: descarga acotada y cacheada de la cartelera pública de `futbolenlatv.es/deporte`, parseada en Go con `golang.org/x/net/html`, sin ejecutar Python ni depender del scraper anterior.
- Incorporar a la API los recursos históricos `mapeo_canales_futbol_en_tv.json` y `canales.json` del repositorio `walactv-scrapper`, normalizando prefijos de proveedor, calidades, variantes `M+/M.` y nombres alternativos.
- Resolver cada canal de evento contra los canales `live` de la generación activa de la fuente del usuario (Xtream o M3U), eligiendo la mejor variante disponible y devolviendo el `CatalogItem` autorizado; los canales no presentes se conservan sin proveedor para mostrarse como no disponibles. Se mantiene el fallback manual histórico de UFC.
- Añadir la capacidad `sports-events`, el cliente Angular y la sección `/eventos` con navegación de días, filtros de deporte/búsqueda, filtro de disponibilidad, tarjetas editoriales y acceso directo al reproductor de directo.
- Actualizar contrato API, documentación de verificación local y pruebas deterministas.

Fuera de alcance: persistir eventos en PostgreSQL, portar generación de imágenes/logos/banderas del scraper Python, Acestream, importar datos o bases del proyecto anterior, y publicar o desplegar. No se requiere migración SQL.

## Capabilities

### New Capabilities

- `sports-events`: cartelera deportiva cacheada y mapeo de sus canales a los canales `live` vigentes de la fuente IPTV del usuario, con sección web propia.

### Modified Capabilities

Ninguna.

## Impact

API Go (parser, caché, aliases embebidos, endpoint autenticado y capacidad de versión), web Angular (ruta, navegación, componente y cliente API), recursos embebidos copiados de `walactv-scrapper`, documentación y pruebas. La fuente pública se consulta con cliente HTTP aislado, sin credenciales y con destino fijo; las respuestas solo exponen IDs, títulos, categorías, idioma e imágenes opacas ya autorizadas del catálogo activo.
