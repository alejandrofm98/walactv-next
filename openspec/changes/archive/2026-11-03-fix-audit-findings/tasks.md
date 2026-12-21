# Tasks

## 1. Progreso Trakt durable y catálogo

- [x] 1.1 Crear migración aditiva para el outbox de Trakt y los metadatos de secuencia/identidad; revisar SQL contra migraciones existentes y documentar rollback solo de imagen.
- [x] 1.2 Persistir progreso antes de enviar a Trakt, coalescer snapshots obsoletos por reproducción, reintentar errores temporales y exponer estados `pending`, `sent` o error; revisar handlers y consultas para confirmar que ningún error remoto devuelve éxito falso.
- [x] 1.3 Mantener progreso local no identificado aunque Trakt esté conectado y fusionar catálogo remoto con progreso local pendiente sin duplicar identidades; revisar consultas y contrato API.
- [x] 1.4 Resolver identidades contra la generación activa positiva aunque la fuente esté sincronizando o en error; comprobar ownership y predicados de generación en las consultas.
- [x] 1.5 Actualizar contratos y documentación de migración, despliegue, semántica at-least-once y recuperación; comprobar que no se documentan ni registran secretos.

## 2. Acceso y runtime web

- [x] 2.1 Añadir límite de login por IP en Nginx y por usuario normalizado en API, bcrypt dummy para usuarios inexistentes y respuesta 429 con `Retry-After`; revisar límites, expiración y que no se confía en headers reenviados arbitrarios.
- [x] 2.2 Corregir las ubicaciones Nginx con `add_header` propio para conservar todas las cabeceras de seguridad; comprobar configuración y respuesta HTTP local. Validado con Nginx 1.29.8 local: `nginx -t` correcto, `/healthz` 200, cabeceras presentes en respuestas estáticas y API, y ráfaga de login 429 con `Retry-After` y cabeceras de seguridad.

## 3. Reproducción

- [x] 3.1 Serializar guardados de progreso y rechazar secuencias antiguas por reproducción; revisar carreras entre escritura periódica y guardado final.
- [x] 3.2 Desacoplar el medio antes de las operaciones de red al salir y limitar su espera; confirmar que la navegación y el cierre no quedan bloqueados por la API.
- [x] 3.3 Tratar errores temporales del heartbeat como recuperables y detener reproducción solo ante expiración/autorización inválida; revisar transiciones visibles del reproductor.
- [x] 3.4 Documentar el ciclo de lease, progreso y outbox en el contrato API/runbook; conservar cobertura de codecs sin cambios.
- [x] 3.5 Ocultar controles inoperantes al fallar la reproducción y conservar solo recuperación aplicable; comprobar el estado de error con fixture sintético.
- [x] 3.6 Identificar la pista WebVTT generada por una etiqueta estable y preservar la selección de subtítulos del servidor durante la conversión; comprobar reconciliación de pistas y compilación Angular. Safari/iOS real queda pendiente de dispositivo.

## 4. Biblioteca y navegación del catálogo

- [x] 4.1 Cancelar o invalidar cargas de facetas al cambiar sección y restablecer el estado busy aunque la respuesta llegue tarde; comprobar cambio rápido de pestaña.
- [x] 4.2 Añadir navegación exacta y acciones de búsqueda/eliminación para favoritos, con errores locales visibles y sin asociación aproximada; revisar respuestas y plantilla Angular.
- [x] 4.3 Separar errores, carga y vacío para favoritos y episodios; comprobar que los errores ofrecen recuperación y no se presentan como catálogos vacíos.
- [x] 4.4 Exponer reintento manual de actualización y presentar su error con una acción recuperable; comprobar accesibilidad por teclado.
- [x] 4.5 Reducir filtros secundarios en móvil mediante disclosure accesible y eliminar el espacio de arte destacado cuando no existe póster; revisar estilos a 320, 390 y escritorio.
- [x] 4.6 Anunciar la sección activa y añadir un enlace de teclado para saltar al contenido; verificar foco y `aria-current` en escritorio y móvil.
- [x] 4.7 Sustituir nombres de variables de Trakt por una explicación de usuario; comprobar Cuenta en estado no configurado.

## 5. Aislamiento y revisión de integración

- [x] 5.1 Corregir el cierre repetido del canal del mock en la prueba de persistencia privada y aislar/cerrar los workers de los API de prueba; revisar que solo usa la PostgreSQL local explícita.
- [x] 5.2 Diagnosticar la salida temprana de FFmpeg con el fixture Matroska y corregir solo si la causa queda demostrada; conservar cobertura de transcodificación y seek. La inicialización cero de los índices seleccionaba streams inexistentes; `newVODJob` ahora inicializa audio y subtítulos a `-1`. El test Matroska/seek pasa.
- [x] 5.3 Revisar los cambios de esta tarea contra las especificaciones, compilar API y frontend y ejecutar `git diff --check`; registrar límites de validación sin tocar producción ni publicar. `go test ./... -count=1`: 112 pasan; las dos pruebas de PostgreSQL se omitieron porque no se configuró `WALACTV_TEST_DATABASE_URL`. También pasan `go build ./...`, `go vet ./...`, `npm run build` y `git diff --check`.

## Workflow follow-up

- Archivar el cambio OpenSpec después de completar implementación y revisión.
