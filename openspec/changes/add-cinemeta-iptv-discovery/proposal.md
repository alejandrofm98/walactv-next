# Proposal

## Why

Las categorías IPTV dependen del proveedor y dificultan descubrir películas y series. El cruce Cinemeta implementado solo admite IMDb ya importado, pero el catálogo local observado tiene 210.381 películas y 45.620 series sin TMDB, IMDb ni año estructurados: necesita resolver su identidad antes de poder mostrar coincidencias.

## What Changes

- Añadir un modo explícito «Descubrir con Cinemeta» a Películas y Series, con popularidad, género, búsqueda y navegación incremental.
- Resolver progresivamente películas y series IPTV en TMDB y obtener sus IMDb mediante IDs externos, con consentimiento explícito persistido por fuente y tipo antes de enviar títulos/años a TMDB. Basarse en la extracción y flujo del scraper existente sin conectar sus servicios ni bases de datos.
- Resolver episodios IPTV ya cargados por el usuario mediante IDs externos de TMDB (serie TMDB + temporada + capítulo), guardar el IMDb/TMDB por episodio y exponerlo para integraciones futuras. No recorrer automáticamente todas las series del proveedor para descargar episodios.
- Conservar asociaciones privadas por fuente, elemento y huella, progreso, pausa y reanudación; usar trabajo de fondo acotado y reutilización de decisiones para evitar resolver todas las entradas dentro de una petición.
- Intersectar resultados públicos con IMDb estructurado del proveedor o verificado por TMDB, por tipo y propietario; mostrar una tarjeta por obra y permitir elegir sus versiones IPTV de idioma/calidad desde la ficha.
- Combinar género/búsqueda Cinemeta con categoría e idioma aproximado IPTV; comunicar cobertura parcial y ausencia de coincidencias verificadas.
- Mantener detalles localizados TMDB `es-ES` bajo demanda y reproducción IPTV independientes de Cinemeta.
- Mantener coincidencias conservadoras: título normalizado exacto y año cuando existe; sin año, solo un candidato exacto único de una búsqueda completa. Reutilizar resultados verificados para variantes con la misma clave exacta, sin fusionar entradas IPTV ni alias desconocidos. Resultados ambiguos no adquieren identidad automáticamente.
- Compartir un límite global de hasta 35 llamadas TMDB/s, con hasta ocho solicitudes simultáneas y pausa ante 429, entre fichas, películas, series y episodios.
- Excluir cambios en Directos, coincidencias difusas o por primera posición/popularidad, descarga del catálogo global TMDB, nuevos proveedores de streams, migraciones legacy, publicación y despliegue.

## Capabilities

### New Capabilities

- `iptv-cinemeta-discovery`: descubrimiento Cinemeta explícito y paginado, con enriquecimiento TMDB consentido y progresivo para verificar identidad IMDb de la disponibilidad IPTV privada.

### Modified Capabilities

Ninguna especificación principal publicada: `openspec/specs` no contiene capacidades. Este cambio complementa los deltas vigentes de `vod-catalog-navigation`, `catalog-navigation` y `on-demand-spanish-metadata`; amplía la resolución TMDB con el flujo de fondo consentido descrito aquí, manteniendo las fichas bajo demanda.

## Impact

API Go: adaptador Cinemeta, endpoints de enriquecimiento, listado local paginado de versiones y un gestor acotado dentro de la API, reutilizando autorización y decisiones privadas. Angular standalone: consentimiento, progreso, resultados agrupados y selector de versión en la ficha. Migraciones PostgreSQL aditivas 005/006 para resoluciones privadas/trabajos y 007 para índices privados de búsqueda por IMDb, sin modificar versiones ya aplicadas. No se añaden dependencias, secretos, variables, servicios o volúmenes Compose; `TMDB_API_TOKEN` sigue opcional y `API_REPLICAS=1` se conserva. PostgreSQL productiva permanece externa a Compose. La 007 local se aplica tras revisión independiente; publicación y migración productiva son pasos distintos.
