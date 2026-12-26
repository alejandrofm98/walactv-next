# Plan de próximas funciones · WalacTV Next

Fecha: 2026-12-26. Estado: **plan y mockups para revisión; nada implementado todavía**.

Referencias:
- Investigación de producto: [`docs/netflix-nuvio-feature-research.md`](netflix-nuvio-feature-research.md).
- Mockups de todas las superficies nuevas/modificadas: [`prototypes/walactv-next-features/`](../prototypes/walactv-next-features/README.md).
- Reglas del proyecto: [`AGENTS.md`](../AGENTS.md), [`DESIGN.md`](../DESIGN.md), [`docs/deployment.md`](deployment.md).

## 1. Objetivo y alcance

Implementar por fases las funciones aprobadas de Netflix/Nuvio que faltan en WalacTV, **salvo el control parental/PIN**, que el usuario ha descartado expresamente. Cada fase se diseña y aprueba con OpenSpec antes de tocar código; el orden propuesto minimiza dependencias y entrega primero lo que más se usa.

### Incluido

1. Preferencias de reproducción persistentes: idioma de audio/subtítulos, subtítulos forzados, solo pistas preferidas y estilo de subtítulos con vista previa.
2. Maratón configurable: auto-skip de intro/resumen, autoplay del siguiente episodio (opt-in), «¿Sigues viendo?», bloqueo de miniaturas no vistas y velocidad de reproducción.
3. Biblioteca madura: filtros, orden y búsqueda en Mi lista; Historial de visionado; estados claros y acciones existentes de biblioteca.
4. Listas con nombre: crear/editar/borrar, añadir/quitar títulos, portada compuesta y acción «Añadir a lista» desde la ficha.
5. Inicio personalizable: reordenar/ocultar filas y feedback explícito (`Me gusta`, `Ya la vi`, `No me interesa`); filas de recomendación basadas en gustos y filtradas al catálogo disponible.
6. Descubrimiento por estado de ánimo: «¿Qué te apetece?» con filtros deterministas de tema, duración y resultados disponibles; sin IA generativa.
7. Ficha enriquecida: tráiler bajo demanda, «Más como esto» filtrado a títulos disponibles y próximo episodio con fecha (cuando TMDB lo sepa).
8. Avisos y recordatorios: centro de avisos en la app, recordatorio de eventos deportivos y de próximos episodios/estrenos, exportación `.ics`.
9. PWA instalable + Media Session: manifiesto, service worker mínimo, controles en pantalla de bloqueo y tarjeta de instalación en Ajustes.
10. Web Push y avisos en dispositivo, una vez validada la PWA y las preferencias de aviso.
11. **Fase exploratoria** de descargas offline: solo spike/decisión tras las fases anteriores; no forma parte del primer ciclo.

### Excluido

- Control parental / PIN / modo infantil (descartado por el usuario).
- Addons de Stremio, plugins, torrents, Debrid, Usenet, P2P y reproductores externos.
- Juegos, planes, facturación, anuncios y perfiles de hogar completos con fuentes independientes.
- Búsqueda con IA generativa o chat; solo filtros curados y deterministas.
- Publicación, push a Git, despliegues o migraciones de producción sin autorización y destino verificado.

## 2. Supuestos y decisiones de partida

- **Mockups primero**: la interfaz de referencia es `prototypes/walactv-next-features/`; cualquier cambio de composición/copy relevante se revisa en el prototipo antes de implementarlo.
- **Dirección visual**: se conserva `A · Coral editorial` de `DESIGN.md` (tokens, Instrument Serif/Sans, DM Mono, rail de 244 px, móvil con cabecera y 6 destinos). No se añaden temas, colores ni recursos de terceros.
- **Autoplay apagado por defecto**: el mockup lo muestra activado solo para enseñar la tarjeta de siguiente episodio. En producto se propone desactivado por defecto para conservar la elección explícita y el respeto al lease; activarlo será preferencia del usuario.
- **Dependencia de TMDB**: tráiler, próximo episodio, «Más como esto» y recomendaciones necesitan identidad TMDB verificada. Si `TMDB_API_TOKEN` falta o la identidad no está resuelta, esos bloques desaparecen y nunca bloquean ficha, Inicio, listas ni reproducción.
- **Trakt**: las nuevas acciones no borran ni reescriben historial remoto en silencio. Las decisiones que afecten a Trakt siguen el patrón existente de outbox durable, confirmación explícita y estado pendiente/fallido visible.
- **Una fuente por usuario** se mantiene; no se introducen subperfiles ni compartición de fuentes.
- **`API_REPLICAS=1`** se conserva mientras leases/streams estén en memoria; los trabajos nuevos (recordatorios/avisos) deben ser durables e idempotentes para no depender de RAM ni duplicarse si se reinicia.
- **Privacidad**: ninguna URL de proveedor, credencial ni token en URLs internas, respuestas, logs, notificaciones o prototipos. Las mutaciones nuevas exigen cookie + CSRF y validación de propiedad en Go.

