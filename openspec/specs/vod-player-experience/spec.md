# VOD Player Experience Specification

## Purpose

Mantener el control del reproductor durante fallos de red y preservar la última posición observada sin bloquear navegación ni liberar incorrectamente el lease.

## Requirements

### Requirement: Salida independiente de la red
El reproductor SHALL capturar el progreso y detener vídeo, audio y carga de medios inmediatamente al salir. La navegación SHALL completarse aunque guardados, scrobble, cierre remoto o cancelación de conversión no respondan; la limpieza remota tendrá tiempo y reintentos acotados.

#### Scenario: Servicios de control bloqueados
- **WHEN** el usuario sale mientras progreso, Trakt y cierre remoto no responden
- **THEN** los medios se detienen y el destino se muestra en un máximo de un segundo en el fixture local
- **AND** ningún resultado tardío modifica un playback posterior
- **AND** una apertura nueva sigue respetando el lease validado por servidor

### Requirement: Orden temporal de guardados
El reproductor SHALL enviar guardados periódicos y finales en el orden de observación de un mismo playback, sin solicitudes superpuestas de progreso. SHALL permitir buscar hacia atrás y conservar el último estado observado, sin elegir la posición máxima como sustituto del orden.

#### Scenario: Guardado lento seguido de salida
- **WHEN** una escritura periódica tarda y luego se observa una posición nueva al salir
- **THEN** la escritura final se procesa después de la anterior y conserva la nueva posición

#### Scenario: Búsqueda hacia atrás
- **WHEN** el usuario retrocede y sale
- **THEN** la reanudación usa la posición posterior al retroceso y no una posición mayor anterior

### Requirement: Heartbeat recuperable dentro del lease
El reproductor SHALL distinguir fallos temporales de red o 5xx de revocación, autenticación o vencimiento. SHALL reintentar temporalmente con límite y sin llamadas superpuestas mientras el lease confirmado siga válido; una denegación definitiva o vencimiento SHALL detener los medios.

#### Scenario: Interrupción temporal
- **WHEN** un heartbeat falla temporalmente y el siguiente confirma un lease aún vigente
- **THEN** la reproducción continúa sin estado fatal y desaparece el aviso temporal

#### Scenario: Revocación o vencimiento
- **WHEN** el servidor deniega definitivamente la reproducción o vence el lease sin renovación confirmada
- **THEN** se detienen los medios y se ofrece recuperación explícita sin extender autorización en el cliente

### Requirement: Controles acordes al estado de reproducción
Cuando el medio falla definitivamente, el reproductor SHALL ocultar o desactivar los controles de reproducción, volumen, búsqueda y pistas que no puedan actuar. SHALL conservar Volver, Reintentar y la conversión compatible solo cuando corresponda.

#### Scenario: Fallo de archivo
- **WHEN** el archivo no se puede reproducir y el reproductor muestra un error
- **THEN** no presenta controles inoperantes ni búsqueda de pistas del medio fallido
- **AND** mantiene las acciones de recuperación que sí puede ejecutar

### Requirement: Pistas de subtítulos estables durante la conversión
El reproductor SHALL identificar su pista WebVTT generada mediante una etiqueta estable y reconciliarla con la lista de pistas vigente del navegador. Durante una conversión con pistas de origen inspeccionadas, SHALL conservar las opciones y selección de subtítulos del servidor aunque cambie la lista nativa del medio.

#### Scenario: El navegador sustituye el objeto TextTrack
- **WHEN** el navegador actualiza `TextTrackList` mientras se muestran subtítulos de una conversión
- **THEN** la pista generada se reconoce por su etiqueta y no aparece como una pista nativa seleccionable
- **AND** la selección `server:` continúa activa para que se reanude la consulta de cues

### Requirement: Subtítulos embebidos estables en conversión
El reproductor SHALL conservar la sincronía de los cues WebVTT embebidos tras seek, pausa, cambio de audio o reactivación, sin que el reloj del HLS A/V se desplace y sin reconstruir cues visibles en cada sondeo.

#### Scenario: Seek durante subtítulos embebidos
- **WHEN** se busca en una conversión con subtítulo textual seleccionado
- **THEN** los cues quedan alineados con la nueva posición lógica y la pista sintética se reconcilia por etiqueta aunque el navegador cambie la lista de pistas

### Requirement: Subtítulos externos por usuario
El sistema SHALL permitir conectar y desconectar una cuenta de OpenSubtitles por usuario, como Trakt, guardando usuario y contraseña cifrados con AAD de usuario; el servidor SHALL usar solo `OPENSUBTITLES_API_KEY` como clave de aplicación, validar propiedad, límites y hosts oficiales, no persistir archivos de subtítulos ni exponer credenciales, y el reproductor SHALL superponerlos sobre reproducción directa o convertida.

#### Scenario: Cuenta conectada por usuario
- **WHEN** un usuario conecta credenciales válidas de OpenSubtitles en Ajustes → Cuenta
- **THEN** se guardan cifradas solo para su cuenta y las peticiones de búsqueda/descarga usan su token en memoria; otro usuario no las comparte

#### Scenario: Búsqueda sin integración o cuenta
- **WHEN** falta `OPENSUBTITLES_API_KEY` o el usuario no ha conectado su cuenta
- **THEN** la API responde con un error accionable o estado desactivado y la reproducción actual continúa sin cambios

#### Scenario: Subtítulo externo seleccionado
- **WHEN** OpenSubtitles devuelve un SRT/WebVTT válido para el candidato elegido
- **THEN** el reproductor lo muestra en la pista sintética, permite desactivarlo y reactivarlo sin redescargarlo y no abre conexiones adicionales al proveedor IPTV

### Requirement: Carga automática y reutilización por episodio
El reproductor SHALL intentar cargar automáticamente un subtítulo de OpenSubtitles para películas y episodios cuando el usuario tenga cuenta conectada, el idioma preferido no sea Desactivados y no haya otro subtítulo seleccionado; SHALL reutilizar el mismo subtítulo por usuario, identidad de película/episodio e idioma entre versiones o pistas de audio del mismo capítulo.

#### Scenario: Episodio sin subtítulo seleccionado
- **WHEN** empieza un episodio o película con OpenSubtitles conectado y sin subtítulo activo
- **THEN** el reproductor solicita la carga automática y muestra el subtítulo elegido sin pulsar «Buscar subtítulos»

#### Scenario: Otra versión o pista de audio del mismo capítulo
- **WHEN** se abre otra versión del mismo episodio o cambia la pista de audio dentro de la misma identidad
- **THEN** se reutiliza el subtítulo en caché acotada de esa identidad e idioma sin nueva búsqueda ni descarga, conservando la superposición al cambiar de audio

### Requirement: Siguiente episodio con elección explícita
Al terminar un episodio, el reproductor SHALL ofrecer el siguiente episodio autorizado determinable con temporada, número y título disponibles, junto a volver o cancelar. SHALL esperar una acción explícita y preservar las reglas actuales de progreso, cierre de medios y lease antes de abrirlo.

#### Scenario: Siguiente episodio disponible
- **WHEN** termina un episodio y existe un sucesor inequívoco en el catálogo de la misma serie y versión
- **THEN** se muestra una acción para abrirlo sin reproducción automática ni cuenta atrás obligatoria
- **AND** aceptar cierra la reproducción anterior y autoriza una nueva antes de pedir medios

#### Scenario: Cambio de versión o fin de serie
- **WHEN** no existe sucesor seguro, el inventario falla o se necesita cambiar versión o idioma
- **THEN** se ofrece volver a la ficha o elegir explícitamente y no se reproduce otra versión en silencio
