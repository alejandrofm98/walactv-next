# Spec Delta

## ADDED Requirements

### Requirement: Selección de canales dentro del reproductor
El reproductor de directo SHALL ofrecer cambiar canal mediante un control sobre el vídeo y un panel acotado integrado, sin una fila de cambio debajo del reproductor. El panel SHALL mostrar canal vigente, búsqueda y resultados seleccionables; SHALL cerrarse con una acción visible o Escape y preservar controles de vídeo y navegación en móvil y pantalla completa.

#### Scenario: Abrir canales y seleccionar otro
- **WHEN** se abre el panel y se elige otro canal autorizado
- **THEN** se detienen los medios anteriores y se obtiene autorización de la nueva reproducción antes de cargarla
- **AND** título, selección y programación corresponden únicamente al canal vigente

#### Scenario: Uso con teclado y móvil
- **WHEN** se abre o cierra el panel mediante teclado o tacto
- **THEN** sus controles son alcanzables, el foco regresa al control de apertura y no aparece desplazamiento horizontal del documento
