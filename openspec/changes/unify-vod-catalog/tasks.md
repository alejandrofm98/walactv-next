# Tasks

## 1. Índice y enriquecimiento

- [x] 1.1 Crear cola aditiva e índices para las consultas VOD; verificar migración y compatibilidad.
- [x] 1.2 Consultar la generación y resoluciones vigentes y reconstruir la cola de metadatos; probar cambios y caducidades.
- [x] 1.3 Guardar títulos y géneros confirmados durante el enriquecimiento automático; probar cobertura y límites de TMDB.

## 2. Catálogo y búsqueda

- [x] 2.1 Implementar consulta unificada paginada con filtros y agrupación por IMDb verificado; probar variantes, nombres y aislamiento.
- [ ] 2.2 Integrar una única búsqueda y acceso a entradas sin identificar en la interfaz; probar móvil y navegación.
- [x] 2.3 Verificar rendimiento con un catálogo representativo y documentar contrato y migración.

## 3. Comprobación

- [x] 3.1 Ejecutar las pruebas relevantes y validar OpenSpec.
- [ ] 3.2 Revisar el cambio y comprobar el catálogo local sin utilizar datos de producción.

## 4. Variantes y carátulas

- [x] 4.1 Distinguir castellano, español latino y español sin región, y actualizar automáticamente los datos guardados; verificar inferencia y filtros.
- [x] 4.2 Reutilizar en tarjetas las carátulas asociadas a identidades vigentes; comprobar respaldo IPTV y aislamiento.
- [x] 4.3 Verificar migración aditiva, compilación y funcionamiento local sin acceder a producción.

## 5. Recomendaciones y ficha

- [x] 5.1 Añadir fila horizontal de populares de Cinemeta y filas basadas en categorías Netflix, HBO/Max y tendencias del proveedor; omitir filas sin categoría o sin títulos.
- [x] 5.2 Usar el nombre completo del idioma en la ficha y mover el crédito TMDB a Cuenta/Créditos; quitar el bloque de cada detalle y conservar la atribución requerida en Créditos.