## 3. Mapa de fases

| Fase | Funcionalidad | Mockups de referencia | Cambio OpenSpec previsto | Esfuerzo orientativo |
|---|---|---|---|---|
| 1 | Reproducción y maratón | `Ajustes · Reproducción`, `Ajustes · Maratón`, `Ajustes · Cuenta y fuente`, `Reproductor · VOD`, `Reproductor · siguiente`, `Reproductor · ¿Sigues viendo?` | `add-playback-preferences` | Medio |
| 2 | Biblioteca, historial y listas | `Mi lista · filtros`, `Historial`, `Listas · todas`, `Lista · detalle` + diálogos de lista | `add-library-history-lists` | Medio |
| 3 | Descubrimiento, ánimo y ficha | `Inicio · personalizada`, `Inicio · menú de tarjeta`, `Inicio · personalizar`, `Inicio · ¿Qué te apetece?`, `Ficha · serie`, `Ficha · película` + diálogo de tráiler | `add-personalized-discovery-enrichment` | Medio-alto |
| 4 | Avisos, recordatorios y PWA | `Avisos · centro`, `Eventos · recordatorios`, `Ajustes · Avisos`, `Ajustes · Aplicación` | `add-reminders-notifications-pwa` | Alto |
| 5 | Descargas offline (exploratoria) | `Descargas offline`, botón Descargar en ficha de película | `explore-offline-downloads` (solo si se aprueba el gate) | Alto / incierto |

**Regla de paso**: no se abre implementación de una fase sin (a) mockups revisados/aprobados y (b) cambio OpenSpec con proposal/specs/tasks aceptado. Los cambios OpenSpec son propuestas de secuencia, no nombres definitivos hasta crearlos.

## 4. Fases en detalle

### Fase 1 · Preferencias de reproducción y maratón

**Objetivo**: que el reproductor recuerde cómo quiere ver cada persona y que las series se puedan ver de corrido sin perder control ni seguridad.

**Incluye**
- **Audio/subtítulos**: idioma preferido de audio, idioma preferido de subtítulos, subtítulos forzados y opción de mostrar solo pistas preferidas.
- **Estilo de subtítulos**: tamaño S/M/L, color (blanco/menta/ámbar), fondo (oscuro/suave/ninguno), negrita, contorno/sombra y posición (abajo/centro/arriba). Vista previa en vivo en Ajustes.
- **Velocidad**: selector discreto en el reproductor (0,75×–1,5×) y valor por defecto en Ajustes; solo VOD.
- **Maratón**: auto-skip de intro y resumen (con segmentos IntroDB válidos), autoplay del siguiente episodio (opt-in), umbral créditos/fin, «¿Sigues viendo?» tras N episodios y difuminado de miniaturas no vistas.
- **Reorganización de Ajustes** en secciones (`Reproducción`, `Maratón`, `Avisos`, `Aplicación`, `Cuenta y fuente`) conservando Idioma/Navegación/Progreso/Fuente en `Cuenta y fuente`.
- **Reproductor**: píldora de salto con tiempo restante, chip de velocidad, modal de pistas con acción a Estilo de subtítulos, tarjeta de siguiente episodio con cuenta atrás cuando autoplay esté activo y diálogo de pausa «¿Sigues viendo?».

