# Contrato API local v1

Contrato de implementación del 2026-10-28. Base `/api/v1`, JSON UTF-8 sin envelope de éxito. Errores sanitizados: `{ "error": { "code": "CODIGO", "message": "Mensaje seguro" } }`; nunca URL privada, credenciales ni error bruto proveedor. IDs strings opacos; fechas ISO 8601 UTC. Cookies del mismo origen; ninguna respuesta entrega secretos del proveedor.

## Sesión y protección

Cookie `walactv_session`, HttpOnly, SameSite=Strict, Path=/; Secure en HTTPS/producción, HTTP solo local. Login público por POST; no registro público. Todas las mutaciones autenticadas exigen `X-CSRF-Token` y validación de `Origin` exacto con `APP_ORIGIN`; login también valida origen. Las lecturas/media autorizan cookie y pertenencia. La UI usa credenciales same-origin. TTL app: 30 min inactivo, 12 h absoluto; heartbeat válido renueva inactividad, no el absoluto. La sesión validada se adjunta al contexto de la petición y la renovación de inactividad solo escribe cuando el margen restante baja del umbral, evitando un `UPDATE` por petición. La copia RAM de fuente tiene TTL inactivo 30 min; se renueva mediante actividad/heartbeat sin superar autenticación padre y puede hidratarse desde PostgreSQL cifrado tras expirar. Cerrar sesión revoca cookies, streams y trabajo efímero, pero conserva las decisiones personales de biblioteca y las series seguidas; borrar una fuente elimina sus seguimientos, no las decisiones personales ni el progreso guardado del usuario.

Nginx limita el login por la IP del peer TCP; el API aplica un presupuesto adicional por nombre normalizado con ventana de 10 minutos, almacena solo HMACs acotados en memoria y responde 429 con `Retry-After`. Las cuentas inexistentes hacen la misma comparación bcrypt dummy para reducir filtración temporal. El API no confía en `X-Forwarded-For` para ese límite; la limitación en memoria requiere `API_REPLICAS=1`.

La administración de cuentas no tiene registro, autorecuperación ni envío de correo. El administrador elige una cuenta existente desde Cuenta y asigna una contraseña nueva; la API valida la confirmación, guarda solo bcrypt y revoca las sesiones en la misma transacción. Después invalida streams y trabajo efímero autorizado por esas sesiones, pero conserva la fuente IPTV cifrada y su catálogo. Si el administrador cambia su propia contraseña, también se revoca su sesión actual y debe volver a iniciar sesión.

