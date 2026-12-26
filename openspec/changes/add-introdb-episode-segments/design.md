# Design

## Context

El reproductor VOD ya muestra una oferta explícita de siguiente episodio cuando el evento `ended` del vídeo ocurre (`player.component.ts` y `player-next-episode.component.*`). La API resuelve identidades externas de películas y series con TMDB (`resolvePlaybackIdentity`) y guarda resoluciones privadas por huella; las series resueltas conservan su `imdb_id`. El catálogo activo guarda series en `source_catalog_entries` y los episodios se consultan con `private.episodes`. La API usa una réplica y aplica migraciones aditivas antes de arrancar.

IntroDB (introdb.app) expone lecturas públicas sin clave en `https://api.introdb.app/segments?imdb_id=…&season=…&episode=…`; el IMDb es el de la serie (no el del episodio) y la respuesta incluye `intro`, `recap`, `outro`, `post_credits` y flags `no_intro`, `no_recap`, `no_outro` que distinguen ausencia confirmada de desconocido. También publica datos abiertos diarios ODbL como respaldo si el servicio cambia. TheIntroDB acepta IMDb/TMDB pero prefiere TVDB y añade versiones por duración; no se integra en esta primera iteración.

## Goals / Non-Goals

**Goals:** conocer intro y créditos de cada episodio bajo demanda; marcar intro/outro en la línea de tiempo; botón «Saltar intro» dentro de la intro; ofrecer el siguiente episodio al entrar en los créditos sin reproducción automática; mantener reproducción, progreso, scrobble y lease intactos cuando falten datos o falle el proveedor.

**Non-Goals:** películas y Live, saltar automáticamente sin acción explícita, cuenta atrás, envío de marcas a IntroDB, API keys, segundo proveedor, preferencias persistentes, cambios de CSP/Compose/variables, descarga masiva del export abierto.

## Decisions

### 1. Proveedor único IntroDB desde Go

Se llama solo al host fijo `https://api.introdb.app` con `GET /segments`, `imdb_id`, `season` y `episode`. Cliente HTTP propio con timeout de 3 s por intento, sin redirecciones, máximo 64 KiB de respuesta, `Accept: application/json` y una sola petición por clave con singleflight. Se aceptan `start_ms`/`end_ms` y, si faltan, `start_sec`/`end_sec`; se redondean a milisegundos. Se valida que la respuesta corresponda al IMDb/temporada/episodio solicitado, que no sea película y que cada segmento tenga `0 <= inicio < fin`; un segmento inválido se ignora sin invalidar los demás. Ante 429/5xx/red/timeout se activa un enfriamiento global de 30 s (o `Retry-After` acotado a 300 s) y no se reintenta durante la reproducción; el error se traduce a `unavailable`, sin exponer cuerpo, URL ni logs con datos privados.

Alternativa: llamar a IntroDB desde Angular. Se rechaza porque expone la IP del usuario y obliga a cambiar la CSP, sin caché ni control de límites. Alternativa TheIntroDB: válida como fallback futuro, pero exige otra identidad (TVDB) y no aporta hoy frente a la resolución IMDb ya disponible.

### 2. Endpoint autenticado y autorización previa

`GET /api/v1/sources/{id}/series/{seriesId}/episodes/{episodeId}/segments` con cookie de sesión, `Cache-Control: private, no-store`. Valida fuente propia con `sourceFor`, que la serie exista en la generación activa y que el episodio pertenezca a la lista de la serie (`private.episodes`). Resuelve la identidad con `resolvePlaybackIdentity(..., "episode", episodeID, seriesID, episode)`, que prefiere la resolución TMDB verificada y vigente y recurre al `imdb_id` estructurado del proveedor; nunca busca por título ni llama a TMDB. Sin IMDb válido o sin temporada/episodio positivos responde 200 `{status:"unavailable"}` sin llamada externa. Serie ausente, ajena o episodio inexistente responden 400/401/404/503 como los endpoints de catálogo; los fallos del proveedor durante la lista de episodios mantienen el mapeo existente.

Contrato de respuesta: `{status:"ready"|"empty"|"unavailable", intro?, recap?, outro?, postCredits?}`, con cada segmento `{startSeconds,endSeconds}` o ausente. `ready` si hay al menos un segmento válido; `empty` si la consulta no devolvió segmentos; `unavailable` si falta identidad, hay enfriamiento/error o no hay almacén. El cliente solo usa intro y outro; recap/postCréditos se conservan normalizados para futuras superficies sin añadir UI ahora.

### 3. Caché persistente global y degradación aislada

Migración aditiva `023_introdb_segment_cache.sql`: tabla `introdb_segment_cache(imdb_id, season, episode, status, payload, fetched_at, expires_at)` con PK por identificadores públicos y `CHECK` de IMDb/temporada/episodio/estado (`ready`, `empty`). Es global porque son datos públicos de la obra y evita duplicar llamadas entre usuarios; no incluye usuario, fuente, URL ni secretos. TTL: 7 días si hay segmentos o IntroDB confirma ausencia de intro y outro (`no_intro` y `no_outro`), 6 horas si todo es desconocido (`null` sin flags). Lectura con `expires_at > now()`; payload corrupto se trata como miss. Escritura best-effort con `ON CONFLICT`. Si la base falla al leer/escribir caché se ignora y se intenta el proveedor o se responde `unavailable`; nunca provoca error de reproducción. La tabla es compartida entre réplicas, pero el singleflight y el enfriamiento siguen en memoria del proceso (`API_REPLICAS=1` se mantiene).