**API, Go y PostgreSQL**
- Nueva tabla de preferencias de reproducción/maratón por usuario (o columnas aditivas validadas; se decidirá en el diseño OpenSpec). Migración nueva posterior a la `027`; no modificar migraciones aplicadas.
- `GET /api/v1/account/playback-preferences` y `PUT /api/v1/account/playback-preferences` (cookie+CSRF), con defaults del servidor, validación estricta de valores permitidos (idiomas normalizados, tamaños, colores, fondos, velocidad, booleanos, umbral de episodios) y respuesta saneada. Mantener `GET/PUT /account/preferences` sin romper contrato existente.
- La API ya expone pistas de audio/subtítulos y segmentos; el cliente aplica preselección y estilo. La API no devuelve URLs de proveedor ni credenciales. Validar selección de pista contra las disponibles igual que hoy.
- **Autoplay y lease**: para pasar de episodio, cerrar/confirmar la reproducción anterior antes de crear la nueva (mismo patrón de cierre actual). Si el cierre o la nueva autorización fallan, se muestra error accionable y no se reproduce en silencio. «¿Sigues viendo?» pausa el vídeo y detiene la cadena de autoplay; el heartbeat/lease sigue lo ya especificado (no crear conexiones nuevas mientras está pausado).
- **Auto-skip**: solo actúa con segmento válido y posición dentro del tramo; no debe saltar si el reproductor está en error, pausa manual o fin natural. No usa conexiones del proveedor adicionales.

**UI a modificar**
- `library-settings.component.*` (nueva navegación por secciones y paneles).
- Reproductor VOD: controles, pistas, subtítulos, avisos de segmento, tarjeta de siguiente episodio y diálogo de pausa.
- Implementar con componentes/servicios independientes si el refactor de `harden-security-performance` sigue abierto; conservar foco, `prefers-reduced-motion`, 44 px y `safe-area`.

**Criterios de aceptación**
- Las preferencias persisten tras recargar y se aplican al abrir un VOD nuevo o el siguiente episodio.
- La vista previa reproduce exactamente el estilo aplicado (también en conversión compatible/subtítulos extraídos).
- Autoplay apagado por defecto; activado requiere cerrar reproducción anterior, respeta lease y se puede cancelar con «Ahora no» o `Esc`.
- «¿Sigues viendo?» aparece tras el número configurado de episodios y nunca reproduce solo al reanudar.
- Ajustes actuales de Idioma/Navegación/Progreso/Fuente conservan su comportamiento y contrato.
- Pruebas Go de validación/permisos y pruebas de flujo del reproductor con proveedor simulado; 320/390/768/1440 sin overflow.

**OpenSpec**: `add-playback-preferences` — nueva capacidad `playback-preferences`; delta de `vod-player-experience` (autoplay opt-in, auto-skip, pausa de seguridad) y de ajustes/biografía si aplica. Revisar la regla vigente de «elección explícita» y dejarla explícitamente matizada por la preferencia.

---

### Fase 2 · Biblioteca, historial y listas

**Objetivo**: convertir Mi lista en una superficie de gestión real y añadir listas con nombre sin perder favoritos, seguimiento de series ni reglas de Trakt.

**Incluye**
- **Mi lista**: pestañas `Mi lista / Historial / Listas`; filtros por tipo y estado (`Todo`, `Películas`, `Series`, `Canales`, `Sin empezar`, `En curso`, `Vistos`); orden (`Añadido recientemente`, `A - Z`, `Mejor valoradas`, `Más recientes`); búsqueda en vivo; estados de cada tarjeta; quitar de Mi lista.
- **Historial**: agrupado por recencia, filtros por tipo/estado, búsqueda, miniatura panorámica, contexto de episodio, fecha, barra de progreso y acciones `Continuar` / `Volver a ver`, ficha y quitar del historial.
- **Listas con nombre**: tarjetas con portada compuesta, crear/editar lista (nombre + nota), detalle con rejilla, añadir títulos y quitar; acción `Añadir a lista` en ficha (integración mínima en esta fase; la ficha completa llega en Fase 3).
- **Ocultar/spoilers** de miniaturas no vistas en ficha y listas de episodios si no se entregó en Fase 1.

**API, Go y PostgreSQL**
- **Historial**: nueva lectura paginada `GET /api/v1/library/history` (cursor opaco, sin IDs/URLs de proveedor) que compone progreso y estado de biblioteca existentes, con filtros y orden; no consulta al proveedor. Si hay que distinguir «oculto de Seguir viendo» de «quitado del historial», añadir una marca aditiva en `library_item_state` o tabla equivalente; **nunca borrar historial de Trakt** sin flujo explícito ya existente. Definir en la spec qué significa exactamente quitar del historial (recomendado: ocultar solo de la vista local; ofrecer tras confirmación la acción existente de no visto si se quiere quitar en Trakt).
- **Listas**: migración aditiva con tablas de listas y elementos por usuario; límites de listas por cuenta, títulos por lista y longitud de texto; validación de propiedad en cada lectura/escritura. Endpoints CRUD (`/api/v1/lists`, `/api/v1/lists/{id}`, `/items`), idempotentes, cookie+CSRF; orden estable por posición/added_at. Se guarda `contentKey`/tipo ya validado, nunca la URL de origen; si el título deja de existir se conserva la referencia y se ofrece buscar en catálogo, como favoritos.
- Resolver acciones de Mi lista (favoritos/canales/seguir series) existentes; no duplicar tablas de favoritos salvo lo necesario para filtros/orden. Reutilizar claves de `contentKey` y reglas de deduplicación ya documentadas.
- **Rendimiento**: consultas paginadas y filtradas en SQL; no cargar el catálogo global; índices existentes de progreso/biblioteca; no N+1.