| Método y ruta | Entrada | Éxito |
|---|---|---|
| POST `/auth/login` | `{username,password}` | 200 `{user:{id,username,role},csrfToken}` + cookie; tras intentos repetidos 429 con `Retry-After` |
| GET `/auth/me` | Cookie | 200 mismo objeto de sesión |
| POST `/auth/logout` | Cookie+CSRF | 204, revoca medios y copia RAM; conserva fuente guardada y elimina cookie |
| GET `/account/preferences` | Cookie | 200 `{language,languages:[{code,name,catalogLanguage}]}` |
| PUT `/account/preferences` | `{language}` + Cookie+CSRF | 200 `{language}`; acepta solo locales admitidos |
| GET `/admin/users` | Cookie, solo `role=admin` | 200 `{users:[{id,username,createdAt}]}`; sin hashes ni datos de contraseña |
| PUT `/admin/users/{userId}/password` | `{password,passwordConfirm}` + Cookie+CSRF, solo `role=admin` | 204; contraseña de 12–72 bytes, BCrypt y revocación transaccional de todas las sesiones |
| GET `/sources` | Cookie | 200 `{sources:[Source]}` |
| POST `/sources` | `{username,password}` con `IPTV_PROVIDER_URL` configurada, o `{playlistUrl}` para clientes existentes | 201 `Source` |
| PUT `/sources/{id}/credentials` | `{username,password}` con `IPTV_PROVIDER_URL` configurada, o `{playlistUrl}` del mismo proveedor/cuenta + Cookie+CSRF | 200 `Source`; valida antes de cambiar el secreto, conserva ID/catálogo y programa sincronización; otra cuenta responde 409 `SOURCE_ACCOUNT_CHANGED` |
| DELETE `/sources/{id}` | Cookie+CSRF | 204, libera reproducción propia y borra fuente/catálogo persistentes |
| GET `/sources/{id}/catalog` | Cookie | 200 `{status,updatedAt,lastSucceededAt?,nextSyncAt?,errorCode?,counts}`; `lastSucceededAt` solo cambia tras publicar una generación completa; fechas pueden ser desconocidas |
| POST `/sources/{id}/catalog/refresh` | Cookie+CSRF | 202 estado `syncing`; conserva la última generación publicada hasta que la siguiente se complete |
| GET `/sources/{id}/categories?type=live\|movie\|series` | Cookie | 200 `{categories:[{id,name}]}` |
| GET `/sources/{id}/items?type=...&categoryId=...&year=...&page=1&pageSize=40&search=...` | Cookie; `year` opcional 1888–2200 | 200 `{items:[Item],total,page,pageSize}` |
| GET `/sources/{id}/live/{itemId}/guide` | Cookie; canal `live` de la generación activa | 200 `{status:"ready|empty|unsupported|unavailable",current?,next?}`; 429 con `Retry-After` si supera el límite o ya hay una consulta para esa cuenta; `private,no-store` |
| GET `/sources/{id}/live/{itemId}/neighbors` | Cookie; canal `live` de la generación activa | 200 `{current:Item,previous?:Item,next?:Item,number,total}`; orden estable del catálogo (`title_search,id`), numeración 1..total y salto circular en extremos; `private,no-store` |
| GET `/sources/{id}/series/{seriesId}/episodes` | Cookie | 200 `{episodes:[Episode]}` |
| GET `/sources/{id}/items/{kind}/{itemId}/metadata` | Cookie, kind `movie\|series` | 200 `MetadataResponse`; ficha general bajo demanda, en `es-ES` |
| GET `/sources/{id}/items/{kind}/{itemId}/metadata/recommendation` | Cookie, kind `movie\|series` | 200 `MetadataResponse`; usa el locale de la cuenta para el título destacado de Inicio |
| GET `/sources/{id}/items/series/{itemId}/seasons/{season}/metadata` | Cookie; temporada 0..99 presente en IPTV | 200 `MetadataResponse` con la temporada consultada |
| GET `/sources/{id}/items/{kind}/{itemId}/versions?categoryId=...&language=...&cursor=...` | Cookie, kind `movie\|series` | 200 `{items:[Item],nextCursor?,hasMore,partial,status}`; versiones locales con la misma identidad IMDb verificada, hasta 40 por página |
| POST `/playbacks` | `{sourceId,kind,itemId,seriesId?}` | 201 `Playback` |
| POST `/playbacks/{id}/heartbeat` | Cookie+CSRF | 204 |
| POST `/playbacks/{id}/scrobble` | `{event,positionSeconds,durationSeconds,sequence?}` | 202 `{syncStatus:"pending"}` si queda en outbox durable; 200 `skipped|stale|failed` según resultado |
| DELETE `/playbacks/{id}` | Cookie+CSRF | 204, cierre upstream confirmado |
| POST `/playbacks/{id}/tracks` | Cookie+CSRF, `{}` | 200 inventario efímero saneado; solo archivo propio con conversión habilitada |
| POST `/playbacks/{id}/transcode` | Cookie+CSRF, `{offsetSeconds,trackRevision?,audioTrackId?,subtitleTrackId?}` | 200 vista de conversión; campos de pista opcionales y validados contra el inventario vigente |
| GET `/playbacks/{id}/transcode/{generation}/subtitles.vtt?at=...` | Cookie | Ventana WebVTT temporal y saneada de la generación propia; `no-store` |
| GET/HEAD `/media/{playback}/{asset}` | Cookie | HLS/archivo autorizado, HEAD/Range/206/416 |
| GET `/favorites` | Cookie | 200 `{favorites:[Favorite]}` |
| POST `/favorites` | `{contentKey,title,kind}` | 201 `Favorite`, idempotente por usuario/contentKey |
| DELETE `/favorites/{id}` | Cookie+CSRF | 204 |
| GET `/progress` | Cookie | 200 `{progress:[Progress],source:"trakt"|"local",unmatchedCount,integrationStatus?,integrationErrorCode?}`; Trakt tiene precedencia cuando responde; si está conectado pero no disponible, entrega progreso local con `source:"local"`, `integrationStatus:"degraded"` y código saneado |
| PUT `/progress` | `{contentKey,title,kind,positionSeconds,durationSeconds,playbackId?,sequence?}` | 200 `Progress` con `syncStatus`; guarda local antes de encolar y rechaza secuencias viejas del mismo playback |
| GET `/library/items/{contentKey}/state` | Cookie; clave propia de 64 hex | 200 `{contentKey,kind,action,watched,hidden,sequence,updatedAt,syncStatus,syncErrorCode}`; si todavía no hay decisión devuelve `action:null`, `sequence:0` y estado `not_applicable` |
| PUT `/library/items/{contentKey}/state` | `{action:"watched"|"unwatched"|"hidden"|"restart",confirmHistoryRemoval?}` | 200 estado local y `syncStatus`; `unwatched` requiere confirmación explícita; cookie+CSRF |
| GET `/series-follows` | Cookie | 200 `{follows:[SeriesFollow]}` con disponibilidad actual, sin descargar episodios de todas las series |
| POST `/series-follows` | `{sourceId,seriesId}` + Cookie+CSRF | 200 `SeriesFollow`; serie de la generación activa, idempotente por usuario/fuente/serie |
| DELETE `/series-follows/{id}` | Cookie+CSRF | 204; elimina solo el seguimiento propio |
| GET `/sources/{id}/series/{seriesId}/continuation?afterEpisodeId=...` | Cookie; episodio posterior opcional | 200 `{status:"ready",episode:Episode}` o `finished|ambiguous|unavailable`; solo episodios de la serie/fuente/generación propia |
| GET `/health` | Pública | 200 `{status:"ok"}` o 503 si no saludable |
| GET `/version` | Pública | 200 `{contractVersion,capabilities}`; capacidades estables, sin datos de build ni secretos |

