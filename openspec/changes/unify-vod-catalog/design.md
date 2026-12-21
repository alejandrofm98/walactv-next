# Design

## Context

El catálogo IPTV se almacena por fuente y generación. Las resoluciones TMDB son privadas por usuario y fuente, caducan y se validan con una huella de la entrada. Cinemeta pagina un catálogo externo cuya cobertura no coincide con el catálogo local.

## Goals / Non-Goals

**Goals:** una búsqueda paginada, identidades verificadas, variantes, recomendaciones desde Cinemeta/categorías reales del proveedor y acceso a entradas no identificadas con filtros fiables.

**Non-Goals:** inferir coincidencias por similitud del título o compartir credenciales o resoluciones privadas.

## Decisions

Se consultan los índices existentes de catálogo y resoluciones, más un índice trigram para búsqueda por nombre y otro para el acceso ordenado a entradas pendientes. La clave de agrupación incluye tipo e IMDb solo tras validar la huella y caducidad; las entradas sin identidad mantienen una clave individual y los años contradictorios no se fusionan. Los filtros de idioma y categoría se aplican sobre las variantes autorizadas antes de seleccionar el representante. Una cola persistente se rellena con resoluciones existentes y mediante un trigger con las nuevas; los trabajadores guardan metadatos públicos en segundo plano respetando los límites compartidos de TMDB. El acceso a entradas pendientes devuelve páginas sin calcular un total completo.

Las filas populares reutilizan la página actual de Cinemeta; las filas Netflix, HBO/Max y tendencias se derivan solo de categorías IPTV con esos nombres y se ocultan si no existen. El filtro de idioma usa el nombre de idioma, no su código. El crédito TMDB se muestra en Cuenta/Créditos en vez de repetirse en cada ficha, donde mantiene el logotipo oficial y el aviso requerido.

## Risks / Trade-offs

- [Metadatos incompletos] → Conservar entradas sin identidad en búsquedas y no atribuir géneros desconocidos.
- [Catálogo cambiado o resolución caducada] → Invalidar o reconstruir asociaciones y no agrupar información obsoleta.
- [Datos privados] → Resolver siempre la fuente autorizada y no registrar títulos o credenciales privados.
- [Cambios durante paginación] → La paginación por número no fija una instantánea entre peticiones; una resolución nueva puede cambiar el orden. Se debe abordar con cursores e índice estable si se exige navegación consistente durante actualizaciones.

## Migration Plan

Usar migraciones aditivas ejecutadas por el servicio de migración antes del API; el índice se rellena gradualmente. La versión anterior debe seguir funcionando con el esquema extendido. Revertir la imagen no elimina los nuevos datos; conservar la base y recuperar desde copias verificadas si una migración falla. No probar con producción.
