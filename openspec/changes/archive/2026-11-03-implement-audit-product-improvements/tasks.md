# Tasks

Cada tarea se acota a una sesión de hasta unas dos horas; dividirla antes de ampliar su alcance. El coordinador asigna ownership de archivos: los grupos que tocan `library.component.ts`, `api.service.ts`, `models.ts` o `api.go` se integran secuencialmente o mediante un único propietario. Conservar todos los cambios previos y las tareas de otros cambios OpenSpec.

La gestión de contraseñas es exclusivamente administrativa desde Cuenta; no añadir autorecuperación ni correo. Las acciones Visto/No visto se sincronizan con el historial Trakt; ocultar/reiniciar solo limpian el progreso remoto. Mantener visibles el estado local y el estado remoto pendiente/confirmado/fallido.

## 1. Estado veraz de Trakt

- [x] 1.1 Ampliar GET de estado Trakt conservando los booleanos y devolviendo errores reales del almacenamiento; comprobar por revisión de rutas y respuestas que un fallo DB nunca produce desconectada/no configurada y documentar el contrato aditivo.
- [x] 1.2 Registrar resultados reales de refresh/progreso/outbox con causa saneada, caducidad de cinco minutos y caché acotada; comprobar las transiciones rechazo definitivo, red/429/5xx, éxito y reinicio sin añadir esquema.
- [x] 1.3 Implementar en Cuenta carga, estado actual/anterior, reintento, pendiente y revinculación; verificar que una consulta fallida no se convierte en no configurada y actualizar documentación de los estados visibles.

## 2. Acceso y presentación de versiones

- [x] 2.1 Añadir mostrar/ocultar contraseña y aviso Bloq Mayús accesibles conservando autocomplete y submit; comprobar semántica del botón, teclado, valor y ausencia de persistencia de contraseña, y documentar el límite de detección del navegador.
- [x] 2.2 Extraer presentación honesta de idioma, resolución declarada y formato para versiones; comprobar nombres largos y desconocidos y que no se confunden etiquetas con pistas del archivo.
- [x] 2.3 Recordar preferencia no secreta de versión por usuario/dispositivo y conservar selección explícita durante ficha/retorno; comprobar pérdida de versión y cambio de usuario, y documentar su alcance local.
- [x] 2.4 Añadir en Cuenta listado protegido de cuentas y restablecimiento de contraseña solo para admin; comprobar autorización por rol, validación/confirmación, hash bcrypt, revocación de sesiones, limpieza del formulario y ausencia de secretos en respuesta/logs, y documentar que no hay correo ni autorecuperación.

## 3. URLs de secciones y filtros

- [x] 3.1 Añadir rutas de sección y parseo/construcción central de queries españolas con whitelist de retorno tras login; comprobar rutas de contenido existentes, duplicados, origen distinto y parámetros inválidos sin llamadas a medios.
- [x] 3.2 Ligar sección/filtros confirmados a URL e historial y restaurarlos en recarga/Atrás/Adelante; comprobar que búsqueda no crea una entrada por pulsación y que URL prevalece sobre el contexto antiguo.
- [x] 3.3 Conservar página de catálogo recuperable y reiniciar descubrimiento efímero con aviso manteniendo filtros; comprobar que no se publican cursores privados y actualizar contrato de navegación y retorno de foco.

## 4. Persistencia y continuidad exacta

- [x] 4.1 Crear la siguiente migración libre después de 016 para `library_item_state`, `series_follows` y el outbox durable de acciones Trakt, con constraints/FKs/índices por propietario; revisar compatibilidad de imagen anterior y documentar ejecución por migrador, rollback de imagen y recuperación sin down/reset.
- [x] 4.2 Añadir endpoint de acciones visto/no visto/ocultar/reiniciar validando referencia propia y enum; comprobar transacción con intención Trakt durable, confirmación para quitar historial, acciones remotas por identidad exacta y errores sin éxito falso.
- [x] 4.3 Enriquecer progreso con destinos exactos y estado de resolución, aplicando marcas y reinicio a progreso local/remoto; comprobar una película, un episodio, múltiples versiones y una referencia eliminada sin coincidencias por título, incluidos borrar avance sin borrar historial, y documentar los campos nuevos.
- [x] 4.4 Hacer que un playback posterior a una acción pueda guardar avance y que uno antiguo no la revierta; comprobar orden de inicio/secuencia/acción local y remota, finalización natural y reintentos del outbox sin afirmar entrega exactamente una vez.

## 5. Biblioteca personal y series