La antigua ruta pública `GET /api/v1/acestream/channels` (catálogo de ejemplo) se retiró; no tiene consumidores en la web ni en la API y ahora responde 404. Además `/healthz` público puede ser alias operativo para Compose. Métodos desconocidos 405, auth ausente/expirada 401, CSRF/origen 403, recurso ajeno 404, entrada inválida 400, lease ocupado 409, catálogo excesivo 413, upstream 502/timeout 504. Los mensajes visibles al usuario se redactan en español; el `code` estable es el que la UI usa para decidir su mensaje y conserva un fallback en español.

## Modelos

- `Source = {id,label,accountKey,expiresAt,saved:true}`. `accountKey` es identidad HMAC estable sobre origen+cuenta canónica sin contraseña, con `PROVIDER_IDENTITY_KEY` persistente. ID fuente es persistente y propio del usuario; expiresAt describe solo la caché RAM, no caducidad de la fuente guardada; UI nunca necesita datos privados proveedor.
- `CatalogStatus = {status,updatedAt?,lastSucceededAt?,nextSyncAt?,errorCode?,counts}`. `lastSucceededAt` refleja la última generación completa y permanece intacto ante un fallo; `nextSyncAt` viene del planificador existente y se omite si todavía no hay una fecha. Los errores son códigos saneados, nunca respuestas o credenciales del proveedor.
- `Item = {id,title,kind,containerExtension?,categoryId,categoryName?,language,imageUrl?,fallbackImageUrl?,rating?,genres?,contentKey?,variantCount?}`. `kind` catálogo: `live|movie|series`; IDs únicamente del catálogo servidor. `categoryName` procede de la categoría vigente del catálogo; `rating` (0–10) y `genres` (máximo tres nombres) solo se añaden desde la caché pública `es-ES` de TMDB cuando existe una resolución privada vigente cuya huella y año/IMDb coinciden con la entrada, sin iniciar consultas TMDB adicionales al pintar tarjetas; si hay póster TMDB se usa como `imageUrl` y la imagen IPTV queda en `fallbackImageUrl`. `Episode = {id,title,season,episode,containerExtension,contentKey?}` con números season/episode.
- `Playback = {id,url,format,title,contentKey,identityKeys?,expiresAt}`. `url` relativa opaca bajo `/api/v1/media/`; `format=hls|file`. Entrada kind playback: `live|movie|episode`; para episodio se aporta seriesId. `identityKeys` contiene aliases IMDb/TMDB verificados para asociar progreso entre versiones. Extensión/URL proveedor proceden de catálogo validado/cacheado en servidor, no del cliente. Los diagnósticos privados de reproducción conservan sus campos y pueden añadir `lastFailure={cause,upstreamStatus?,resourceType?,occurredAt,failureCount}`; causa y tipo de recurso son códigos permitidos, la fecha es UTC y el contador se limita. El fallo más reciente permanece aunque una petición posterior del manifiesto raíz tenga éxito; el diagnóstico actual puede volver a `none`.
- El inventario de pistas de archivo es efímero y explícito: devuelve IDs opacos, tipo y etiquetas saneadas, nunca URL, ruta ni tags arbitrarios. La revisión e IDs solo valen para ese playback. La inspección se desactiva junto con `VOD_TRANSCODING_ENABLED`; HLS y formatos nativos exponen las capacidades propias del motor.
- `POST /playbacks/{id}/transcode` mantiene `{offsetSeconds}` para clientes anteriores. Los IDs opcionales de pista se resuelven en servidor contra la revisión vigente; el cliente no puede enviar mapas ni índices FFmpeg. Solo audio y subtítulos textuales reconocidos son seleccionables.
- `Favorite = {id,contentKey,title,kind,sourceId?,itemId?,seriesId?,season?,episode?}`. Los campos de destino solo aparecen al resolver una coincidencia exacta del propietario contra el catálogo activo y la caché vigente de episodios. `Progress = {progressId?,contentKey,title,catalogTitle?,kind,positionSeconds,durationSeconds,progressPercent?,identityKeys?,updatedAt,syncStatus?,source?,resolutionStatus?,destination?,watched?,hidden?,librarySyncStatus?,librarySyncErrorCode?,libraryActionSequence?,libraryUpdatedAt?}`. kind biblioteca: `live|movie|episode`. `progressId` identifica la fila visual, incluso cuando Trakt no tiene una clave del catálogo IPTV. `syncStatus` describe el outbox de progreso (`local|pending|sent|failed|skipped|stale`); `librarySyncStatus` describe la última acción explícita (`not_applicable|pending|synced|failed`). No se promete entrega exactamente una vez. Posición/duración son segundos finitos no negativos; `progressPercent` es el porcentaje remoto de Trakt cuando está disponible. `identityKeys` son aliases externos y `catalogTitle` permite abrir la búsqueda IPTV aunque el nombre de Trakt difiera. `resolutionStatus` separa `exact|ambiguous|unavailable`; `destination` solo aparece cuando source/item y, en episodios, serie/coordenadas, corresponden a una referencia exacta autorizada y vigente. Las entradas ocultas o vistas no aparecen como continuar hasta que exista progreso posterior a esa acción. `contentKey` estable namespaced por cuenta+tipo+ID y usuario en almacenamiento; backend valida que pertenece al catálogo accesible. No usar ID fuente temporal como identidad persistente.

