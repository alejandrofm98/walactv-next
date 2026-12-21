# Spec Delta

## MODIFIED Requirements

### Requirement: Filtros móviles compactos y accesibles
El catálogo SHALL presentar búsqueda y filtros a 320–390 px CSS sin desbordamiento horizontal, recortes ni dependencia de hover. Los controles secundarios podrán agruparse en un panel accesible con indicación de filtros activos y acción de limpiar. Idioma y Categoría SHALL seguir alcanzables al pasar entre móvil, tablet y escritorio, aunque el panel estuviera cerrado.

#### Scenario: Catálogo móvil con filtros
- **WHEN** se consulta el catálogo a 320, 375 y 390 px CSS con idioma y categoría activos
- **THEN** búsqueda, filtros activos, limpiar y primer resultado se pueden alcanzar sin una pila de controles que ocupe toda la primera pantalla de 740 px de alto
- **AND** teclado y lector de pantalla pueden abrir, usar y cerrar cualquier panel de filtros

#### Scenario: Filtros cerrados al ampliar la ventana
- **WHEN** un panel de filtros está cerrado y la ventana pasa a 768 o 1440 px
- **THEN** sus controles están visibles y operables o existe un control visible y accesible para abrirlos
- **AND** no queda contenido cerrado con su único summary oculto

## ADDED Requirements

### Requirement: Fichas compactas orientadas a reproducción
La ficha SHALL priorizar título, acción principal y, en series, temporada y episodios. Sinopsis extensa, versiones y datos secundarios SHALL poder desplegarse sin dominar la primera pantalla móvil. SHALL conservar cierre fijo, Escape, foco y una sola zona de scroll vertical.

#### Scenario: Serie con título largo en 320 px
- **WHEN** se abre una serie con varias versiones y episodios
- **THEN** el título tiene una columna legible y temporada/episodios se alcanzan antes de largas explicaciones técnicas
- **AND** la selección de versión sigue visible mediante un resumen útil y controles de al menos 44 px

### Requirement: Estados técnicos y utilidades organizados
Cuenta SHALL organizar preferencias, integraciones, fuente y administración; la biblioteca SHALL mostrar únicamente estados técnicos accionables que afecten al uso actual. Las categorías del proveedor SHALL identificarse como tales y Ace Stream SHALL ofrecerse como herramienta útil en lugar de un catálogo de ejemplo en la navegación principal.

#### Scenario: Catálogo disponible e integración degradada
- **WHEN** el catálogo guardado está disponible pero falla una actualización o integración
- **THEN** se conservan resultados y se muestra un aviso compacto con una acción útil
- **AND** los detalles de mantenimiento están disponibles en Cuenta sin desplazar innecesariamente los primeros resultados

#### Scenario: Categorías de plataforma y Ace Stream
- **WHEN** Inicio presenta una categoría llamada Netflix o HBO y solo existe un canal Ace Stream de ejemplo
- **THEN** el rótulo indica que la categoría procede de la lista del proveedor y el ejemplo no aparece como catálogo principal utilizable
