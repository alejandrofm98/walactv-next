# Spec Delta

## ADDED Requirements

### Requirement: Composición inmersiva de películas y episodios
El reproductor VOD SHALL colocar título y regreso en la parte superior del vídeo y línea temporal, reproducción, volumen, pistas y pantalla completa en su borde inferior. Los paneles SHALL quedar acotados dentro del reproductor, accesibles en móvil y pantalla completa. SHALL evitar textos decorativos y conservar carga, error, progreso y recuperación accionables.

#### Scenario: Película o episodio en escritorio y móvil
- **WHEN** se reproduce, pausa, busca una posición o abre pistas
- **THEN** los controles funcionan y permanecen accesibles dentro del vídeo sin filas añadidas debajo
- **AND** salir detiene los medios y conserva la última posición observada con el proveedor elegido