**UI a modificar**
- `library-favorites.component.*` → biblioteca con pestañas; nuevos componentes para historial, listas y diálogos (`crear/editar lista`, `añadir a lista`, `añadir títulos`).
- Ficha: botón `Añadir a lista` y corazón de Mi lista; el resto de mejoras visuales de ficha va en Fase 3.
- Conservar heart táctil de 44 px, estados vacíos editoriales, foco y scroll. La fila de filtros en móvil conserva el scroll horizontal con snap.

**Criterios de aceptación**
- Filtros/orden/búsqueda de Mi lista son recuperables al volver de ficha/reproductor y no alteran datos de otras cuentas.
- Historial muestra solo elementos autorizados de la cuenta y sus acciones no crean conexiones al proveedor ni borran Trakt en silencio.
- Crear/editar/borrar lista, añadir/quitar títulos y abrir una lista funciona tras recargar; límites y validaciones devuelven errores accionables.
- Añadir a lista desde ficha se refleja en la lista sin duplicados.
- Pruebas de pertenencia, CSRF, idempotencia y paginación; 320/390/768/1440 sin overflow.

**OpenSpec**: `add-library-history-lists` — nueva capacidad `named-lists`; deltas de `personal-viewing-library` (filtros/historial/acciones), `catalog-navigation` si la URL interna de biblioteca necesita estado recuperable, y `private-session-library` si añade permisos/rutas.

---

### Fase 3 · Inicio personalizable, ánimo y ficha enriquecida

**Objetivo**: que la portada se adapte al gusto con control explícito y que la ficha ayude a decidir y recordar sin depender de datos inventados.

**Incluye**
- **Inicio**:
  - Botones `¿Qué te apetece?` y `Personalizar Inicio`.
  - Pantalla/panel `Personalizar Inicio`: ordenar filas (flechas o arrastre accesible), activar/ocultar filas; `Seguir viendo` siempre arriba y bloqueada; contador de visibles; restablecer.
  - Fila de recomendación `Porque te gustó …` (semilla de gustos) y filas existentes de Cinemeta/categorías del proveedor.
  - Menú de tarjeta: `Me gusta`, `Ya la vi`, `No me interesa`. `No me interesa` oculta la tarjeta de futuras recomendaciones; `Ya la vi` añade señal de descubrimiento (no borra historial de Trakt); `Me gusta`/`No me interesa` como señales. Las acciones deben ser reversibles desde la ficha.
  - Diálogo `¿Qué te apetece?`: moods curados (`Algo ligero`, `Algo intenso`, `En familia`, `Tengo poco tiempo`, `Con nostalgia`), duración, resultados limitados a títulos del catálogo activo; botón `Otra combinación`.
- **Ficha** (series y películas):
  - Tráiler como objeto cinematográfico: se abre solo al pulsar; estado de carga/reproducción simulado o reproductor real según decisión CSP; alternativa `Abrir fuera`.
  - `Más como esto`: recomendaciones/similares de TMDB filtrados a títulos con destino exacto disponible en la fuente activa; si no hay coincidencias, no se muestra.
  - Próximo episodio en series: código, título, fecha/hora y aviso `Aún no está en tu fuente` cuando TMDB lo sepa; botón `Recordármelo` (persiste en Fase 4/almacén de recordatorios) y `.ics`.
  - Reacciones `Me gusta` / `No me interesa` y `Añadir a lista` (ya operativo desde Fase 2).
  - `Descargar` visible solo si Fase 5 está aprobada; mientras tanto no se muestra en producción (el mockup lo incluye como vista previa exploratoria).