## Reproducción

Una fuente activa por usuario. Fuentes cifradas y catálogo saneado se guardan en PostgreSQL; estado descifrado activo y leases RAM: un proceso/réplica API, mutex seguro, sin restricción GOMAXPROCS. Lease por cuenta global entre usuarios/pestañas; límite proveedor observado uno. La UI espera DELETE antes de POST nuevo. Heartbeat 10 s, inactividad playback 30 s; finalizar/revocar/logout cancela upstream. Un fragmento abortado por seek/ABR cierra solo esa request, no el lease. Sesión/cuenta no válida impide medios aunque quede cookie.

HLS reescribe variantes, claves, mapas y segmentos a assets opacos; archivos conservan Range/HEAD. No se exige FFmpeg en este núcleo; formatos incompatibles dan error honesto. Sin timeout total corto para vídeos; control catálogo 15 s/5 MB. Allowlist y DNS/IP/redirect validados en Go, sin proxy URL libre ni forward de cookie al proveedor. Fixtures locales requieren configuración de prueba explícita que jamás se activa en producción.

Al finalizar un episodio, el cliente persiste el avance final y la decisión local de visto antes de consultar `GET /sources/{id}/series/{seriesId}/continuation?afterEpisodeId={episodeId}`. La interfaz mantiene el vídeo terminado en pausa y ofrece explícitamente ver el episodio exacto, volver a la serie o cancelar la sugerencia; no hay cuenta atrás ni autoplay. Antes de aceptar, vuelve a validar fuente, serie, ID/coordenadas/contenido del episodio contra el catálogo vigente. El cambio de ruta ejecuta el guard que espera `DELETE /playbacks/{id}`; si la API no confirma el cierre, la navegación se cancela y no se abre otro medio. El resolver no cambia de fuente, idioma o versión y no salta ambigüedades, especiales ni fin de serie; esos casos requieren selección manual desde la ficha. La respuesta tardía queda ligada al playback y URL que la originaron y se descarta tras navegar.

## Operación local

CLI Go propuesta `walactv migrate` y `walactv bootstrap-admin`. Migraciones SQL versionadas con bloqueo único antes de `walactv serve`; no desde cada réplica. Bootstrap consume `BOOTSTRAP_ADMIN_USERNAME`/`BOOTSTRAP_ADMIN_PASSWORD` del entorno local ignorado y no los imprime. PostgreSQL local nuevo en override, nunca base anterior. Puertos: web `127.0.0.1:8081`, API solo red interna por Nginx. Producción necesitará PostgreSQL externo y destino Dokploy todavía no definido.

## Biblioteca y reproducción desde el catálogo

`contentKey` opcional en Item/Episode permite comparar favoritos exactamente sin deducir IDs de su HMAC ni abrir un playback solo para guardar un favorito. La biblioteca lista favoritos/progreso persistentes; volver a seleccionar el mismo contenido del catálogo recupera el progreso por `Playback.contentKey`. La reproducción directa desde una referencia opaca de biblioteca requerirá una ampliación futura del contrato, no se presenta como acción disponible.

## Metadata localizada bajo demanda

