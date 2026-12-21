# Proposal

## Why

El catálogo debe servir para buscar y recorrer películas o series, mientras que el descubrimiento merece una portada propia. Una pantalla Inicio reúne el progreso pendiente y las recomendaciones para decidir qué ver sin mezclarlo con filtros y paginación.

## What Changes

- Añadir Inicio como pantalla de entrada con una fila «Seguir viendo» y recomendaciones de películas y series populares.
- Mostrar filas de Netflix, HBO/Max y tendencias solo cuando esas categorías existan en la fuente IPTV.
- Mantener Películas y Series como catálogos de búsqueda y filtros, sin filas promocionales ni progreso al final de los resultados.
- Conservar la ruta de vuelta a Inicio o al catálogo de origen después de abrir una ficha o reproducir.

## Capabilities

### New Capabilities

- `home-discovery`: portada personalizada con progreso y recomendaciones verificables.

### Modified Capabilities

Ninguna. El repositorio no tiene especificaciones principales sincronizadas todavía.

## Impact

Interfaz Angular de navegación y biblioteca, estado de ruta y uso de endpoints existentes de progreso, Cinemeta y categorías IPTV. No requiere cambios de API, esquema PostgreSQL ni variables de entorno.