**API, Go y PostgreSQL**
- Preferencias de Inicio por usuario (orden/visibilidad de filas) con validación contra filas conocidas; desplazar persistencia de filas del proveedor a referencias saneadas (nunca URLs/credenciales). Endpoints `GET/PUT /api/v1/account/home-preferences` o integrados en preferencias de cuenta, CSRF.
- Feedback de contenido: tabla aditiva por usuario/clave de contenido con `like`, `dislike`, `seen`, `dismissed_at`; unicidad y validación de pertenencia; endpoints de lectura/escritura; no se envía a TMDB ni a terceros datos de identidad del usuario. `No me interesa` se aplica en consultas de filas de recomendación; no afecta a búsqueda/catálogo.
- Recomendaciones: servicio Go que combine semillas (favoritos, historial, likes) con recomendaciones/similares de TMDB, resuelva identidad con el pipeline existente (mapeo automático/enriquecimiento) y devuelva solo elementos con destino exacto en la generación publicada. Caché persistente con TTL y claves por usuario/fuente/generación; límite de filas/ítems por petición; degradación a filas actuales si falta TMDB, identidad o presupuesto. Reutilizar los límites/rate gates TMDB existentes.
- «¿Qué te apetece?»: filtros deterministas en Go sobre el catálogo activo (tipo, género, duración si TMDB está disponible, idioma/valoración); sin LLM ni servicios nuevos.
- Ficha: ampliar la metadata bajo demanda con `videos`, `recommendations`/`similar` y `next_episode_to_air` (TMDB) en la caché existente; campos aditivos y opcionales en la respuesta. La API filtra recomendaciones similares contra el catálogo autorizado antes de responder enlaces/destinos. No bloquear ficha por TMDB lento/fallido.
- Tráiler y CSP: llevar a OpenSpec la decisión. Recomendación: primera versión con enlace/acción explícita a pestaña externa (sin ampliar CSP); si se aprueba incrustar, usar `youtube-nocookie.com` solo tras clic y ampliar CSP mínimamente (`frame-src`), sin cookies ni carga previa.
- Recordatorios de serie: almacenar relación usuario+serie+clave de episodio/fecha; base para Fase 4.

**UI a modificar**
- `library-home.component.*`: cabecera con acciones, filas renderizadas según preferencias, menú de tarjeta y cierre con clic fuera/`Esc`.
- Nuevo panel/componente `home-edit`, `mood-picker`, `trailer-dialog`, `reactions`.
- `library-detail.component.*`: banda de próximo episodio, bloque de tráiler, reacciones, «Más como esto», acción `Añadir a lista`.
- Respetar la carta editorial y no convertir Inicio en un panel técnico; sin autoplay de tráilers al cargar.

**Criterios de aceptación**
- Ocultar/reordenar filas persiste por cuenta y no rompe la carga de Inicio si una fila no existe en la generación actual.
- `No me interesa` elimina la tarjeta de las recomendaciones y no afecta al catálogo/búsqueda; `Me gusta` y `Ya la vi` se pueden consultar y revertir.
- Toda recomendación o «Más como esto» enlaza a contenido autorizado con destino exacto; nunca inventa disponibilidad ni mezcla fuentes.
- Con TMDB ausente o identidad no resuelta, Inicio/ficha siguen funcionando con los bloques enriquecidos ocultos y sin errores visibles.
- Tráiler solo se carga tras acción explícita; sin peticiones a YouTube/terceros al abrir la ficha.
- El diálogo de ánimo devuelve resultados del catálogo activo y es operable con teclado; `Otra combinación` cambia el resultado.

**OpenSpec**: `add-personalized-discovery-enrichment` — capacidades nuevas `home-personalization` y `title-enrichment` (o deltas coherentes con las specs existentes de catálogo/metadata); modificar `home-discovery-screen`/`catalog-navigation` si aplica y `whole-web-visual-polish` si se toca ficha/Inicio. Incluir decisión CSP/tráiler en design.

---

### Fase 4 · Avisos, recordatorios, PWA y Media Session

**Objetivo**: que lo importante llegue sin ruido y que WalacTV se comporte como una app instalada, con notificaciones opcionales.

