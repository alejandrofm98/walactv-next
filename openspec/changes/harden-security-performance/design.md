# Design

## Context

La auditoría estática de diciembre de 2026 revisó API Go, Angular standalone, Nginx, Compose, migraciones y documentación operativa. Los cambios previos sin commitear se conservan; este cambio no rehace capacidades de otros cambios activos (`add-cinemeta-iptv-discovery`, `automatic-provider-mapping`, `unify-vod-catalog`, `fix-web-audit-reliability`, `account-language-home`, etc.), sino que corrige hallazgos concretos sobre la implementación presente.

Puntos observados que guían el diseño:

- `apps/api/internal/api/login_rate_limit.go:38-87` usa solo `HMAC(username)`; `api.go:387-433` lee y actualiza sesión en cada petición; `source_store.go:86-106` repite la consulta de sesión.
- `docker/nginx.conf:2-6,70-84` limita login solo por IP y aplica `proxy_buffering off` a todo `/api/` con timeouts de 60 s; solo envía tres cabeceras de seguridad y no CSP.
- `apps/api/internal/api/unified_catalog.go:87-150` ejecuta dos veces el mismo CTE (`count` y página) y normaliza columnas con funciones SQL; `discovery_catalog.go:355-555` inserta fila a fila y borra la generación anterior dentro de la transacción de publicación.
- `apps/api/internal/api/metadata.go:443-452,501-548` llama sincrónicamente a TMDB para IDs externos y no aplica cooldown tras fallo; `automatic_scheduler.go:72-126` comparte un `queryCtx` de 10 s para hasta 100 fuentes; `sources.go:1464-1483` nunca detiene su ticker; `sources.go:640-642` devuelve un canal de ejemplo.
- `library.go:15-50,52-87` resuelve favoritos con N+1; `library_progress.go:42-120` hace tres consultas y un lateral JSONB sobre episodios cacheados.
- `library.component.ts:1077-1078` se suscribe a `paramMap` y `queryParamMap` invocando `handleContentRoute`; sus estilos inline miden ~47,8 KB frente al budget `anyComponentStyle` de 23/24 KB; `player.component.ts:1731,1752` usa `window.confirm`; `styles.css` tiene 823 líneas y 449 usos de `!important`.
- `compose.yml:41-42` fija `PRIVATE_STATE_STORE: memory` y `API_REPLICAS:-1`; `docs/deployment.md` ya advierte de la réplica única y de verificaciones/de migraciones pendientes en producción.

## Goals / Non-Goals

**Goals:** reducir el riesgo de bloqueo de cuentas y de abuso, bajar el coste por petición y las transacciones largas, sacar trabajo remoto del camino de lectura, retirar contenido de ejemplo, hacer el API coherente en español y dividir/medir el frontend para que el build de producción respete presupuestos y los controles sean accesibles. Mantener todos los contratos funcionales existentes: sesiones, filtros, agrupación por IMDb, versión seleccionada, progreso local/Trakt, reproducción y foco/retorno.

**Non-Goals:** rediseñar la interfaz o la marca, añadir funcionalidades de catálogo/reproducción, cambiar proveedores externos, migrar datos legacy, escalar a varias réplicas, añadir dependencias pesadas, modificar PostgreSQL de producción, hacer push o desplegar en Dokploy. No se reformatean archivos completos ni se descartan cambios previos de otros agentes.

## Decisions

### 1. Login: presupuesto por cliente confiable y usuario normalizado

La especificación `private-session-library` ya exige límite por cliente y nombre de usuario normalizado; la implementación actual lo separa en dos límites incompletos. Se corrige en el API:

- Extraer el cliente de la conexión (`RemoteAddr`) y usar `X-Real-IP` únicamente cuando el peer sea un proxy confiable (loopback o red privada del Compose, con allowlist explícita si se configura). Nginx sobrescribe `X-Real-IP` con `$remote_addr`; no se confía en `X-Forwarded-For` aportado por el cliente para ampliar el presupuesto.
- Clave del limitador: `HMAC(secreto, usuario_normalizado + "\x00" + cliente_confiable)`. Se mantiene el conteo previo a la comprobación de contraseña para evitar carreras concurrentes, el límite de 5 intentos/10 minutos por par y la respuesta 429 con `Retry-After`.
- Un login correcto limpia solo el presupuesto de ese par. Los intentos fallidos desde otro cliente no consumen el presupuesto de la persona titular en su propio cliente. Se conserva el límite aproximado de Nginx por IP en `POST /api/v1/auth/login` como capa adicional frente a fuerza bruta masiva.
- Se añaden pruebas con reloj controlable: mismo usuario desde dos IP, cabecera `X-Forwarded-For` falsificada, peticiones concurrentes en el borde del límite, recuperación tras la ventana y limpieza tras éxito.

