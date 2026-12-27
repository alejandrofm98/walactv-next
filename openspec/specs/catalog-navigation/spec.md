# Catalog Navigation Specification

## Purpose

Permitir recuperar el catálogo y sus detalles sin confundir respuestas antiguas, fallos de red y resultados vacíos confirmados.

## Requirements

### Requirement: Cargas ligadas a la selección vigente
El catálogo SHALL impedir que respuestas obsoletas alteren filtros, resultados o carga de la selección actual. Cambiar sección, fuente o idioma SHALL terminar o sustituir la carga anterior sin dejar indicadores ocupados indefinidamente.

#### Scenario: Respuesta de categorías tardía
- **WHEN** se cambia de idioma o sección antes de terminar la consulta anterior de categorías
- **THEN** completar, fallar o cancelar la consulta anterior no sobrescribe la selección actual
- **AND** al finalizar las consultas vigentes se liberan sus indicadores de carga

### Requirement: Fallos de episodios recuperables
La ficha de serie SHALL distinguir carga, resultado vacío y fallo al obtener episodios. SHALL presentar un reintento de episodios que conserve la ficha y temporada solicitada cuando siga disponible.

#### Scenario: Proveedor falla al listar episodios
- **WHEN** la consulta de episodios falla
- **THEN** se muestra el fallo y una acción de reintento en la ficha sin afirmar que no hay episodios
- **AND** el reintento correcto muestra sus episodios y permite abrirlos

### Requirement: Reintento manual de sincronización
La biblioteca SHALL ofrecer al propietario reintentar una sincronización fallida del catálogo sin reconectar ni eliminar la fuente. SHALL conservar el último catálogo publicado y reflejar el estado en curso sin iniciar trabajos simultáneos para la misma cuenta.

#### Scenario: Reintento tras fallo
- **WHEN** el propietario activa reintentar sincronización tras un fallo
- **THEN** se solicita una actualización usando el contrato protegido existente y se muestra su estado
- **AND** el catálogo previamente publicado permanece navegable

#### Scenario: Solicitudes repetidas
- **WHEN** se repite la acción mientras ya existe una sincronización
- **THEN** se reutiliza o comunica el trabajo vigente sin duplicar conexiones al proveedor

### Requirement: Secciones y filtros recuperables por URL
La biblioteca SHALL representar en URLs internas la sección y los filtros aplicados de búsqueda, idioma, categoría y modo de catálogo. Recarga, marcadores, login y navegación Atrás/Adelante SHALL recuperar ese contexto validado sin depender de tarjetas o historial en memoria.

#### Scenario: Abrir un enlace de catálogo
- **WHEN** una persona autorizada abre una URL válida de catálogo con filtros
- **THEN** se recuperan sección y filtros y se consulta solo su fuente autorizada
- **AND** una referencia de origen distinta no se aplica silenciosamente a otra fuente

#### Scenario: Parámetros inválidos y cursores efímeros
- **WHEN** una URL contiene parámetros duplicados o inválidos, o no puede recuperar una página de descubrimiento efímera
- **THEN** se normaliza de forma segura y se explica cualquier reinicio de carga progresiva conservando los filtros válidos
- **AND** nunca se incluyen credenciales, tokens de sesión ni cursores privados en la URL

### Requirement: Carga progresiva por scroll infinito
Directo, Películas y Series SHALL mostrar sus resultados mediante scroll infinito, acumulando páginas de resultados sin controles de paginación numerada. Al acercarse al final de la lista SHALL solicitar la siguiente página o cursor y añadir sus resultados sin reemplazar ni repetir los ya visibles. Los fallos al cargar más SHALL conservar los resultados actuales y ofrecer reintento. El orden local, los filtros y la vuelta desde una ficha SHALL conservar los resultados acumulados de la sesión.

#### Scenario: Avanzar en la lista
- **WHEN** la persona se desplaza hasta el final de una lista de Directo, Películas o Series con más resultados disponibles
- **THEN** se cargan y añaden los siguientes resultados conservando los anteriores y la posición de desplazamiento
- **AND** no se muestra navegación de páginas numeradas

#### Scenario: Fallo al continuar
- **WHEN** falla la petición de la siguiente página o cursor
- **THEN** los resultados ya cargados permanecen visibles y se ofrece reintentar la continuación sin reiniciar los filtros

### Requirement: Historial de navegación predecible
Los cambios de sección y filtros confirmados SHALL poder recorrerse con Atrás/Adelante conservando selección y foco. La escritura de una búsqueda SHALL evitar crear una entrada de historial por cada pulsación.

#### Scenario: Ficha y regreso al catálogo compartible
- **WHEN** se abre una ficha o reproducción desde un catálogo filtrado y se vuelve
- **THEN** se recupera la URL, los filtros y la profundidad cargada del catálogo con foco útil y sin repetir la consulta ya completada
