# Spec Delta

## ADDED Requirements

### Requirement: Subtítulos embebidos estables en conversión
El reproductor SHALL conservar la sincronía de los cues WebVTT embebidos tras seek, pausa, cambio de audio o reactivación, sin que el reloj del HLS A/V se desplace y sin reconstruir cues visibles en cada sondeo.

#### Scenario: Seek durante subtítulos embebidos
- **WHEN** se busca en una conversión con subtítulo textual seleccionado
- **THEN** los cues quedan alineados con la nueva posición lógica y la pista sintética se reconcilia por etiqueta aunque el navegador cambie la lista de pistas

### Requirement: Subtítulos externos opcionales
El sistema SHALL poder buscar y descargar subtítulos de OpenSubtitles únicamente desde la API cuando la clave esté configurada, validando propiedad, límites y hosts oficiales, sin persistir archivos ni exponer credenciales, y el reproductor SHALL poder superponerlos sobre reproducción directa o convertida.

#### Scenario: Búsqueda sin integración configurada
- **WHEN** el usuario solicita subtítulos externos sin conectar su cuenta de OpenSubtitles
- **THEN** la API responde 503 `SUBTITLES_DISABLED` y la reproducción actual continúa sin cambios

#### Scenario: Subtítulo externo seleccionado
- **WHEN** OpenSubtitles devuelve un SRT/WebVTT válido para el candidato elegido
- **THEN** el reproductor lo muestra en la pista sintética, permite desactivarlo y reactivarlo sin redescargarlo y no abre conexiones adicionales al proveedor IPTV
