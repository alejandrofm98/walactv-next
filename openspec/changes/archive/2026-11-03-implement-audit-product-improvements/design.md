# Design

## Context

Ver `proposal.md` para motivación y alcance. La API ya guarda catálogo por fuente/generación, progreso local ordenado y un outbox durable Trakt. `favoriteDestination` y los emparejamientos Trakt pueden resolver referencias exactas; Seguir viendo aún acaba en búsqueda textual. Las rutas de contenido españolas ya existen y se autorizan en Go. Los filtros solo sobreviven en `history.state`.

`favorites.kind` no admite series; crear favoritos de serie alteraría un contrato usado por imágenes anteriores. El catálogo ya guarda calendario de sincronización en `source_automatic_schedule`. El guardado actual de una fuente borra la anterior, por lo que no sirve para renovar contraseñas conservando catálogo. El proveedor usa un API de estilo Xtream, pero no hay EPG implementada. `trakt_accounts` conserva autorización cifrada y el outbox registra intentos; la consulta de estado actual ignora fallos de almacenamiento.

Los cambios activos `enhance-vod-player-tracks`, `unify-vod-catalog`, `redesign-immersive-web` y `add-content-deep-links` conservan su ownership y tareas. Este cambio consume su comportamiento disponible y añade solo las propuestas de producto; elegir una versión IPTV no es elegir una pista interna de audio/subtítulos.

## Goals / Non-Goals

**Goals:** contratos aditivos, decisiones del usuario persistentes y ordenadas, consultas acotadas, accesibilidad de las nuevas acciones y recuperación visible. Cada tarjeta o acción se resuelve por propietario/fuente/generación actuales antes de pedir medios.

**Non-Goals:** recuperación autónoma o por email, copiar programación externa, descargar XMLTV completo, autoplay del siguiente episodio o sustituir de forma implícita una cuenta IPTV por otra.

## Decisions

### Continuidad exacta y controles de visionado

Enriquecer GET `/api/v1/progress` con un destino saneado opcional `{sourceId,itemId,seriesId?,season?,episode?}` y estado de resolución `exact|ambiguous|unavailable`. Reutilizar las consultas exactas de favoritos y las resoluciones verificadas Trakt. Se prioriza el `contentKey` original aún vigente; un emparejamiento externo solo permite apertura directa si es inequívoco. Varias versiones requieren selección explícita. No se crea un resolver basado en nombres ni se reutiliza un ID de otra fuente.

Añadir `library_item_state`, con clave `(user_id,content_key)`, tipo `movie|episode`, `watched`, `hidden`, `restart_at` y `updated_at`. PUT `/api/v1/library/items/{contentKey}/state` acepta una acción de un enum cerrado y valida que la referencia pertenece a catálogo/progreso autorizado; el servidor deriva los datos y no confía en títulos del cliente. La decisión local se persiste aunque Trakt no esté vinculado o la acción remota falle, y la UI distingue sincronizada, pendiente, no aplicable y fallo.

Añadir `trakt_library_action_outbox`, ligado a usuario, `content_key`, identidad externa exacta, acción, secuencia, intentos, lease y error saneado. En la misma transacción que cambia el estado local, insertar o sustituir la intención remota cuando haya cuenta Trakt e identidad verificada; sin ellos conservar la acción local y no inventar una identidad. Un worker procesa el outbox de forma durable y con orden por entrada. `watched` añade la película o episodio al historial Trakt; `unwatched` quita de Trakt el historial de ese elemento y requiere confirmación explícita en la interfaz. `hidden` borra solo el avance de reproducción Trakt coincidente por ID externo exacto. `restart` borra progreso local y avance remoto, pero conserva el historial Trakt. Ni ocultar ni reiniciar eliminan registros de visionado. La UI muestra el estado del outbox y no anuncia sincronización remota antes de confirmarla.

El outbox es al menos una vez. Un timeout después de que Trakt acepte un `history add` puede provocar un duplicado al reintentar; deduplicar intenciones locales, respetar la última secuencia y mostrar el estado evita duplicados por doble clic, pero no promete exactamente una escritura frente a una respuesta remota ambigua. Nunca se resuelven acciones por título ni se ejecutan con identidades ambiguas.

La acción y el progreso se comparan por inicio de reproducción, no por la hora de llegada del guardado. Un playback anterior a `updated_at` no puede limpiar la marca, reaparecer en Seguir viendo ni revertir un reinicio. Un playback creado después puede generar nuevo progreso y rehabilitar su presencia. La finalización natural puede registrar visto local después del último guardado, conservando la semántica ya existente del scrobble remoto. Los errores de estas acciones se muestran junto al elemento y no aplican éxito optimista irreversible.

