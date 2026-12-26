# Tasks

## 1. API Go: fuente, parser y mapeo

- [x] 1.1 Añadir recursos históricos embebidos de `walactv-scrapper` y catálogo de alias normalizado con variantes, patrones UFC y alias Movistar.
- [x] 1.2 Implementar cliente HTTP aislado/cacheado y parser HTML acotado de la cartelera con filtros de anuncios/no mapeados, límites y campos saneados.
- [x] 1.3 Resolver canales de evento contra canales `live` de la generación activa de la fuente (Xtream/M3U), eligiendo la mejor variante y soportando catálogo no listo.
- [x] 1.4 Registrar `GET /api/v1/sources/{id}/events`, añadir capacidad `sports-events` y mantener errores/cabeceras privadas sin exponer secretos.

## 2. Web Angular: sección Eventos

- [x] 2.1 Añadir modelos, cliente API, ruta `/eventos`, navegación lateral/móvil y sección `events` en la biblioteca.
- [x] 2.2 Implementar componente Eventos con selector de días, filtros de deporte/búsqueda/disponibilidad, estados y tarjetas de canales resueltos/no disponibles.
- [x] 2.2.b Devolver todas las variantes por canal (calidades y señales repetidas) y añadir selector accesible en la web para escoger y reproducir la variante elegida.
- [x] 2.3 Resolver URLs opacas de canal mediante `ContentRoutes` y conectar la reproducción con el reproductor de directo existente; ajustar responsive y accesibilidad.
- [x] 2.4 Crear tres mockups HTML autónomos en `prototypes/walactv-events/` (Cartelera editorial, Sintonizador y Taquilla) con selección de calidad/señal y revisión en Chromium a escritorio y móvil.
- [x] 2.5 Aplicar la propuesta elegida **2 · Sintonizador** en `apps/web` y añadir desplazamiento automático al evento más cercano a la hora actual (ventana de 60 min antes / 180 min después) con preselección en el sintonizador y soporte de movimiento reducido.

## 3. Pruebas, documentación y verificación

- [x] 3.1 Añadir pruebas Go deterministas de parser, aliases, resolución por calidad/patrones, endpoint/caché y fallback stale.
- [x] 3.2 Actualizar `docs/api-contract.md`, README y documentación de verificación local con el nuevo contrato y límites.
- [x] 3.3 Ejecutar `gofmt`, `go build`, `go vet`, pruebas Go (incluida carrera), `tsc`, build Angular, pruebas de UI local y `git diff --check`; no publicar ni desplegar.
