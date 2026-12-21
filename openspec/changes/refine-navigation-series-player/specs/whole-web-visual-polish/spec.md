## ADDED Requirements

### Requirement: Textos breves orientados al uso
La interfaz SHALL conservar etiquetas, estados, atribuciones e instrucciones útiles y eliminar eslóganes, explicaciones repetidas y prosa técnica que no ayuda a elegir, operar o recuperarse de un fallo.

#### Scenario: Biblioteca y reproducción
- **WHEN** se revisan acceso, navegación, catálogo, ficha, Cuenta y reproductor
- **THEN** los textos identifican contenido, estado o una acción concreta sin párrafos decorativos ni explicaciones duplicadas

### Requirement: Navegación lateral contenida en la ventana
La navegación de escritorio SHALL permanecer accesible al desplazar el contenido y limitar su altura a la ventana. Si no cabe, SHALL permitir desplazar sus enlaces sin recortar las acciones de cuenta.

#### Scenario: Catálogo largo y ventana baja
- **WHEN** se desplaza un catálogo largo a 1440×900 o 1024×600
- **THEN** la navegación permanece dentro de la ventana y todos sus botones y salida de sesión se pueden alcanzar por teclado y puntero

### Requirement: Ficha de series orientada a episodios
La ficha SHALL dar espacio legible a título, temporada, episodios y acciones, conservar selector de versión y estados de error, y mantener el cierre accesible sin desbordamiento horizontal a partir de 320 px.

#### Scenario: Serie extensa en móvil
- **WHEN** se abre una serie con título largo y numerosos episodios a 320 o 390 px
- **THEN** se pueden elegir temporada y episodio, usar sus acciones y cerrar la ficha con controles de al menos 44 px sin listas verticales desplazables anidadas