### Seguimiento y siguiente episodio

Añadir `series_follows` independiente de favoritos, con identificador opaco, propietario, fuente, ID de serie, `content_key`, título saneado y fechas; unicidad por usuario/fuente/serie. La fuente tiene FK con borrado en cascada para que su eliminación explícita retire el seguimiento ligado a ella. Cerrar sesión no borra nada. GET/POST/DELETE `/api/v1/series-follows` validan propietario y generación publicada; la UI integra series seguidas en Mi lista sin alterar los favoritos anteriores.

Un resolver de continuación reutiliza episodios autorizados y orden `(season,episode,id)`. Prioriza el episodio empezado; tras uno terminado elige su sucesor inequívoco en la misma serie/versión. Antes de iniciar una serie sin progreso elige el primer episodio regular; no mezcla especiales con temporadas normales automáticamente. Si falta inventario o hay numeración ambigua devuelve estado y acceso a ficha. El resolver se comparte entre seguimiento y el reproductor mediante GET `/api/v1/sources/{id}/series/{seriesId}/continuation`, con `afterEpisodeId` opcional validado. No descarga todos los episodios de todas las series al abrir Mi lista: usa caché vigente y resolución explícita acotada.

`onEnded` conserva el medio detenido y presenta el sucesor con Volver/Ver siguiente; no usa cuenta atrás. Aceptar pasa por el cierre y guard de ruta existentes antes de abrir un nuevo playback. El cambio de versión/idioma exige volver a elegir. Una respuesta tardía queda ligada a la ruta y playback que la solicitó.

### Versiones y URLs de biblioteca

Crear una presentación de versión a partir de `language`, `containerExtension` y tokens explícitos del nombre ya usados por la UI. La resolución se rotula como declarada/inferida del proveedor, nunca como sondeo de calidad. Desconocidos tienen etiqueta visible. Presentar opciones como lista/radios o selector con resumen legible completo; mantener el nombre original accesible. Recordar en almacenamiento local no secreto, separado por usuario, el último idioma/calidad elegidos como preferencia de orden/presentación; no iniciar reproducción ni sustituir una selección explícita por ella.

Añadir rutas de sección `/directo`, `/peliculas`, `/series`, `/mi-lista`, `/acestream`, `/cuenta` y `/` Inicio. Son compatibles con las rutas existentes que tienen segmentos de contenido. Queries españolas validadas representan búsqueda, idioma, categoría, modo, género y página recuperable. No publicar cursores privados. Descubrimiento efímero recompone la primera página conservando filtros y explica el reinicio; el catálogo numerado conserva página. Incluir el marcador de origen ya existente cuando el contexto depende de fuente y rechazar origen distinto.

Centralizar parseo/construcción y ampliar la whitelist de retorno tras login. Cambiar filtros confirmados o sección crea historial; búsqueda en edición usa replace o espera submit para evitar una entrada por tecla. La URL prevalece sobre `history.state`; este último sigue siendo útil para foco, scroll y datos efímeros. Normalizar parámetros inválidos mediante reemplazo, sin repetir consultas ni reiniciar playback al corregir solo presentación de URL.

### Fuente y guía

Ampliar el estado de catálogo con `lastSucceededAt`, `nextSyncAt` y errores saneados obtenidos de las tablas existentes; `updatedAt` no se reinterpretará como éxito si hubo un fallo. Cuenta muestra fechas desconocidas honestamente y usa el reintento ya implementado.

Añadir PUT `/api/v1/sources/{id}/credentials` con los mismos formatos de entrada y validación que creación. Permite renovar contraseña caducada o corregir la contraseña manteniendo base normalizada y usuario; no exige que la contraseña anterior siga funcionando. Valida las nuevas credenciales antes de cualquier escritura. Si cambian base o usuario, devolver `SOURCE_ACCOUNT_CHANGED` y conducir al flujo de sustitución confirmada existente; una cuenta distinta no puede heredar el catálogo de otra. Actualizar cifrado y datos de cuenta en una transacción sin DELETE de fuente. Bajo los locks existentes, revocar medios/trabajos que usan el secreto anterior, conservar generación publicada y programar una sincronización con el nuevo secreto. Ante fallo anterior al commit permanece todo intacto; ante fallo de sync permanece el catálogo anterior y error recuperable.