**Incluye**
- **PWA**: `manifest.webmanifest`, iconos, colores de marca, `display: standalone`; service worker que cachea solo shell/assets estáticos versionados, nunca `/api/`, cookies, respuestas autenticadas ni medios; pantalla/estado offline; aviso de actualización no intrusivo; no interceptar reproducción ni Range.
- **Media Session**: metadatos de título/episodio/serie y artwork permitido, acciones play/pause/seek; al volver, misma ruta y posición. En ausencia de API, degradación silenciosa.
- **Ajustes → Aplicación**: tarjeta de instalar app (estado instalada/disponible), controles en pantalla de bloqueo, acceso a descargas si Fase 5 aprobada.
- **Centro de Avisos**: campana con contador sin leer en rail/cabecera móvil; página con grupos `Hoy`/`Esta semana`, filtros, marcar todo leído, acción por aviso y preferencias. Avisos de ejemplo: episodio nuevo detectado en catálogo, estreno/próximo episodio, recordatorio de evento.
- **Recordatorios de eventos**: botón `Recordármelo` en Eventos y estado activo; contador de activos; generación de `.ics` por evento; aviso en centro de avisos a la hora configurada.
- **Recordatorios de series/estrenos**: `Recordármelo` en ficha de serie; aviso cuando corresponda (fecha TMDB o episodio nuevo detectado en la sincronización del catálogo), distinguiendo disponibilidad real de fecha anunciada.
- **Ajustes → Avisos**: tipos de aviso (episodios, estrenos, eventos), push en este dispositivo (activar/desactivar), probar aviso, no molestar con horario; explicación de requisitos en iOS (instalar app).
- **Web Push**: fase dentro de esta entrega tras validar PWA y centro de avisos; suscripción por dispositivo, baja al cerrar sesión/desinstalar, payload mínimo sin URLs de proveedor ni títulos sensibles si se desactiva previsualización.

**API, Go y PostgreSQL**
- **Centro de avisos**: tabla `user_notifications` (id, user_id, tipo, título/cuerpo saneados o payload validado, destino interno por `contentKey`/evento, dedupe_key único, leído_en, creado_en, expira_en) con retención y límites; endpoints `GET /api/v1/notifications?cursor=&filter=`, `POST /api/v1/notifications/{id}/read`, `POST /api/v1/notifications/read-all`; cookie+CSRF, propiedad en Go, sin URLs de proveedor.
- **Recordatorios**: tabla `user_reminders` (usuario, tipo serie/evento, clave, datos mínimos de fecha/identificador, estado); endpoints crear/borrar/listar; validación de existencia/autorización del destino (para eventos, cartelera pública + canal en fuente activa; para series, serie del catálogo activo). El `.ics` se genera al vuelo con escape y zona horaria; sin secretos.
- **Preferencias de aviso**: extender preferencias de cuenta o tabla propia: tipos activos, no molestar, ventana; push activado por dispositivo. Validación en Go.
- **Trabajos durables**: scheduler/worker con lock persistente (o patrón outbox) que: (a) al publicar una generación del catálogo detecta episodios nuevos de series seguidas y crea avisos deduplicados; (b) consulta fechas TMDB de series con recordatorio y crea avisos de estreno/próximo episodio sin afirmar disponibilidad; (c) dispara recordatorios de eventos a la hora prevista. No duplicar avisos, no depender de RAM, tolerar reinicio y respetar `API_REPLICAS=1`; límites de frecuencia y backoff.
- **Push**: tabla de suscripciones por usuario/dispositivo con endpoint y claves cifradas en Go (no en claro); VAPID privada solo en entorno del API; envío con reintentos acotados y limpieza de suscripciones caducadas; sin push real en pruebas locales (proveedor simulado).
- **PWA**: archivos estáticos `manifest.webmanifest`, `ngsw`/service worker propio o configuración existente decidida en design; política de caché explícita; versionado/actualización; limpieza de cachés al cerrar sesión; sin `Cache-Control` incorrecto en API.

**UI a modificar**
- Nuevo `notifications-center` y campana en shell (rail/topbar móvil).
- `library-events.component.*`: botón/estado de recordatorio y `.ics`; contador.
- `library-settings.component.*`: nuevas secciones `Avisos` y `Aplicación`; enlace a descargas si existe.
- Reproductor: metadatos de Media Session (sin cambio visual salvo iconos/estado de sistema).
- Manifest/iconos locales.

**Criterios de aceptación**
- PWA instalable en navegadores compatibles; sin conexión abre el shell y muestra estado claro; nunca cachea `/api/` ni medios; logout limpia lo necesario.
- Media Session actualiza título/artwork permitido y acciones; no rompe reproducción si el navegador no la soporta.
- Marcar/leer avisos y recordatorios persiste tras recarga; un usuario no puede leer/alterar avisos ajenos.
- Un aviso no se duplica tras reinicio/reintento; `.ics` es válido y no contiene secretos; no se promete disponibilidad futura del proveedor.
- Con push desactivado no hay peticiones de permiso al cargar; activar solo por acción explícita; iOS muestra la explicación de instalación.
- Pruebas deterministas con proveedores simulados; no se requiere servicio externo de push en local.

