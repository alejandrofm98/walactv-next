# Spec Delta

## ADDED Requirements

### Requirement: Biblioteca y exploración con alcance explícito
Películas y Series SHALL abrir la biblioteca local completa como modo predeterminado. Explorar SHALL identificar el descubrimiento Cinemeta como modo diferente. Escribir, borrar o confirmar una búsqueda SHALL conservar el modo elegido, los filtros y su alcance visible.

#### Scenario: Buscar y limpiar en Biblioteca
- **WHEN** se busca un título y se borra la consulta en Biblioteca
- **THEN** ambas consultas usan el catálogo local y nunca cambian silenciosamente a Cinemeta
- **AND** las entradas pendientes de identificar siguen disponibles y reproducibles

#### Scenario: Cinemeta no disponible
- **WHEN** Explorar falla por timeout, 429 o indisponibilidad externa
- **THEN** se indica qué servicio no pudo actualizarse y se ofrece Ver mi biblioteca conservando tipo, idioma y categoría aplicables
- **AND** el catálogo local se puede consultar sin depender de la recuperación de Cinemeta

### Requirement: Búsqueda normalizada y ordenada por relevancia
La búsqueda local SHALL considerar títulos de proveedor, localizados y originales verificados sin distinguir mayúsculas, acentos ni puntuación equivalente. SHALL ordenar coincidencias de título completo antes de prefijos y subcadenas, con orden estable y paginación acotada, sin usar semejanza textual como prueba de identidad.

#### Scenario: Alias y acentos
- **WHEN** una obra tiene títulos localizado y original verificados o una consulta difiere en acentos y signos
- **THEN** cualquiera de esos títulos permite encontrar sus versiones confirmadas en la fuente autorizada
- **AND** un remake o título parecido sin identidad común no se fusiona

#### Scenario: Buscar un canal corto
- **WHEN** se busca LA 1 y existen coincidencias exactas y títulos que solo contienen esas letras dentro de otras palabras
- **THEN** los canales cuyo nombre coincide aparecen antes que las subcadenas incidentales

### Requirement: Navegación de directo centrada en canales
Directo SHALL ofrecer una lista compacta de canales con acceso a favoritos, recientes, grupos y búsqueda. El reproductor SHALL permitir cambiar a otro canal autorizado desde una lista opcional y consultar su guía disponible conservando el contexto de retorno.

#### Scenario: Elegir otro canal desde el reproductor
- **WHEN** se abre la lista de canales y se elige otro resultado
- **THEN** se aplica el cierre seguro antes de abrirlo, se actualizan título y guía, y volver recupera el catálogo filtrado
- **AND** ninguna guía o dato reciente se presenta como programación o identidad inventada

#### Scenario: Historial privado de canales
- **WHEN** se consultan recientes tras cambiar de cuenta o fuente
- **THEN** solo se muestran canales resolubles de la cuenta y fuente actuales con historial acotado
- **AND** el historial no guarda credenciales ni URLs de medios