Los endpoints de metadata son lecturas autenticadas. El servidor valida primero que la fuente pertenece a la sesión y que tipo/ID están en la generación activa; solo entonces consulta decisión privada o caché canónica. Un elemento ajeno o inexistente responde 404. `MetadataResponse={status:"ready|stale|unresolved|ambiguous|disabled|unavailable",language?:"es-ES|es-MX|en-US",source?:"TMDB",metadata?:Metadata,season?:Season}`. Las fichas generales y temporadas permanecen en `es-ES`; el endpoint de metadata para recomendaciones usa el locale guardado de la cuenta, nunca el parámetro del filtro IPTV. Los estados sin detalle no cambian el catálogo ni la reproducción. Las fichas frías esperan una consulta acotada del API; una ficha cacheada stale responde inmediatamente y refresca en segundo plano. La verificación de IDs externos también se programa como trabajo acotado y deduplicado: el GET no espera a TMDB, no repite la consulta dentro del cooldown y una verificación correcta actualiza la resolución para peticiones posteriores. Si falta una traducción, Inicio mantiene el título IPTV.

Las preferencias se guardan por usuario. Locales admitidos: `es-ES` (catálogo `es-es`), `es-MX` Español latino (catálogo `es-419`) y `en-US` (catálogo `en`). Un locale no admitido se rechaza con 400 y no reemplaza el valor guardado. Cambiarlo solo afecta Inicio/recomendaciones y no altera los filtros manuales de Películas o Series. La caché pública de fichas y temporadas admite esos tres locales desde la migración 019; las fichas generales usan `es-ES` y las recomendaciones el locale de la cuenta.

La navegación de canales en directo se calcula sobre la generación activa sin consultar al proveedor: `previous`/`next` son los canales adyacentes en el orden del catálogo y `number`/`total` permiten mostrar la posición; con un solo canal no se devuelven vecinos. El reproductor usa esta lectura para sus botones de canal anterior/siguiente y muestra los números también en la lista de canales.

`Metadata={id,kind,title?,originalTitle?,overview?,releaseDate?,year?,genres?,runtime?,rating?,ratingSource?,posterUrl?,backdropUrl?,credits?}`. Se omiten campos localizados vacíos; la sinopsis vacía no se rellena con inglés. Arte acepta solo rutas relativas normalizadas del host HTTPS de TMDB. `Season={number,name?,overview?,episodes:[{number,name?,overview?,stillUrl?,airDate?}]}`; la web lo solicita solo tras seleccionar una temporada existente de IPTV y solo muestra nombres para números de episodio que ya existen en IPTV. TMDB nunca crea disponibilidad ni recursos de reproducción.

El trabajo automático consulta TMDB en segundo plano tras sincronizar el catálogo y también puede reanudarse al iniciar la API. La búsqueda requiere título exacto normalizado y año coincidente cuando se conoce; sin año solo se acepta un ID externo estructurado o una búsqueda TMDB completa con un único candidato exacto y detalle verificado. ID IPTV no es ID TMDB. Variantes y cuentas que normalizan al mismo título/año pueden reutilizar una decisión verificada; cada entrada IPTV conserva su disponibilidad, ID, calidad, idioma y playback. Las claves de búsqueda son versionadas y hasheadas; coincidencias ambiguas/no resueltas duran 24 horas. No se fusionan títulos alternativos por similitud aproximada. La caché pública de fichas dura 7 días y puede mostrarse stale hasta 30 días. Fallos externos no sustituyen datos previos. Las respuestas de metadata no llevan cache público.

## Persistencia privada de fuentes

POST /sources acepta usuario y contraseña y construye la URL en el servidor usando `IPTV_PROVIDER_URL`, sin exponer el origen al navegador. La configuración debe ser un origen HTTP(S) sin ruta, parámetros ni credenciales; si falta, responde `PROVIDER_NOT_CONFIGURED`. El contrato anterior con `playlistUrl` sigue disponible. Se conservan la URL original/lista, usuario y contraseña **cifrados en Go** con AES-256-GCM, nonce aleatorio y AAD versión+userID+sourceID. `IPTV_ENCRYPTION_KEY` es base64 de 32 bytes, estable y externo a PostgreSQL/Git. Ningún endpoint devuelve datos descifrados. GET /sources recupera únicamente fuentes del propietario tras login/reinicio sin exigir proveedor accesible. Fallo de clave/ciphertext deniega el acceso sin borrar o sobrescribir datos.

Catálogo PostgreSQL JSONB solo contiene IDs, títulos, tipo, extensión, temporada/episodio y contentKey validados; excluye raw URLs, direct_source y secretos. Se guarda al consultar, nunca descarga masiva. TTL 60 s en RAM/PG: antes de vencer se reutiliza, después se consulta proveedor; **no hay fallback stale**. Proveedor caído devuelve 502/504 y no marca datos viejos como actuales. El contenido permanece almacenado hasta refrescar o eliminar la fuente.

La guía de Directo es opcional y se consulta solo al abrir «Ver programación» en un canal visible. Verifica el ID contra la generación activa y llama `get_short_epg` por el cliente de control del proveedor; nunca abre otra conexión de medios. El proveedor recibe el ID numérico y límite de 32 entradas. La llamada vence a los 5 s, la respuesta se limita a 512 KiB, se parsean como máximo 32 entradas y solo se devuelven el programa actual y el siguiente con título y tiempos válidos. Se aceptan epochs o RFC3339 con zona; las fechas locales ambiguas se omiten. Los títulos base64 se decodifican con límites y siempre se presentan como texto.

