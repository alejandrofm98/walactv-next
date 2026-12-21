## ADDED Requirements

### Requirement: Superficie VOD cómoda y adaptable
El reproductor VOD SHALL superponer los controles dentro del vídeo, con fondo legible, sin filas debajo ni desbordamiento a 320 px o en orientación horizontal baja. SHALL mantenerlos visibles al pausar, enfocar o abrir un menú, y recuperarlos por interacción. Las pistas SHALL abrirse en un panel acotado a la superficie.

#### Scenario: Uso de controles en móvil y escritorio
- **WHEN** se reproduce una película o episodio, se pausa o se entra en pantalla completa
- **THEN** se pueden operar controles de al menos 44 px, buscar cuando hay duración válida y regresar sin ocultar errores ni la oferta explícita de siguiente episodio
- **AND** progreso, reproducción, volumen, pistas y fullscreen permanecen dentro del vídeo también durante conversión y pantalla completa