### 2. Sesión, fuentes y favoritos con coste acotado

- `auth` mantiene una lectura SQL por petición que valida token, usuario y expiraciones; la renovación deslizante se ejecuta solo cuando la ventana inactiva está próxima a vencer (por ejemplo, cuando `idle_expires_at <= now() + interval '25 minutes'`) y no en cada petición. Se conservan inactividad de 30 minutos y absoluto de 12 horas.
- La sesión validada se adjunta al contexto de la petición. `checkSourceSession` deja de repetir el `SELECT` de sesión y comprueba la generación en memoria ya existente; logout y restablecimiento administrativo siguen incrementando la generación y borrando la sesión en la misma operación, por lo que la revocación es inmediata en la única réplica soportada. La restricción de una réplica y estado en memoria se documenta en `docs/deployment.md`; si en el futuro se usan varias réplicas habrá que revisar esta decisión.
- Favoritos: una consulta inicial de favoritos y una o dos consultas en lote para resolver destinos de episodios/películas/series; el número de consultas deja de depender del número de favoritos. Se conserva el orden de creación, los campos actuales, favoritos no resolubles sin destino y el error diferenciado de lista vacía. La resolución compartida se reutiliza para progreso.
- Progreso: se reduce el coste del lateral JSONB de episodios cargando solo las series/cachés relevantes o manteniendo un índice de destinos en memoria con TTL acotado; se mide el plan actual antes de decidir. Si con colecciones representativas el escaneo JSONB sigue siendo dominante, se valorará una migración aditiva `019` con una tabla/índice de destinos de episodios; nunca se modifica producción. Se conservan las tres semánticas actuales (estado local, fallback Trakt etiquetado y deduplicación por identidad exacta).

### 3. Cabeceras, CSP y proxy diferenciado

- Añadir `Content-Security-Policy`, `Permissions-Policy` y `Strict-Transport-Security` (cuando la entrega sea HTTPS) manteniendo `X-Content-Type-Options`, `Referrer-Policy` y `X-Frame-Options` en todas las ubicaciones, incluidas las que definen `Cache-Control`, SPA y errores. En Nginx hay que repetir las cabeceras en cada `location` que use `add_header` o usar un include copiado por el Dockerfile web; se comprobará la herencia real con `curl`.
- La CSP se define tras inventariar orígenes reales de la build: scripts propios sin `unsafe-eval`; estilos propios (con la mínima excepción necesaria si Angular inyecta estilos runtime, preferiblemente hashes/nonces o `style-src 'self'` y hojas extraídas); imágenes/medios propios y `blob:`/`data:` solo donde haga falta para reproducción; `connect-src 'self'`; `worker-src 'self' blob:` si HLS lo requiere. Se prueba contra la build de producción y se documentan las excepciones.
- Nginx separa `/api/v1/media/` (sin buffering, request buffering off, timeouts de streaming) de `/api/` JSON (buffering activado, timeout de lectura holgado por encima del máximo de contexto de petición del API —actualmente 30 s— y coherente con las rutas de metadata/catálogo). Los errores del proxy (429/413/502) siguen siendo JSON saneado con `Retry-After` cuando aplica.
- Se documenta que `PRIVATE_STATE_STORE=memory` y `API_REPLICAS=1` son una restricción operativa de esta entrega; escalar réplicas requerirá otro cambio.

### 4. Catálogo: una evaluación, lotes y limpieza fuera de la transacción