`status=unsupported` significa que falta la colección EPG; `empty`, que la colección está vacía o no contiene horarios vigentes/futuros; `unavailable`, que el proveedor falló o respondió datos malformados. El error de guía no afecta a playback. La respuesta es siempre `Cache-Control: private, no-store`; una caché RAM de hasta 60 s por sesión/fuente/canal reduce consultas, con errores retenidos 10 s, límite de 10 solicitudes por minuto por usuario y una consulta simultánea por cuenta. Se purga al cerrar sesión, eliminar/renovar la fuente o publicar otra generación. El cliente cancela y descarta respuestas al cambiar canal o sección.

Ejemplo ilustrativo (datos horarios inventados para documentar el formato; no representan la programación de ningún proveedor):

```json
{
  "status": "ready",
  "current": { "title": "Programa actual", "startsAt": "2026-11-03T19:00:00Z", "endsAt": "2026-11-03T20:00:00Z" },
  "next": { "title": "Programa siguiente", "startsAt": "2026-11-03T20:00:00Z", "endsAt": "2026-11-03T21:00:00Z" }
}
```

Antes de playback de fuente hidratada o con validación de cuenta anterior a 60 s se revalida estado/max_connections del proveedor. IDs/extensiones provienen del catálogo saneado, nunca URL cliente. Logout conserva registro/catálogo cifrado, pero revoca accesos activos; DELETE /sources elimina persistencia y cache para que no reaparezcan. Un reinicio no restaura streams ni cookies expiradas, solo permite recuperar la configuración propia.

Migración aditiva 002 mediante walactv migrate con locking y todas las versiones ordenadas. Recuperación exige backup PostgreSQL **y** la clave externa original; no se genera otra clave sobre una instalación existente ni se hace rekey silencioso.

La renovación desde Cuenta valida primero la nueva contraseña del mismo origen normalizado y usuario, y después reemplaza el ciphertext en una transacción manteniendo el ID de fuente y la generación publicada. Los fallos de validación o almacenamiento conservan el secreto previo. Al confirmar el commit se cancelan streams y trabajo proveedor con la clave anterior y se programa una sincronización; hasta publicar una generación nueva, el catálogo correcto anterior sigue disponible. Si cambia base o usuario, responde `SOURCE_ACCOUNT_CHANGED`: la persona debe elegir la sustitución explícita desde Cuenta, que elimina la fuente/catálogo anterior antes de conectar la otra cuenta.

## Enriquecimiento automático de identidades TMDB

El planificador revisa cada fuente guardada aproximadamente cada hora y publica únicamente generaciones completas. En la misma transacción actualiza una cola persistente para películas y series; entradas modificadas vuelven a pendiente y las que no cambian conservan su trabajo. Los procesos automáticos no requieren sesión web y usan bloqueos temporales recuperables, verificando propietario, fuente, entrada vigente y token antes de consultar o guardar. Al reiniciar se recuperan las tareas interrumpidas. Errores de proveedor y límites TMDB se reintentan con esperas; todas las llamadas TMDB comparten un máximo de 35 inicios/s y ocho solicitudes simultáneas. El tiempo de cobertura depende del tamaño del catálogo y de las respuestas de los proveedores.

Las búsquedas exactas completas pueden reutilizar sus IDs públicos entre cuentas mediante una clave hash de tipo/título/año; las resoluciones y la disponibilidad se guardan por usuario y fuente. La reutilización conserva su vencimiento original. Los endpoints manuales de `identity-enrichment` han sido retirados; no hay acción de inicio de mapeo en la web.

El endpoint de versiones autoriza primero la fuente y resuelve el IMDb desde el item ancla y el servidor; no acepta un IMDb del cliente como autoridad. Devuelve como máximo 40 entradas de la misma obra y generación, con filtros opcionales de categoría e idioma aproximado y cursor privado ligado al usuario, sesión, fuente, item y contexto. Solo incorpora IMDb estructurados del proveedor o asociaciones privadas verificadas y vigentes; títulos parecidos o mapeos pendientes no disparan TMDB ni se presentan como versiones confirmadas. Si el ancla no tiene IMDb válido, devuelve únicamente ese item. La calidad se infiere de etiquetas del proveedor y puede figurar como desconocida. Elegir una versión usa su ID, contentKey y playback propios; cambiar de serie cancela la carga anterior y consulta solo sus episodios.

