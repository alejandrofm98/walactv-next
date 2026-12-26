# Tasks

Todas las tareas se ejecutan localmente, en bloques de hasta dos horas. No usar IntroDB real, IPTV real ni PostgreSQL productiva en pruebas automatizadas; no publicar. Conservar cambios ajenos y tareas pendientes de otros changes.

## 1. Persistencia y contrato

- [x] 1.1 Añadir migración aditiva `023_introdb_segment_cache.sql` con tabla global por IMDb/temporada/episodio, estados `ready`/`empty`, payload y vencimiento; conservar 001–022 intactas y no añadir variables/Compose.
- [x] 1.2 Documentar en `docs/api-contract.md` el endpoint autenticado de segmentos, su respuesta normalizada, autorización y ausencia de datos privados; documentar en `docs/deployment.md` la migración 023 y su rollback por imagen.

## 2. Adaptador IntroDB y endpoint

- [x] 2.1 Implementar servicio IntroDB en Go con host fijo, `GET /segments`, timeout 3 s, sin redirecciones, límite 64 KiB, validación de respuesta/segmentos, singleflight, enfriamiento acotado y reloj/fixture inyectables.
- [x] 2.2 Implementar lectura/escritura de caché PostgreSQL con TTL por tipo (7 días/6 h), tolerancia a payload inválido y fallos de almacén, y degradación a `unavailable` sin afectar reproducción.
- [x] 2.3 Añadir `GET /api/v1/sources/{id}/series/{seriesId}/episodes/{episodeId}/segments` autenticado que valida fuente, generación activa, episodio y resuelve la identidad de serie con `resolvePlaybackIdentity`; sin IMDb devuelve `unavailable` sin tráfico externo. Registrar ruta y capacidad `episode-segments` sin tocar contratos existentes.
- [x] 2.4 Añadir pruebas unitarias del adaptador (query/host, ms/segundos, respuestas inválidas o cruzadas, tamaño, errores/cooldown/singleflight) y prueba de handler con PostgreSQL aislado opcional (autorización, generación, episodio inexistente, caché, degradación).

## 3. Reproductor

- [x] 3.1 Añadir modelos y método `ApiService` para segmentos; consultar al activar un episodio de forma asíncrona con timeout, descartando respuestas tardías por playback/generación y sin bloquear ni mostrar errores.
- [x] 3.2 Marcar intro y créditos en la línea de tiempo con proporción acotada a la duración, resumen accesible y estilos Coral editorial (coral/menta), sin solapar el control de rango ni en móvil.
- [x] 3.3 Mostrar acción superpuesta «Saltar intro» solo dentro de la intro de un episodio en reproducción y saltar a su fin mediante la búsqueda/conversión existente conservando lease; deshabilitar durante conversión ocupada y ocultar en fallo, carga o fin natural.
- [x] 3.4 Al entrar en el outro resolver la continuación de forma silenciosa una vez por playback; mostrar oferta de siguiente episodio (inferior y superpuesta en fullscreen) solo si hay sucesor concreto, con texto de créditos finales y descarte; conservar el flujo natural de `ended` como respaldo.
- [x] 3.5 Permitir aceptar el siguiente episodio desde créditos validando catálogo, guardando avance final y scrobble, marcando visto y dejando que el cierre existente confirme el lease antes de navegar; mostrar `save_failed` sin navegar si falla el guardado. Añadir estilos responsivos, foco visible y `prefers-reduced-motion` para marcas, salto y oferta.
- [ ] 3.6 Verificar en navegador real sobre el stack local las marcas de intro/outro, «Saltar intro», la oferta temprana de siguiente episodio y la aceptación con cierre/lease a 320, 390 y 1440 px, teclado/foco y proveedor simulado; queda pendiente de reconstruir el stack y coordinar la comprobación.

## 4. Verificación y documentación

- [x] 4.1 Ejecutar `gofmt`, `go build ./...`, pruebas Go afectadas con `-race`, `npm run build` y `git diff --check`; registrar límites y no consultar proveedores reales.
- [x] 4.2 Actualizar `docs/local-verification.md` con las comprobaciones deterministas realizadas y los pendientes reales; completar revisión estática de privacidad, autorización, degradación y compatibilidad de migración.

## 5. Propuesta 1 · Píldora de sala

- [x] 5.1 Convertir «Saltar resumen» y «Saltar intro» en avisos temporales de 7 s con anillo de progreso, segundos restantes, pausa al pasar el ratón o enfocar, reactivación al volver a entrar o buscar en el tramo, y marca de resumen en la línea de tiempo.
- [x] 5.2 Añadir la tarjeta superpuesta de siguiente episodio en créditos con still desde la metadata de temporada (o respaldo editorial), código, título, temporada/episodio, duración y valoración conocidas, cuenta atrás pausable de 8 s, auto-avance validado con las reglas de progreso/visto/lease y acciones «Ver ahora», «Volver a la serie» y descartar.
- [x] 5.3 Adaptar la oferta inferior existente al mismo lenguaje visual para el fin natural y los errores, y como tarjeta equivalente en móvil (< 760 px), conservando el respaldo al final natural y los estados de `save_failed`/error.
- [x] 5.4 Verificar con `tsc`, `npm run build` y Chromium real sobre un arnés local con API simulada y vídeo de prueba: avisos, pausa/reanudación, salto de resumen/intro, cuenta atrás, auto-avance, descarte, fin natural, respaldo sin still y vistas 1440/390/320 sin desbordamiento. La verificación con el stack real y proveedor externo sigue pendiente en la tarea 3.6.
