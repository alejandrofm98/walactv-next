# Spec Delta

## ADDED Requirements

### Requirement: Inicio personalizable con feedback
El sistema SHALL guardar orden/visibilidad de filas de Inicio y feedback explícito por contenido; `No me interesa` SHALL ocultar la tarjeta de recomendaciones sin afectar búsqueda ni historial de Trakt.

#### Scenario: Personalizar y descartar
- **WHEN** el usuario reordena u oculta una fila o marca «No me interesa»
- **THEN** la decisión persiste en su cuenta y se refleja al volver a Inicio
- **AND** las demás cuentas no se ven afectadas

### Requirement: Ficha con metadatos ampliados
La ficha SHALL mostrar tráiler, próximo episodio y sugerencias solo cuando TMDB los aporte, sin bloquear la reproducción ni inventar disponibilidad.

#### Scenario: TMDB sin datos
- **WHEN** la identidad TMDB no tiene tráiler, próximo episodio o sugerencias
- **THEN** esos bloques no se muestran y la ficha y reproducción siguen disponibles