### 4. Consulta asíncrona y marcas en el reproductor

Tras activar un playback de episodio, el reproductor pide los segmentos con timeout de cliente de 5 s, sin spinner ni bloqueo. Cada petición se liga al `playback.id` y a un contador de generación: respuestas tardías de otro episodio, cierre o cambio de versión se descartan. `status !== "ready"` o error dejan el estado vacío y no muestran avisos. Se guardan en señales (`episodeSegments`, `introSegment`, `outroSegment`). La duración reactiva de la línea de tiempo (`timelineDuration`) alimenta marcos proporcionales: intro en coral (`--color-accent`) y créditos en menta (`--color-live`) bajo la pista nativa, con resumen accesible (`aria-describedby`) y sin interceptar el control de rango. El botón superpuesto «Saltar intro» aparece solo cuando la posición lógica está dentro de `[intro.startSeconds, intro.endSeconds)` de un episodio en reproducción (no Live, no fallo, no fin natural, no espera de toque) y salta a `endSeconds` acotado a la duración usando `seekTo`/`performTranscode` existentes, conservando lease y progreso. Se desactiva mientras hay conversión ocupada. La píldora mide al menos 44 px, tiene contraste AA, respeta `prefers-reduced-motion` y no duplica controles.

### 5. Siguiente episodio al entrar en los créditos

Al cruzar `outro.startSeconds` (una vez por playback) el reproductor consulta la continuación existente (`GET /series/{id}/continuation`) de forma silenciosa, sin mostrar carga ni mover foco. Solo si el resultado es `ready` con episodio concreto muestra la oferta existente (debajo del vídeo y como acción superpuesta «Siguiente episodio» durante los créditos, útil en pantalla completa) con texto de créditos finales; si falla, termina o es ambiguo no se muestra nada nuevo y el flujo de `ended` sigue igual. La oferta se puede descartar; al llegar al final natural se resuelve de nuevo como hasta ahora. Aceptar la oferta antes del final: valida primero fuente/serie/episodio candidato contra el catálogo; después guarda el avance final al servidor, envía `stop` a Trakt si corresponde y marca el episodio como visto con la misma API que el final natural (avisando si Trakt queda pendiente/falla), y solo entonces navega. La navegación existente confirma el cierre del playback con el mismo lease; si guardar el estado de visto falla se muestra `save_failed`, se reanuda el temporizador de progreso y no se navega. No hay autoplay ni cuenta atrás.

### 6. Presentación y compatibilidad

Se mantiene la dirección Coral editorial: marcas finas en la línea de tiempo, píldora oscura con acción coral; textos concisos en español. Sin nuevas dependencias ni iconos externos. En 320 px la píldora no tapa la barra de controles y la oferta apilada ya existente sigue siendo accesible. Live y películas conservan su composición. No se modifican contratos de playback, progreso, Trakt, biblioteca ni playlist.

## Risks / Trade-offs

- [Cobertura o exactitud comunitaria variable] → Solo se muestran marcas y acciones si hay segmentos válidos; sin datos no se inventa nada; el usuario siempre puede ignorar o volver atrás; el flujo natural de fin sigue disponible.
- [Desfase por versión/duración distinta] → Segmentos validados y acotados a la duración conocida; saltar intro nunca sale del medio; el outro solo dispara la oferta, no un salto automático.
- [Identidad IMDb errónea del proveedor] → Se prefiere la resolución TMDB verificada y vigente; el fallback estructurado sigue la política existente; no hay búsqueda aproximada.
- [Caída o límite de IntroDB] → Timeout corto, sin redirecciones, cooldown y caché; degradación a `unavailable` sin afectar vídeo, progreso ni lease.
- [Privacidad] → Solo se envían desde Go IMDb, temporada y episodio (IDs públicos); nunca URL/categoría/cuenta/sesión; el navegador no contacta al tercero.
- [Oferta temprana molesta o duplicada] → Solo una vez por playback, solo si hay sucesor inequívoco, descartable y sin foco automático; el botón superpuesto y la oferta inferior comparten estado.
- [Caché obsoleta] → TTL acotado; se refresca al vencer; un payload inválido no se sirve y se vuelve a consultar.

## Migration Plan

Añadir `apps/api/migrations/023_introdb_segment_cache.sql` como migración aditiva ejecutada por `walactv migrate` antes de la API; no modifica tablas existentes ni requiere backup especial. Una imagen anterior ignora la tabla; un rollback de imagen conserva la migración y no se ejecutan `DROP`/down. No se añaden variables de entorno, secretos, servicios, puertos ni cambios de Compose. No aplicar en PostgreSQL productiva durante esta tarea.

## Validation

Pruebas Go deterministas con `http.RoundTripper` simulado: parámetros y host, parseo ms/segundos, segmentos inválidos, respuesta de otra temporada/IMDb, cuerpo excesivo, 429/5xx/enfriamiento, singleflight y caché con fixture PostgreSQL aislado cuando `WALACTV_QUEUE_TEST_DSN` esté disponible. Pruebas de handler: autorización, generación activa, episodio ajeno, sin IMDb, caché y degradación. `go build ./...`, `go test` afectados con `-race`, `npm run build`, `git diff --check` y revisión estática de seguridad/privacidad. No se consulta IntroDB real desde pruebas automatizadas; las comprobaciones reales del proveedor las coordina el agente principal.
