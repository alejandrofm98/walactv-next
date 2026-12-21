# Spec Delta

## Purpose

Ofrece una portada personalizada para retomar reproducciones y descubrir películas y series disponibles en la fuente IPTV, separando ese descubrimiento de los catálogos de búsqueda.

## ADDED Requirements

### Requirement: Inicio como portada

La aplicación SHALL mostrar Inicio como destino autenticado cuando no haya un contexto de navegación válido que restaurar.

#### Scenario: Entrada sin contexto previo
- **WHEN** una persona autenticada abre la raíz de la aplicación sin un contexto de catálogo válido
- **THEN** ve la pantalla Inicio con sus secciones de progreso y recomendaciones

#### Scenario: Fuente IPTV aún no conectada
- **WHEN** la persona abre Inicio sin una fuente disponible
- **THEN** ve el formulario para conectar su cuenta IPTV y no una portada vacía

### Requirement: Pieza destacada de Inicio

Inicio SHALL mostrar una pieza destacada basada en un título disponible de sus recomendaciones, con identidad visual de WalacTV, título legible y una acción explícita para abrir su ficha.

#### Scenario: Hay recomendaciones disponibles
- **WHEN** al menos una fila de recomendaciones contiene títulos disponibles
- **THEN** Inicio destaca uno de esos títulos antes de las estanterías y permite abrir su ficha conservando Inicio como origen
- **AND** muestra sinopsis en español solo cuando los metadatos existentes la proporcionan

#### Scenario: La pieza destacada no tiene panorámica
- **WHEN** el título destacado no dispone de imagen panorámica o esta no se puede cargar
- **THEN** la portada mantiene el título y sus acciones legibles con un cartel en su proporción o un respaldo sin imagen
- **AND** la falta de metadatos o imagen no retrasa ni bloquea las estanterías disponibles

### Requirement: Continuar viendo en Inicio

Inicio SHALL mostrar las reproducciones locales pendientes en una sección «Seguir viendo» que permita continuar desde el progreso guardado.

#### Scenario: Existen reproducciones pendientes
- **WHEN** la biblioteca contiene progreso de películas o episodios
- **THEN** Inicio muestra «Seguir viendo» antes de las estanterías de descubrimiento con el título, la posición o tiempo restante y una barra de progreso acotada entre 0 y 100
- **AND** permite volver a localizar cada elemento en el catálogo para reanudarlo aunque no tenga imagen

#### Scenario: No existe progreso
- **WHEN** la biblioteca no contiene reproducciones pendientes
- **THEN** Inicio omite la sección «Seguir viendo»

### Requirement: Recomendaciones en Inicio

Inicio SHALL reunir filas separadas de películas populares y series populares disponibles en IPTV, y filas del proveedor solo con categorías existentes.

#### Scenario: Populares disponibles
- **WHEN** Cinemeta devuelve títulos populares identificados que están disponibles en la fuente IPTV
- **THEN** Inicio muestra filas distintas de películas populares y series populares

#### Scenario: Categoría del proveedor disponible
- **WHEN** la fuente IPTV contiene una categoría Netflix, HBO/Max o tendencias con títulos reproducibles
- **THEN** Inicio muestra la fila correspondiente y cada elemento abre su ficha

#### Scenario: Recomendación sin disponibilidad
- **WHEN** no hay títulos populares disponibles o no existe una categoría del proveedor coincidente
- **THEN** Inicio omite la fila vacía o no verificable

#### Scenario: Recorrer una estantería
- **WHEN** la persona recorre una fila de recomendaciones con teclado o un gesto táctil
- **THEN** puede alcanzar y abrir todos sus títulos sin desplazar horizontalmente el documento
- **AND** cada cartel mantiene su proporción y muestra el título una sola vez bajo la imagen, sin etiquetas MKV/MP4

### Requirement: Estados de carga y recuperación de Inicio

Inicio SHALL distinguir carga, fallo de recomendaciones y respuesta correcta sin coincidencias, manteniendo accesibles el progreso y las filas que sí se hayan podido cargar.

#### Scenario: Carga inicial
- **WHEN** se están solicitando las recomendaciones iniciales
- **THEN** la portada reserva su espacio con un estado de carga reconocible y no anuncia que el catálogo está vacío

#### Scenario: Fallo parcial
- **WHEN** una solicitud de recomendaciones falla y otras proporcionan títulos
- **THEN** Inicio conserva las filas disponibles y «Seguir viendo» sin sustituir toda la portada por un error

#### Scenario: No se pueden cargar recomendaciones
- **WHEN** una o más solicitudes de recomendaciones fallan y no queda ninguna fila disponible
- **THEN** Inicio explica que no se pudieron cargar y ofrece «Reintentar» y acceso a Películas y Series
- **AND** reintentar repite la carga de recomendaciones sin iniciar una actualización o mapeo manual del proveedor

#### Scenario: Respuesta correcta sin coincidencias
- **WHEN** las recomendaciones se cargan correctamente y no contienen títulos disponibles
- **THEN** Inicio comunica que aún no hay recomendaciones disponibles y ofrece acceso a Películas y Series

### Requirement: Portada adaptable y accesible

Inicio SHALL mantener legibles su pieza destacada, progreso, estanterías y acciones a 320, 390, 768 y 1440 píxeles de ancho y con zoom al 200 %.

#### Scenario: Uso en móvil o con zoom
- **WHEN** Inicio se presenta en una pantalla estrecha o con zoom al 200 %
- **THEN** la pieza destacada adapta su composición, los títulos y acciones siguen siendo alcanzables y no hay desbordamiento horizontal del documento
- **AND** los controles táctiles tienen al menos 44 píxeles y la navegación por teclado muestra el foco sin depender de hover

#### Scenario: Movimiento reducido
- **WHEN** la persona tiene activada la preferencia de movimiento reducido
- **THEN** Inicio elimina las animaciones no esenciales y no reproduce avances ni cambia automáticamente el título destacado

### Requirement: Catálogo enfocado en búsqueda

Las pantallas de Películas y Series SHALL mantener la búsqueda, filtros y resultados paginados sin insertar las filas de Inicio ni una sección de progreso al final.

#### Scenario: Explorar películas o series
- **WHEN** una persona abre Películas o Series
- **THEN** puede buscar y filtrar el catálogo desde el inicio de la pantalla

### Requirement: Regreso al origen de navegación

La aplicación SHALL conservar si una ficha se abrió desde Inicio o desde un catálogo, y SHALL restaurar ese origen al volver de la ficha o la reproducción.

#### Scenario: Abrir recomendación desde Inicio
- **WHEN** una persona abre una recomendación y vuelve desde su ficha o reproducción
- **THEN** regresa a Inicio

#### Scenario: Abrir resultado desde el catálogo
- **WHEN** una persona abre un resultado de Películas o Series y vuelve desde su ficha
- **THEN** regresa al mismo catálogo con sus filtros y página restaurados
