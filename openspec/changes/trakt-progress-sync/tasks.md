# Tasks

## 1. OAuth y almacenamiento

- [x] 1.1 Añadir migración aditiva para tokens cifrados y autorizaciones de dispositivo; aplicar y verificar el esquema solo en PostgreSQL local (versión 013).
- [x] 1.2 Implementar autorización por dispositivo, polling acotado, cifrado AES-GCM, refresco de token y desconexión; compilar Go y conservar la integración inactiva sin configuración.
- [x] 1.3 Exponer estado y conexión/desconexión autenticados, limitar el acceso a cada usuario y documentar `TRAKT_CLIENT_ID` y `TRAKT_ENCRYPTION_KEY`.

## 2. Scrobble de reproducción

- [x] 2.1 Resolver IDs verificados para películas y episodios al abrir playback; omitir Trakt si no hay IMDb estructurado o resolución TMDB vigente con IDs externos comprobados.
- [x] 2.2 Enviar eventos start, pause y stop desde el reproductor sin bloquear la carga ni el guardado local; compilar Angular y conservar el endpoint de progreso local.

## 3. Integración y revisión

- [x] 3.1 Añadir el apartado de cuenta Trakt con código de autorización, estado y acción de desconexión; compilar Angular y adaptar ajustes a móvil.
- [x] 3.2 Revisar OpenSpec, migración y cambios de configuración; confirmar compatibilidad aditiva y que no se modificaron datos de producción.

## 4. Trakt como fuente canónica mientras esté conectado

- [x] 4.1 Consultar `/sync/playback` cuando exista una cuenta conectada y mapear películas y episodios a la fuente activa con IDs IMDb/TMDB verificados; para episodios exigir serie, temporada y número.
- [x] 4.2 Mantener la tabla local como lectura/escritura solo cuando Trakt esté desconectado; presentar un error remoto sin fallback silencioso cuando la cuenta siga conectada.
- [x] 4.3 Añadir identidad al progreso y al playback para reanudar entre versiones de idioma/calidad; calcular el offset desde el porcentaje si no se conoce la duración.
- [x] 4.4 Actualizar Inicio y reproductor para mostrar el progreso Trakt, retomar el episodio correcto y explicar cuántos registros no se pudieron vincular.
- [x] 4.5 Añadir índices aditivos para consultas por ID TMDB y coordenadas de episodio; documentar que `migrate` los aplica y que el rollback de imagen conserva el esquema.
- [x] 4.6 Compilar API y web, revisar el diff y confirmar que no se llamaron Trakt/IPTV reales ni se modificó producción.
- [x] 4.7 Mostrar en «Seguir viendo» también registros de Trakt que aún no se vinculan al catálogo IPTV; conservar IDs remotos, permitir búsqueda por título y no reanudar por coincidencia aproximada.