La EPG usa GET `/api/v1/sources/{id}/live/{itemId}/guide`, autenticado y `private,no-store`. Verifica un canal de la generación activa y consulta `get_short_epg` con su ID por el cliente controlado del proveedor. Solo una consulta explícita por canal visible/seleccionado, nunca un N+1 de tarjetas. Aplicar 5 s, 512 KiB de respuesta, 32 entradas parseadas, 2 programas devueltos, caché RAM 60 s por fuente/canal y límite 10 consultas/min por usuario; compartir admisión por cuenta y descartar al cambiar fuente/cerrar sesión. Parsear epoch o fechas con zona explícita; omitir horarios ambiguos. Decodificar títulos base64 solo con tamaño limitado y tratar todo como texto. Colección ausente implica no soportada; vacía implica sin programación; error implica recuperación. Sin llamadas al proveedor real durante implementación.

### Acceso e integración

El control de contraseña alterna `type`, usa botón con `aria-pressed`/etiqueta clara y mantiene `autocomplete=current-password`. Bloq Mayús proviene de `getModifierState` cuando existe; no se infiere por el texto. Solo un usuario autenticado con rol `admin` puede listar cuentas y asignar una contraseña nueva desde Cuenta. GET `/api/v1/admin/users` devuelve únicamente ID opaco, nombre y fecha de creación; PUT `/api/v1/admin/users/{userId}/password` valida la contraseña y su confirmación, calcula bcrypt en Go y revoca las sesiones del usuario afectado. El contrato nunca acepta ni devuelve hashes en la UI, no escribe la contraseña en logs y no requiere correo. No hay flujo de autorecuperación.

GET Trakt conserva `configured/connected` para compatibilidad y añade estado/fecha observada. Los fallos DB devuelven error; la UI tiene carga, dato, error y anterior separados. La existencia de credenciales indica vinculada, no salud remota comprobada. Derivar `syncState` de los outboxes durables de scrobble y acciones de biblioteca; registrar en RAM por usuario los resultados reales de refresh/progreso/outbox, con causa saneada y caducidad de cinco minutos. Tras caducar o reiniciar se muestra remoto sin comprobar; no se necesita migración de salud. Un access token vencido no implica revocación si puede renovarse. Un 401/invalid_grant definitivo observado solicita revincular, y red/429/5xx degrada con recuperación. Éxito posterior limpia el fallo vigente. Limitar y purgar esta caché; desconectar o vincular invalida sus observaciones.

## Risks / Trade-offs

- [Edición remota accidental de historial Trakt] → Confirmar de forma explícita «No visto» y describir que quitará los registros remotos; ocultar y reiniciar solo borran avance, nunca historial.
- [Acción Trakt duplicada o ambigua] → Outbox durable, secuencia por elemento, estado visible y límite documentado de entrega al menos una vez.
- [Guardados tardíos revierten una acción] → Barrera ligada al inicio de playback, transacción e invalidación de respuestas antiguas en UI.
- [Versión o capítulo equivocado] → Referencias exactas y sucesor inequívoco; volver a ficha cuando haya duda.
- [Renovación cambia cuenta] → Conservar catálogo solo para base+usuario iguales y exigir sustitución confirmada para otra identidad.
- [EPG ausente o datos maliciosos] → Integración opcional, límites, texto seguro y estados separados; el vídeo sigue disponible.
- [Conflictos con cambios activos] → Tareas de este cambio no marcan otros cambios; coordinar propiedad de Library, Player, rutas y API antes de paralelizar.

## Migration Plan

Crear la siguiente migración libre después de 016 con `library_item_state`, `series_follows` y `trakt_library_action_outbox`, sus constraints/FKs e índices por propietario. No reescribir 001–016, no convertir `favorites.kind` y no borrar progreso existente. La instalación nueva obtiene tablas vacías; una base existente conserva sus datos. El job `walactv migrate` existente aplica la transacción bajo advisory lock antes de arrancar la API. Confirmar compilación y migración con una PostgreSQL local aislada si las comprobaciones de base están autorizadas.

No cambia Compose, servicios, puertos, variables, secretos, red ni PostgreSQL externa de Dokploy; se mantiene `API_REPLICAS=1`. Una imagen anterior ignora las tablas nuevas y sigue leyendo favoritos/progreso anteriores; las nuevas decisiones locales no serán visibles en esa imagen. El rollback es de imagen y conserva esquema/datos: no ejecutar down/DROP. Si la migración falla, su transacción revierte y la API nueva no arranca; corregir y reintentar el migrador sin reset de base. Producción, push y despliegue quedan fuera de esta implementación local.
