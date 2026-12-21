# Spec Delta

## ADDED Requirements

### Requirement: Secciones y filtros recuperables por URL
La biblioteca SHALL representar en URLs internas la sección y los filtros aplicados de búsqueda, idioma, categoría y modo de catálogo. Recarga, marcadores, login y navegación Atrás/Adelante SHALL recuperar ese contexto validado sin depender de tarjetas o historial en memoria.

#### Scenario: Abrir un enlace de catálogo
- **WHEN** una persona autorizada abre una URL válida de catálogo con filtros
- **THEN** se recuperan sección y filtros y se consulta solo su fuente autorizada
- **AND** una referencia de origen distinta no se aplica silenciosamente a otra fuente

#### Scenario: Parámetros inválidos y cursores efímeros
- **WHEN** una URL contiene parámetros duplicados o inválidos, o no puede recuperar una página de descubrimiento efímera
- **THEN** se normaliza de forma segura y se explica cualquier reinicio de paginación conservando los filtros válidos
- **AND** nunca se incluyen credenciales, tokens de sesión ni cursores privados en la URL

### Requirement: Historial de navegación predecible
Los cambios de sección y filtros confirmados SHALL poder recorrerse con Atrás/Adelante conservando selección y foco. La escritura de una búsqueda SHALL evitar crear una entrada de historial por cada pulsación.

#### Scenario: Ficha y regreso al catálogo compartible
- **WHEN** se abre una ficha o reproducción desde un catálogo filtrado y se vuelve
- **THEN** se recupera la URL, los filtros y la página recuperable del catálogo con foco útil
