# Spec Delta

## ADDED Requirements

### Requirement: Avisos y recordatorios privados
El sistema SHALL guardar recordatorios de series/eventos y avisos por usuario, con validación y límites; los avisos de recordatorio SHALL deduplicarse y poder marcarse leídos.

#### Scenario: Guardar recordatorio y leer avisos
- **WHEN** el usuario guarda un recordatorio y después marca los avisos como leídos
- **THEN** el recordatorio y el aviso persisten solo en su cuenta y el contador de no leídos llega a cero

### Requirement: PWA y Media Session sin filtrar privacidad
El service worker SHALL cachear solo shell/assets del mismo origen y nunca `/api/`, medios ni respuestas autenticadas; Media Session SHALL actualizar metadatos y limpiarse al salir.

#### Scenario: Navegación sin conexión y salida del reproductor
- **WHEN** falla la red en una navegación o se sale del reproductor
- **THEN** el shell puede servirse desde caché sin medios privados y la sesión de medios queda limpia