- [x] 5.1 Conectar Continuar con el destino exacto y ofrecer recuperación ante ausencia/ambigüedad; comprobar contexto de regreso y que no se abre otro título o versión en silencio.
- [x] 5.2 Añadir acciones de visionado en ficha/episodio/Seguir viendo con confirmación de reinicio y borrado de historial Trakt para «No visto», busy/error locales y estado de sincronización; comprobar persistencia observable y que el error no anuncia éxito.
- [x] 5.3 Implementar GET/POST/DELETE de seguimiento de series y resolver continuación autorizada compartible con Player; comprobar usuario/fuente/generación, episodios ambiguos, especiales y caché ausente sin descargar todas las series al listar.
- [x] 5.4 Integrar series seguidas en Mi lista y ficha con seguir/dejar de seguir, disponibilidad y continuar cuando sea determinable; comprobar recarga, fuente temporalmente no disponible y eliminación de fuente.
- [x] 5.5 Actualizar contratos y documentación de acciones locales/seguimiento e historial/progreso Trakt; verificar que los ejemplos usan datos sintéticos, explican la confirmación y el alcance al cerrar sesión.

## 6. Siguiente episodio

- [x] 6.1 Sustituir la salida inmediata al terminar un episodio por oferta explícita de sucesor y acciones volver/cancelar; comprobar fin de serie, error, versión distinta y respuesta tardía sin autoplay.
- [x] 6.2 Conectar la aceptación a las rutas y cierre/lease existentes, registrando fin de reproducción antes de abrir la nueva; comprobar que nunca se mantienen dos medios activos y documentar el flujo y sus límites.

## 7. Estado y renovación de fuente

- [x] 7.1 Ampliar estado de catálogo con última sincronización correcta y próxima prevista usando las tablas existentes; comprobar fechas desconocidas y error con catálogo publicado, y documentar el contrato.
- [x] 7.2 Implementar actualización cifrada de credenciales en transacción sin borrar la fuente para la misma base+usuario, validando primero la contraseña nueva; comprobar que rechazo/DB error conserva secreto y catálogo y que cuenta distinta pide sustitución explícita.
- [x] 7.3 Revocar streams y trabajos con secreto anterior, conservar generación publicada y programar sincronización tras commit; comprobar exclusión de carreras con logout/delete/refresh y que las respuestas tardías no restauran secretos anteriores.
- [x] 7.4 Añadir en Cuenta formulario de renovación y estados/fechas/acciones de fuente, con mensajes saneados; comprobar campos sin precargar secretos, errores recuperables y confirmación de sustitución, y actualizar runbook de renovación.

## 8. Guía opcional de directo

- [x] 8.1 Añadir endpoint de guía por canal autorizado con `get_short_epg`, parsing seguro y límites del diseño; revisar por código respuesta válida/vacía/no soportada/malformada/timeout y aislamiento sin consultar un proveedor real.
- [x] 8.2 Añadir caché/frecuencia/admisión por cuenta y descarte por fuente/canal; revisar por código cancelación y purga sin conexión de medios adicional ni consultas por cada tarjeta del catálogo.
- [x] 8.3 Presentar actual/siguiente y horarios reales en el contexto del canal, con búsqueda existente y estados claros; revisar cambio rápido, teclado, móvil y que ausencia de guía no bloquea reproducción, y documentar soporte opcional.

## 9. Integración y entrega local

- [x] 9.1 Revisar el diff contra las ocho specs, ownership y compatibilidad de migración; corregir hallazgos accionables y registrar cuáles verificaciones fueron ejecutadas y cuáles quedan pendientes.
- [x] 9.2 Compilar Go y Angular, validar estrictamente el cambio y ejecutar `git diff --check`; comprobar secretos y cambios de Compose/variables y registrar resultados y límites.
- [x] 9.3 Comprobar el recorrido integrado con fixtures sintéticos: filtros URL → ficha/versión → continuar/reiniciar → final/siguiente → Mi lista/serie; confirmar aislamiento, foco y ausencia de medios simultáneos sin usar producción. Documentado en `docs/local-verification.md` y `/tmp/walactv-qa/report.md`.

## Workflow follow-up

- Mantener restablecimiento de contraseñas exclusivo de admin desde Cuenta; no implementar autorecuperación ni correo.
- Sincronizar con Trakt únicamente mediante identidades verificadas: Visto añade historial, No visto lo elimina con confirmación y Ocultar/Reiniciar quitan solo playback progress.
- Sincronizar specs y archivar después de implementación y revisión completas, usando la autorización vigente de la sesión.
- Publicar o desplegar solo con autorización específica y destino real verificado; un push a `origin/main` puede actualizar producción.