- `queryUnifiedCatalog` materializará el conjunto `grouped` una sola vez (CTE `MATERIALIZED` o equivalente) y obtendrá total y página en una única consulta, usando `LEFT JOIN` o window function para devolver total incluso si la página está fuera de rango. Se conservan filtros de categoría/idioma/género/búsqueda, agrupación por IMDb verificado, orden y paginación.
- Se eliminan las envolturas SQL redundantes sobre `e.title_search` y `c.title_search`, que ya están normalizadas por `normalizeCatalogSearch` en Go. Las expresiones sobre `m.payload->>'title'`/`originalTitle` se mantienen solo si el plan medido las hace aceptables; si son el cuello de botella se evaluará un índice de expresión/columna generada o búsqueda en cache, con migración aditiva `019` solo tras medición.
- La sincronización de catálogo inserta categorías por lote y entradas con `CopyFrom` o `INSERT` multi-fila deduplicado, en lotes de tamaño acotado y transacciones cortas. La publicación actualiza generación activa, schedule y cola de identidad en una transacción corta; la generación activa anterior permanece visible hasta el commit y se elimina **después** del commit mediante una limpieza reintentable por lotes. El janitor/worker de limpieza borra únicamente generaciones menores que la activa, nunca la activa ni una generación de sincronización en curso, y reintenta si queda trabajo. Un fallo de sincronización no cambia la generación activa.
- No se añade migración por defecto. Si las mediciones con catálogo local representativo justifican índices/expresiones o una tabla normalizada de episodios, se prepara una migración aditiva `019` compatible con la imagen anterior y se documenta; no se aplica a producción.

### 5. Metadata, scheduler y apagado

- Las lecturas `GET` de metadata no esperan la verificación de IDs externos (`saveExternalIdentity`). La verificación se encola en un trabajo en proceso acotado, deduplicado por identidad/huella con singleflight y limitado por `acquireTMDBRequest`; tras un fallo se registra un cooldown en memoria (por ejemplo, 10 minutos) para que GETs inmediatos no repitan la llamada externa. Como la réplica única es la restricción actual, un reinicio puede reintentar como máximo una vez en la primera lectura; la resolución canónica bajo demanda existente mantiene sus límites. Se preservan la comprobación de propietario, generación, huella y actualización de `tmdb_item_resolutions` solo si el item sigue vigente.
- El scheduler automático sustituye el `queryCtx` único por contextos con timeout por operación/fuente, respetando el contexto padre de apagado. Un fallo o lentitud de una fuente no agota el presupuesto de las demás; el callback de finalización conserva su contexto separado y acotado para registrar el resultado de la fuente correcta.
- El janitor y todos los workers reciben el contexto de apagado; los tickers se detienen y `Shutdown` espera de forma acotada. Se pueden añadir tareas de limpieza de generaciones antiguas al janitor sin bloquear peticiones.

### 6. Contrato de API y operaciones

- Se sustituyen los mensajes ingleses de `writeError` por mensajes en español orientados al usuario, manteniendo códigos estables y sin incluir SQL, URLs privadas, tokens ni mensajes remotos. La UI conserva su mapa de códigos y añade fallback español para códigos desconocidos.
- Se retira la ruta `GET /api/v1/acestream/channels` y su handler de canal de ejemplo (el frontend ya no la usa). Si se necesita una integración Ace Stream real será un cambio aparte. Se actualiza la documentación del contrato.
- Restablecimiento de contraseña administrativo: comprobar que la cuenta objetivo existe antes de calcular bcrypt (se puede mantener el orden de comprobar rol/CSRF y luego existencia), evitar trabajo costoso para IDs inexistentes y conservar la revocación de sesiones y estado runtime.
- Preferencias de cuenta: leer `preferred_language` y `progress_source` en una sola consulta; simplificar la validación booleana del PUT con variables explícitas sin cambiar las reglas.

### 7. Frontend modular, accesible y medible

