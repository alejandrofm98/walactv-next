# whole-web-visual-polish Specification

## ADDED Requirements

### Requirement: Las tarjetas de progreso comunican el avance y su acción
Inicio MUST mostrar las obras en curso en tarjetas legibles con imagen o fallback local, progreso y una acción veraz. MUST conservar el origen y los valores actuales del progreso de Trakt o local. La acción MUST describir la búsqueda existente en el catálogo.

#### Scenario: Trakt está conectado
- **WHEN** Inicio recibe progreso de Trakt
- **THEN** las tarjetas muestran los títulos y valores recibidos
- **AND** no indican que el clic inicia la reproducción si abre la búsqueda del catálogo

#### Scenario: No existe una coincidencia de imagen local
- **WHEN** no hay un elemento coincidente en el catálogo o las recomendaciones ya cargadas
- **THEN** la tarjeta usa una alternativa local según el tipo
- **AND** mostrarla no genera llamadas adicionales de metadatos o catálogo por elemento

#### Scenario: El progreso corresponde a un episodio
- **WHEN** aparece un episodio en «Seguir viendo»
- **THEN** el título de la serie y el contexto del episodio se leen sin repetir el mismo título
- **AND** la barra refleja la duración disponible o el porcentaje de Trakt

### Requirement: La portada destacada precede al progreso
Cuando Inicio muestra una portada destacada y también hay progreso, la portada MUST aparecer antes de «Seguir viendo». Si no hay portada destacada, el progreso MUST aparecer inmediatamente después de la cabecera de Inicio.

#### Scenario: Hay una portada disponible
- **WHEN** existe una obra destacada
- **THEN** Inicio presenta la portada antes de la sección de progreso

#### Scenario: No hay una portada disponible
- **WHEN** no existe una obra destacada y hay progreso
- **THEN** «Seguir viendo» aparece inmediatamente después de la cabecera de Inicio

### Requirement: Las superficies existentes comparten un sistema visual coherente
La aplicación MUST usar un tratamiento WalacTV común para navegación, iconos, botones, campos, tarjetas de cartel/canal, tipografía, superficies, foco, mensajes y espaciado adaptable en acceso, conexión de fuente, Inicio, directo, catálogos, fichas, lista, cuenta y reproductor. MUST conservar las funciones y distinguir imágenes de canal en directo de carteles de películas/series.

#### Scenario: Pantalla móvil estrecha
- **WHEN** el usuario recorre la web a 320–390 px CSS
- **THEN** puede usar títulos, acciones principales, campos y diálogos
- **AND** el documento no tiene desbordamiento horizontal
- **AND** ninguna acción depende del hover

#### Scenario: Navegación con teclado
- **WHEN** el usuario recorre navegación, tarjetas, formularios, diálogos y reproductor con Tab
- **THEN** el foco permanece visible y las etiquetas describen las acciones

#### Scenario: Movimiento reducido
- **WHEN** el sistema operativo solicita reducir movimiento
- **THEN** se eliminan o minimizan las transiciones y movimientos de imagen no esenciales

#### Scenario: Falta contenido o imagen
- **WHEN** los datos o el arte no están disponibles
- **THEN** la superficie conserva el sistema visual y una acción de recuperación comprensible
