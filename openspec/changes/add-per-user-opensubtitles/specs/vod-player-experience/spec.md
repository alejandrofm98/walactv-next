## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Carga automática y reutilización por episodio
El reproductor SHALL intentar cargar automáticamente un subtítulo de OpenSubtitles para películas y episodios cuando el usuario tenga cuenta conectada, el idioma preferido no sea Desactivados y no haya otro subtítulo seleccionado; SHALL reutilizar el mismo subtítulo por usuario, identidad de película/episodio e idioma entre versiones o pistas de audio del mismo capítulo.

#### Scenario: Episodio sin subtítulo seleccionado
- **WHEN** empieza un episodio o película con OpenSubtitles conectado y sin subtítulo activo
- **THEN** el reproductor solicita la carga automática y muestra el subtítulo elegido sin pulsar «Buscar subtítulos»

#### Scenario: Otra versión o pista de audio del mismo capítulo
- **WHEN** se abre otra versión del mismo episodio o cambia la pista de audio dentro de la misma identidad
- **THEN** se reutiliza el subtítulo en caché acotada de esa identidad e idioma sin nueva búsqueda ni descarga, conservando la superposición al cambiar de audio