**OpenSpec**: `add-reminders-notifications-pwa` — nuevas capacidades `notifications-reminders` e `installable-web-app`; deltas de `sports-events` si existe en ese momento, `vod-player-experience` (Media Session), `local-web-runtime`/`whole-web-visual-polish` por shell y ajustes.

---

### Fase 5 · Descargas offline (exploratoria, con gate)

**Objetivo**: evaluar si merece la pena guardar títulos para ver sin conexión sin comprometer seguridad, límites del proveedor ni experiencia.

**Mockup**: `Descargas offline` y acción `Descargar` en ficha de película. Aclaración: el botón de descarga **no se implementa** hasta que el gate se apruebe; puede quedar oculto en producción aunque el prototipo lo enseñe como vista previa.

**Preguntas a responder antes de implementar**
- Límites de conexiones/descargas y condiciones del proveedor; ¿permiten descargar o solo streaming?
- Almacenamiento del navegador/PWA (cuotas, persistencia, expulsión), formatos compatibles y tamaño.
- Protección local: cifrado o no, expiración, borrado al cerrar sesión, vínculo al dispositivo; no guardar tokens/URLs de proveedor en el contenido descargado.
- Alternativa simple: botón «Guardar archivo» para VOD puntual sin offline dentro de la app; ¿es suficiente?
- No implementar `Smart Downloads` ni cuota automática en el primer intento.

**Criterios de salida del gate**: decisión documentada (implementar / posponer / descartar) con alcance, riesgos y coste; si se implementa, cambio OpenSpec propio con migración/advertencias de seguridad y pruebas locales con proveedor simulado.

## 5. Fundamentos técnicos transversales

### 5.1 Preferencias de cuenta
- Extender la persistencia por usuario existente sin romper `account/preferences`; validar todos los valores en Go con defaults seguros y guardar solo lo mínimo. Las preferencias son datos personales, no secretos; no incluir credenciales ni URLs.
- El cliente puede cachear preferencias para respuesta instantánea, pero la fuente de verdad es el servidor; no usar `localStorage` para permisos o decisiones de sincronización.

### 5.2 Rendimiento y datos
- No recorrer catálogos globales en requests interactivos. Listas, historial, filtros y recomendaciones usan consultas paginadas/indexadas y cachés existentes.
- TMDB: añadir campos solo cuando se abren fichas o se refrescan filas; respetar rate limit/backoff/singleflight existentes; no pedir TMDB para todo el catálogo ni bloquear reproducción.
- La identidad TMDB puede faltar; todo bloque enriquecido es opcional y debe desaparecer limpiamente.
- Evitar N+1 en historial/listas/avisos; reutilizar índices de `progress` y `library_item_state` y añadir solo los nuevos necesarios.

### 5.3 Seguridad y privacidad
- CSRF + origen exacto en toda mutación; autorización y pertenencia en Go; nunca confiar en IDs del cliente.
- Respuestas y URLs internas saneadas: sin `serverUrl`, credenciales, URLs firmadas del proveedor, tokens ni identificadores de sesión en paths/notificaciones/logs.
- Service worker: solo assets estáticos; no interceptar `/api/` ni medios; versión explícita y limpieza segura.
- Push: claves privadas/VAPID y claves de suscripción fuera de Git, logs y respuestas; cifrado en reposo; payload mínimo y sin secretos.
- `.ics`: escape de texto y zona horaria; sin URLs privadas del proveedor.
- Tráiler: no añadir terceros por defecto; si se incrusta YouTube, hacerlo con consentimiento/click, dominio `youtube-nocookie.com` y CSP mínima.

### 5.4 Trakt y biblioteca
- Las acciones locales nuevas (`Me gusta`, `No me interesa`, `Ya la vi` como señal de descubrimiento, listas) no modifican historial de Trakt inadvertidamente.
- Las acciones que sí correspondan a visto/no visto siguen el flujo existente de confirmación, cola durable y estado visible.
- No romper `personal-viewing-library`, `trakt-progress-sync`, deep links ni filtros recuperables.

