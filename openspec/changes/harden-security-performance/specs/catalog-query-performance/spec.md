# Spec Delta

## Purpose

Mantener la consulta y sincronización del catálogo local rápidas y predecibles con catálogos grandes, sin bloquear la generación activa ni transacciones de publicación.

## ADDED Requirements

### Requirement: Consulta unificada con una sola evaluación
La consulta de catálogo unificado SHALL calcular el total y la página a partir de una sola evaluación o materialización del conjunto agrupado, conservando los filtros de tipo, categoría, idioma, género y búsqueda, la agrupación por IMDb verificado, el orden y la paginación existentes. SHALL evitar envolver columnas ya normalizadas con funciones SQL que impidan usar índices; las expresiones sobre títulos de metadata solo podrán mantenerse si su coste es aceptable o están respaldadas por índices medidos. Una página fuera de rango SHALL devolver lista vacía y el total correcto sin una segunda consulta.

#### Scenario: Conteo y página
- **WHEN** se consulta una búsqueda filtrada con resultados y se solicita una página
- **THEN** el total y los elementos de la página corresponden a la misma evaluación del conjunto agrupado
- **AND** los resultados de búsqueda normalizada, agrupación por IMDb y orden son equivalentes a los contratos existentes

#### Scenario: Página vacía
- **WHEN** se solicita una página posterior al último resultado
- **THEN** se devuelve una lista vacía y el total real sin ejecutar de nuevo todo el conjunto

### Requirement: Inserción por lotes y publicación atómica
La sincronización de catálogo SHALL insertar categorías y entradas en lotes acotados y deduplicados, sin una sentencia por fila. La publicación SHALL actualizar la generación activa, la programación y la cola de identidad en una transacción corta; la generación activa anterior SHALL conservarse hasta el commit y su limpieza SHALL ejecutarse después del commit en tareas acotadas y reintentables. Un fallo de sincronización SHALL NOT cambiar la generación activa.

#### Scenario: Sincronización grande
- **WHEN** una fuente entrega un catálogo grande con categorías y entradas válidas
- **THEN** las inserciones se realizan por lotes y el catálogo publicado conserva los mismos datos y recuentos
- **AND** la transacción que publica la nueva generación no contiene el borrado completo de la generación anterior

#### Scenario: Fallo y limpieza
- **WHEN** falla una sincronización o el proceso se interrumpe antes de terminar la limpieza
- **THEN** la generación activa anterior sigue disponible
- **AND** la limpieza pendiente se puede reintentar sin borrar la generación activa ni una generación de sincronización en curso
