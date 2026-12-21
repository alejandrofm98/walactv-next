# Tasks

## 1. Preferencia de progreso y salud Trakt

- [ ] 1.1 Añadir migración 018 y GET/PUT de `progressSource`, preservando idioma y selección previa de cuentas vinculadas; verificar restricciones, defaults, aislamiento y backfill con PostgreSQL local simulada/aislada y documentar contrato/migración/rollback.
- [ ] 1.2 Aplicar la preferencia a lectura/escritura de progreso, scrobble, acciones de biblioteca y trabajadores; cancelar pendientes no enviados al elegir WalacTV conservando vínculo y datos. Verificar con pruebas Go que modo local no consulta ni escribe Trakt y que modo remoto conserva fallos explícitos.
- [ ] 1.3 Reproducir la clasificación falsa de autorización y corregir renovación, clasificación y recuperación de salud; probar token vencido renovable, rechazo definitivo, 403 no OAuth, 429/5xx, estado previo y operación correcta con proveedor simulado. Registrar qué parte del problema real pudo verificarse.

## 2. Ajustes y limpieza de interfaz

- [ ] 2.1 Reducir Ajustes a idioma y proveedor de progreso; integrar elegir/vincular/cancelar/recuperar Trakt, conservar vínculo al elegir WalacTV y retirar bloques de créditos, renovación de credenciales, herramientas Ace Stream y contraseñas. Verificar como usuario y administrador, con recarga y fallo de guardado, y compilar Angular.
- [ ] 2.2 Retirar navegación/herramientas Ace Stream y cargas de interfaz que ya no sirven, además de textos redundantes en acceso, Inicio, catálogos, fichas y reproductor. Revisar etiquetas, errores y recuperación, sin borrar contratos backend; actualizar DESIGN.md cuando cambie la composición.

## 3. En directo y reproductores

- [ ] 3.1 Restaurar cuadrícula adaptable de canales y reproducir/corregir filtros con clicks reales; verificar búsqueda, idioma, categoría, Todos/Favoritos/Recientes, limpiar, carga/error y regreso desde reproducción a 390/1440 px con teclado y tacto.
- [ ] 3.2 Integrar panel de cambio de canal dentro del reproductor y retirar fila inferior; verificar apertura/cierre/Escape/foco, búsqueda, selección, lease anterior, guía vigente, móvil y fullscreen con medios simulados y comprobación real coordinada cuando exista acceso.
- [ ] 3.3 Revisar y ajustar controles VOD superpuestos y paneles acotados; verificar película y episodio, pausa, seek, volumen, pistas, fullscreen, siguiente episodio y salida/progreso con vídeo sintético, sin regresiones de errores o teclado.

## 4. Frescura de Inicio

- [ ] 4.1 Añadir TTL de quince minutos al reentrar y refresco por contexto/generación conocida, conservando resultados durante renovación y descartando respuestas antiguas; verificar reloj controlado, entradas inmediatas sin duplicados, vencimiento, idioma/fuente nueva y fallo con reintento.
- [ ] 4.2 Documentar la diferencia entre refresco visual de Inicio, caché Cinemeta de quince minutos y catálogo IPTV cada hora revisado por minuto, con reintentos a cinco minutos; verificar contra las rutas reales y señalar límites de disponibilidad del proveedor.

## 5. Revisión integrada como usuario

- [ ] 5.1 Completar auditoría navegable de acceso, Inicio, Películas, Series, ficha/temporadas, Mi lista, directo, filtros, Ajustes y ambos reproductores a 320/390/768/1440 px; registrar pasos, capturas saneadas, errores observados, correcciones y límites en docs/audits/ y docs/local-verification.md.
- [ ] 5.2 Ejecutar las pruebas Go pertinentes, build Angular, `openspec validate revise-user-flows-settings-live --strict` y `git diff --check`; pasar revisión independiente Sol, corregir hallazgos y reconstruir/comprobar solo el stack local conservando datos. Registrar que implementación no equivale a publicación ni despliegue productivo.