### 5.5 Accesibilidad y diseño
- Mantener `DESIGN.md`: coral para acción/selección, menta para estado correcto/directo, Instrument Serif/Sans/DM Mono, filetes antes que tarjetas anidadas.
- 44 px en controles principales, foco visible `#FFD5A8`, etiquetas accesibles en botones de icono, `aria-pressed`/`role="switch"`, diálogos con foco atrapado y retorno al disparador, `Esc` cierra.
- `prefers-reduced-motion` desactiva animaciones; sin scroll horizontal del documento a 320/390/768/1440; hojas inferiores con `safe-area`.
- Los mockups son la referencia visual; los estados de carga/error/vacío reales se diseñan con el mismo vocabulario (no mostrar datos de ejemplo en producción).

## 6. Secuencia de entrega y verificación

1. **Revisión de mockups** (este paso): usuario recorre `prototypes/walactv-next-features/`, pide ajustes de composición/copy.
2. **Aprobar Fase 1** → crear OpenSpec `add-playback-preferences` → implementar con migración aditiva → probar local con proveedor simulado → actualizar `docs/api-contract.md` y `docs/local-verification.md` → archivar ese cambio.
3. Repetir por fases 2, 3 y 4. Cada fase actualiza contrato/documentación y añade pruebas. No iniciar Fase 5 sin gate explícito.
4. No hacer push, despliegue, migración productiva ni activar `VOD_TRANSCODING_ENABLED`/servicios externos sin autorización y destino verificado.

**Verificación por fase**
- `go test ./...` en `apps/api` con pruebas deterministas; sin credenciales reales.
- Build/web tests de Angular; comprobar 320/390/768/1440 y `prefers-reduced-motion`.
- Compose local con base independiente y migraciones aplicadas; nunca bases de producción.
- Revisar CSP/headers, service worker, cookies/CSRF y redacción de errores.
- Confirmar que no aparecen secretos, URLs privadas ni tokens en respuestas, logs, notificaciones, `.ics`, cachés del prototipo o Git.

## 7. Riesgos y mitigaciones

| Riesgo | Fase | Mitigación |
|---|---|---|
| El autoplay choca con la spec vigente de elección explícita / lease | 1 | Preferencia opt-in, por defecto off; actualizar spec con escenarios de cierre y cancelación; respetar lease |
| Pistas de audio/subtítulos no disponibles según archivo/navegador | 1 | Aplicar preferencia solo si la pista existe; conservar panel actual; probar con HLS/MKV/transcode |
| Historial o listas duplican o divergen de favoritos/progreso | 2 | Reutilizar `contentKey`/estado existente; reglas de resolución exacta; pruebas de idempotencia y pertenencia |
| «Quitar del historial» borra Trakt sin querer | 2 | Definir como ocultación local; cualquier borrado remoto sigue confirmación explícita existente |
| Cobertura TMDB insuficiente para recomendaciones/tráiler/fecha | 3 | Degradación limpia; ocultar bloque si no hay identidad; no inventar disponibilidad; caché/backoff |
| Recomendaciones vacías o repetitivas / lentas | 3 | Filas limitadas, TTL, caché por usuario/generación, semillas híbridas, fallback a filas actuales |
| Tráiler amplía CSP o añade terceros | 3 | Decisión en OpenSpec; recomendación de apertura externa o iframe solo tras clic con `youtube-nocookie` |
| Avisos duplicados o perdidos tras reinicio | 4 | Outbox/tabla durable con dedupe key y locks; pruebas de reinicio/reintento |
| Web Push con permisos/iOS y claves sensibles | 4 | Activación explícita; explicación iOS; claves cifradas/entorno; pruebas sin push real |
| Service worker cachea API/medios privados | 4 | Allowlist de assets estáticos; pruebas de que `/api/` y media no entran en caché; logout limpia |
| Descargas rompen límites del proveedor o seguridad | 5 | Gate de decisión; no implementar sin validar condiciones, cuota y cifrado/localización |

## 8. Decisiones abiertas para el usuario

- Confirmar si «Quitar del historial» debe ser **ocultar solo en WalacTV** (recomendado) o incluir una acción separada para quitar de Trakt con confirmación.
- Confirmar tráiler: **abrir en pestaña externa** (sin cambiar CSP, recomendado para la primera versión) o **incrustar YouTube solo tras clic** (requiere ampliar CSP).
- Confirmar si «Ya la vi» es solo señal de recomendación (recomendado en este plan) o debe marcar la biblioteca/Trakt como vista (flujo existente con confirmación).
- Confirmar si las listas se quedan en el alcance de Fase 2 y si hace falta compartirlas en el futuro (no está previsto; serían privadas por cuenta).
- La Fase 5 (descargas offline) queda condicionada a un gate posterior; no se implementa en el primer ciclo.