- **Library:** extraer un servicio de estado/carga de catálogo y componentes independientes por dominio (Inicio, catálogo/búsqueda/filtros, ficha/temporadas, directo/guía, biblioteca/favoritos, fuentes/ajustes/admin/Trakt). Unificar las suscripciones de ruta en un único flujo que combine parámetros y query y resuelva `handleContentRoute` una vez por navegación; conservar foco, filtros, historial y URLs. La extracción es incremental y mantiene el comportamiento visible de cada pantalla.
- **Player:** extraer subcomponentes/servicios para controles, pistas/subtítulos, conversión y siguiente episodio; centralizar timers (heartbeat 5 s, progreso 15 s, watchdog 2 s, polling de subtítulos) con limpieza al destruir/cambiar playback. Sustituir `window.confirm` por un diálogo accesible reutilizable (`role="alertdialog"`, foco atrapado, Escape, retorno de foco, operable con teclado) y usar `aria-live`/`role="status"`/`role="alert"`/`aria-busy` en estados asíncronos. Revisar tamaños de fuente mínimos del reproductor.
- **Persistencia local:** `LocalStorageService` con claves namespaced por usuario/fuente, `try/catch` para modo privado/cuota, validación de JSON y forma, y limpieza de datos antiguos/corruptos; nunca guarda secretos ni URLs. Sustituye usos directos en Library (recientes y preferencia de versión) y cualquier otro componente afectado.
- **Estilos y presupuestos:** mover los estilos inline de Library y Player a `styleUrl`/archivos por componente o subcomponente; si un componente sigue superando `anyComponentStyle` (23 kB aviso / 24 kB error en `angular.json`), dividirlo más en lugar de relajar el budget. Limpiar `styles.css`: eliminar selectores duplicados, reducir `!important` y reglas minificadas repetidas, agrupar con variables/capas y medir tamaño. Verificar que la build de producción pasa los budgets y que las rutas siguen siendo lazy.

### 8. Verificación y límites del entorno

- Pruebas deterministas con proveedores/TMDB/Trakt simulados y PostgreSQL local si está disponible; nunca credenciales o datos reales. Comprobaciones de compilación: `gofmt`, `go test ./...`, `go vet ./...`; `npm run build` de producción; `nginx -t` si existe Nginx; `openspec validate harden-security-performance --strict` cuando esté instalado el CLI; `git diff --check`.
- El entorno actual no tiene Go, Node/npm, Docker ni CLI de OpenSpec. Las tareas de verificación no se marcarán como exitosas sin evidencia; se registrarán como bloqueadas hasta disponer de las herramientas. No se consulta PostgreSQL de producción ni se publica nada.

## Risks / Trade-offs

- [Bloqueo por NAT compartido o proxies complejos] → clave por IP+usuario, límite de Nginx separado y documentación de proxies confiables; pruebas con cabeceras falsificadas.
- [Optimizar sesión elimina una comprobación que otra ruta esperaba] → mantener generación y revocación inmediata, pruebas de logout/reset/fuente y nota de réplica única.
- [La consulta unificada en una sola pasada cambia el orden o el total] → pruebas de filtros, remakes, no identificados, página fuera de rango, acentos y comparación de resultados con la implementación actual; medir EXPLAIN/latencia antes y después.
- [Limpieza diferida deja generaciones huérfanas] → barrido reintentable en janitor/worker que solo borra generaciones anteriores a la activa y registra el trabajo pendiente.
- [La verificación externa en segundo plano puede no completarse antes de salir] → dedupe/cooldown y reintento en siguiente lectura; no bloquear la respuesta; conservar guardas de propiedad/generación.
- [CSP rompe estilos o reproducción] → inventariar orígenes reales, probar build y reproductor, permitir solo excepciones mínimas justificadas y añadir reporte/verificación local.
- [La división de componentes introduce regresiones visuales/route] → extracción incremental con pruebas de rutas/foco/filtros y comparación de presupuestos; no reformatear ni borrar cambios previos.
- [El entorno sin toolchains impide verificar] → no afirmar éxito; dejar tareas bloqueadas con comandos exactos para ejecutar cuando estén disponibles.

## Migration Plan

No se añade migración obligatoria. Si la medición de la consulta de catálogo o del progreso de episodios justifica una migración, será una `019` aditiva con índices/estructura compatible con la imagen anterior; se documentará su rollback (imagen anterior ignora el esquema) y se aplicará solo en local cuando se autorice, nunca en producción. El despliegue de esta entrega no se ejecuta: solo se implementa y valida localmente; publicar o tocar Dokploy requiere autorización aparte y verificación del destino real. Se conservan los cambios sin commitear y el estado de migraciones 005–018 del checkout.

## Open Questions

Ninguna bloqueante para implementar. La decisión sobre migración `019` queda condicionada a la medición local de planes y latencias; si se activa, se documenta antes de escribir el SQL.