El trabajador consulta progresivamente las listas de capítulos de series identificadas y guarda sus coordenadas e identidades en PostgreSQL; programa cada lista para nueva revisión una hora después de procesarla. Solo envía a TMDB el ID de serie y los números de temporada/capítulo. El IMDb opcional del capítulo no altera la reproducción. Una apertura de episodios lee la asociación guardada y valida padre, generación, título y coordenadas; no inicia el trabajo.

## Sincronización de progreso con Trakt

La cuenta Trakt se vincula por usuario mediante autorización OAuth por código de dispositivo. `GET /integrations/trakt` devuelve `{configured,connected,state,health,healthCause,healthObservedAt,healthExpiresAt,syncState}`. `state` es `not_configured`, `configuration_required`, `disconnected`, `authorization_in_progress`, `connected`, `sync_pending`, `degraded` o `reauthorization_required`; `configured` y `connected` conservan sus significados anteriores. `connected` confirma una vinculación local, no que Trakt haya aceptado recientemente sus tokens. `health` describe la última observación remota en RAM (`unknown`, `healthy`, `degraded` o `reauthorization_required`); `healthCause` usa solo `unknown`, `none`, `network_error`, `rate_limited`, `remote_unavailable`, `authorization_required`, `remote_rejected`, `invalid_response`, `token_unavailable` o `storage_unavailable`. La observación caduca a los cinco minutos y la caché está limitada a 512 usuarios; después de caducar o reiniciar el proceso, la salud vuelve a `unknown`. `syncState` (`idle`, `pending` o `failed`) se deriva de la cola durable. Si el almacén de integraciones no está disponible, el endpoint responde `503 INTEGRATION_STORE_UNAVAILABLE` en vez de representar el fallo como una cuenta desconectada o no configurada. `POST /integrations/trakt/device` inicia autorización y devuelve `{userCode,verificationUrl,expiresIn,interval}`; `POST /integrations/trakt/device/poll` devuelve el estado temporal de autorización; `DELETE /integrations/trakt` elimina la vinculación y cualquier autorización pendiente. Las mutaciones requieren cookie y CSRF.

`POST /playbacks/{id}/scrobble` acepta `{event:"start|pause|stop",positionSeconds,durationSeconds,sequence?}` con cookie y CSRF. La API obtiene la identidad del playback y del catálogo del servidor; la web nunca envía IDs IMDb/TMDB como autoridad. Para películas y series se usa una identidad IMDb estructurada o una resolución TMDB vigente con IDs externos comprobados; capítulos se informan con la identidad de serie y sus coordenadas.

Con Trakt conectado, `GET /progress` consulta `/sync/playback` y relaciona entradas por IDs IMDb/TMDB verificados; los episodios exigen serie, temporada y número exactos. También se muestran registros sin relación con el catálogo IPTV y se cuentan en `unmatchedCount`. El reproductor solo puede reanudar contenido IPTV con identidad exacta. Trakt solo proporciona progreso de reproducción pausada, no el historial completo de vistos. Los snapshots locales sin identidad se conservan junto al progreso remoto; las posiciones identificadas pendientes reemplazan la versión remota anterior de su misma clave hasta confirmarse. Si Trakt falla o falta configuración con una cuenta vinculada, la API devuelve HTTP 200 con progreso local, `source:"local"`, `integrationStatus:"degraded"` e `integrationErrorCode` de una lista cerrada; el error local de base de datos sigue siendo un error de servicio.

`PUT /progress` persiste primero el snapshot local. Si Trakt está conectado y el playback conserva una identidad verificada, el mismo commit añade o actualiza la fila de `trakt_scrobble_outbox`; la API responde `pending` y un worker del proceso intenta enviarla. Los eventos se coalescen por usuario/playback, se respetan `Retry-After` y las secuencias antiguas no pueden sustituir las nuevas. Se descartan sin reintentar los scrobbles sin duración o con progreso inferior al 1 % en `pause`/`stop` (Trakt responde 422) y las respuestas de validación/duplicado (400/404/409/422), para no degradar el estado de la integración por una entrada local inválida. La cola no contiene credenciales. La entrega es al menos una vez: un timeout después de que Trakt acepte el evento puede repetir el scrobble. La respuesta distingue estados pendiente y fallo; un error remoto nunca se reporta como envío correcto. Desconectar Trakt cancela las colas pendientes de progreso y acciones y conserva el progreso local.

`GET /library/items/{contentKey}/state` y `PUT /library/items/{contentKey}/state` aceptan solo referencias hexadecimales de 64 caracteres que pertenezcan al catálogo autorizado o al progreso del usuario y acciones cerradas. `watched` y `hidden` borran el avance local; `unwatched` conserva el avance y exige `{confirmHistoryRemoval:true}`; `restart` borra el avance local. La confirmación presentada antes de «No visto» debe explicar que se eliminará de Trakt el historial de visionado de esa película o episodio, y que el avance local se conserva. Con cuenta Trakt y una identidad IMDb/TMDB exacta, la transacción guarda una intención durable en `trakt_library_action_outbox`; el endpoint responde `pending` y no afirma que el cambio remoto ya se haya aplicado. Sin cuenta o identidad exacta informa `not_applicable`; un límite local de cola o configuración remota ausente se comunica como `failed` mientras se conserva la decisión local. La cola reemplaza la intención anterior por elemento y serializa acciones por usuario. `watched`/`unwatched` afectan historial; `hidden`/`restart` solo eliminan progreso y nunca historial. La entrega remota es al menos una vez.

