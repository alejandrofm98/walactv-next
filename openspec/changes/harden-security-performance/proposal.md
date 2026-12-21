# Proposal

## Why

La auditoría estática de diciembre de 2026 encontró riesgos de seguridad y problemas de rendimiento, fiabilidad y mantenibilidad que ya afectan al uso cotidiano y al coste de las peticiones:

- El límite de login puede bloquear selectivamente una cuenta desde otra IP y no cumple la clave cliente + nombre de usuario normalizado que ya exige `private-session-library`; además, Nginx limita solo el login por IP y no el resto de API con la misma precisión.
- Cada petición autenticada hace lectura de sesión y un `UPDATE` deslizante; las rutas de fuentes/playback repiten otra consulta de sesión. Favoritos y progreso añaden N+1 y escaneos JSONB sobre episodios cacheados.
- Faltan CSP y cabeceras adicionales; `/api/` desactiva buffering para JSON y usa un timeout uniforme de 60 s; el estado privado en memoria y la réplica única no están suficientemente reflejados en la configuración operativa.
- La consulta unificada evalúa dos veces un CTE muy costoso y envuelve columnas ya normalizadas con funciones que dificultan índices; la sincronización inserta fila a fila y borra la generación anterior dentro de la transacción de publicación.
- La lectura de metadata puede bloquearse verificando IDs externos en TMDB y reintenta en cada GET tras un fallo; el scheduler comparte un contexto de 10 s entre hasta 100 fuentes; el janitor nunca se detiene.
- Quedan un endpoint Ace Stream con un canal de ejemplo fabricado, mensajes de error de API en inglés, trabajo bcrypt evitable en administración y consultas redundantes en preferencias.
- `LibraryComponent` y `PlayerComponent` concentran miles de líneas, estilos inline que superan el budget de componente, doble suscripción a la ruta en Library, `localStorage` directo y confirmaciones con `window.confirm`; `styles.css` acumula duplicados y `!important`.

## What Changes

- **Acceso y sesión:** limitar login por combinación de cliente confiable y usuario normalizado, contar intentos antes de comprobar la contraseña para evitar carreras, limpiar el presupuesto correcto tras un login válido y no consumir el presupuesto de la persona titular con intentos de otros clientes. Resolver la sesión con una lectura por petición y renovación deslizante acotada, reutilizar la sesión ya validada en las comprobaciones de fuentes/playback y conservar la revocación inmediata.
- **Cabeceras y proxy:** añadir CSP verificada contra la build real, Permissions-Policy y HSTS cuando corresponda; mantener los recursos propios que necesitan reproducción y workers; separar el proxy JSON del de medios (`/api/v1/media/`) con buffering y timeouts alineados al máximo documentado del API; documentar la restricción de réplica única y estado en memoria.
- **Catálogo:** calcular conteo y página de la consulta unificada con una sola evaluación del conjunto agrupado, conservar filtros/orden/agrupación y evitar funciones SQL sobre columnas ya normalizadas; insertar categorías y entradas por lotes, publicar la generación activa en una transacción corta y limpiar la generación anterior después del commit en tareas acotadas y reintentables. Cualquier índice o tabla adicional se decidirá tras medir y será una migración aditiva.
- **Trabajo remoto y ciclo de vida:** sacar la verificación de IDs externos del camino de lectura de metadata a un trabajo acotado, deduplicado y con cooldown para fallos; dar al scheduler contexto/timeout por fuente y cancelación global; detener janitor y workers con el apagado; retirar el endpoint de ejemplo Ace Stream.
- **Contrato de API:** mensajes de error en español con códigos estables y sin filtrar detalles internos; comprobar la existencia de la cuenta antes de bcrypt en restablecimiento administrativo; resolver preferencias de cuenta en una consulta y con validación booleana explícita.
- **Biblioteca y progreso:** resolver favoritos y destinos de progreso en lote, sin N+1 ni escaneos completos de episodios cacheados, conservando el contrato de origen local/Trakt y los estados degradados.
- **Web:** dividir Library y Player en componentes/servicios independientes por dominio, unificar la resolución de ruta de contenido para que no se ejecute dos veces por navegación, encapsular `localStorage` en un servicio tolerante a fallos, usar un diálogo accesible en lugar de `window.confirm`, reducir estilos duplicados/`!important` y sacar los estilos inline a archivos que respeten el budget de componente sin relajarlo.

## Capabilities

### New Capabilities

- `catalog-query-performance`: consulta unificada de una sola evaluación, inserción por lotes, publicación atómica y limpieza diferida de generaciones del catálogo.
- `background-job-reliability`: lectura de metadata sin espera de verificación externa bloqueante, scheduler aislado por fuente y cierre ordenado de workers/janitor.
- `api-contract-hygiene`: errores de API en español con códigos estables, ausencia de contenido de ejemplo fabricado y operaciones de cuenta/administración acotadas.
- `web-modularity-performance`: resolución única de rutas de contenido, persistencia local encapsulada, separación de componentes y estilos dentro de presupuestos de build.

### Modified Capabilities

- `private-session-library`: intentos de login por cliente confiable y usuario normalizado, validación de sesión con coste acotado y favoritos resueltos en lote.
- `local-web-runtime`: CSP/cabeceras adicionales y separación del proxy para API JSON y medios.
- `personal-viewing-library`: consulta de progreso con coste acotado y sin escaneos JSONB completos.
- `whole-web-visual-polish`: diálogos accesibles, estados anunciados y legibilidad en el reproductor.

## Impact

Afecta al API Go (`api`, `sources`, `source_store`, `library`, `library_progress`, `metadata`, `automatic_scheduler`, `discovery_catalog`, `unified_catalog`, `catalog_search`, `admin_users`, `account_language`), a la configuración de `docker/nginx.conf` y Compose, al frontend Angular (`library.component.ts`, `player.component.ts`, `styles.css` y nuevos componentes/servicios), a presupuestos de `angular.json` y a documentación (`docs/api-contract.md`, `docs/catalog-contract.md`, `docs/deployment.md`, `docs/local-verification.md`). No se prevé migración de esquema; si la medición justifica índices o una tabla normalizada de destinos de episodios, se añadirá una migración aditiva `019` compatible con la imagen anterior y se documentará su rollback, sin aplicarla a PostgreSQL de producción. No incluye push, despliegue ni llamadas a proveedores/productos reales. El entorno actual carece de Go, Node/npm, Docker y CLI de OpenSpec; las comprobaciones de compilación, tests, validación OpenSpec y Nginx deberán ejecutarse cuando esas herramientas estén disponibles y registrarse como bloqueadas si no lo están.