Ejemplo sintético de una decisión local sin sincronización aplicable (todos los identificadores y valores del ejemplo son ficticios):

```json
{
  "contentKey": "0000000000000000000000000000000000000000000000000000000000000000",
  "kind": "episode",
  "action": "unwatched",
  "watched": false,
  "hidden": false,
  "sequence": 2,
  "updatedAt": "2026-01-02T03:04:05Z",
  "syncStatus": "not_applicable",
  "syncErrorCode": ""
}
```


Un worker reclama esas acciones con leases, las vuelve a leer bajo el bloqueo del usuario y verifica la secuencia local antes de llamar a Trakt. Visto añade la película o episodio exactos a `/sync/history`; no visto los elimina desde `/sync/history/remove`; ocultar/reiniciar consulta `/sync/playback` y borra solo filas con ID externo coincidente y coordenadas exactas, conservando historial. Respeta reintentos y limita escrituras por usuario; tras 12 intentos el estado durable queda `failed`. Los guardados de progreso/scrobble se serializan con las acciones y se rechazan como `stale` si su playback empezó antes o durante la acción. Un playback posterior puede reactivar progreso y evita que una limpieza remota retrasada borre su avance verificado. La finalización natural marca visto localmente antes de cerrar; si el guardado local falla, no se informa éxito. Cerrar sesión no borra historial local, estado de visionado, progreso, seguimientos ni la vinculación Trakt; «Desconectar Trakt» es una acción distinta que cancela pendientes y conserva el estado local.

`GET /series-follows` lista solo las referencias persistentes del usuario y deriva `availability` como `available`, `series_unavailable`, `catalog_unavailable` o `source_unavailable` contra la fuente y generación actuales. `POST /series-follows` guarda una serie exacta del catálogo activo; `DELETE` borra el seguimiento del usuario. `GET /sources/{id}/series/{seriesId}/continuation` valida fuente, serie y generación activa antes y después de leer la caché de episodios. Puede consultar los episodios de esa serie bajo demanda, pero listar seguimientos no inicia una descarga por serie. Omite especiales y no elige cuando IDs o coordenadas regulares son ambiguos. Ejemplos ficticios:

```json
{
  "follows": [{
    "id": "follow_demo_01",
    "sourceId": "source_demo_01",
    "sourceLabel": "Fuente de ejemplo",
    "seriesId": "42",
    "contentKey": "1111111111111111111111111111111111111111111111111111111111111111",
    "title": "Serie de ejemplo",
    "availability": "available",
    "createdAt": "2026-01-02T03:04:05Z",
    "updatedAt": "2026-01-02T03:04:05Z"
  }]
}
```

La continuación se muestra solo después de que el usuario la solicita y la aceptación explícita abre el episodio resuelto. Si la caché falta, la generación cambia o el destino resulta ambiguo, la web permite reintentar, abrir la ficha o buscar manualmente; no inicia un título/versión por similitud.

Los tokens de acceso/refresh y códigos de dispositivo se cifran con `TRAKT_ENCRYPTION_KEY` base64 de 32 bytes y AAD ligado al usuario/campo. La aplicación solo necesita `TRAKT_CLIENT_ID`; no guarda client secret. La migración aditiva 013 crea tablas nuevas y las imágenes anteriores pueden ignorarlas al volver a una versión anterior.
# Catálogo VOD unificado

En `GET /sources/{id}/items`, `unified=1` para películas y series agrupa las versiones por IMDb válido de la fuente o una resolución privada vigente cuya huella coincida. Acepta `genre` con los géneros admitidos y `unidentified=1` para entradas sin identidad confirmada. Los filtros de categoría e idioma se aplican antes de agrupar. La búsqueda normaliza mayúsculas, diacríticos y puntuación y consulta títulos español y original de metadatos verificados ya guardados; ordena exactos y prefijos antes de coincidencias contenidas. No combina títulos por similitud: el agrupamiento sigue dependiendo solo de IMDb verificado. El género requiere metadatos disponibles. Las entradas no identificadas pueden buscarse por su nombre del proveedor.

En el acceso a entradas sin identificar, sin búsqueda ni género, el total es `-1` y `hasMore` indica si existe otra página. Así no es necesario contar todo el catálogo. Los resultados y sus versiones se limitan a la fuente autorizada.
