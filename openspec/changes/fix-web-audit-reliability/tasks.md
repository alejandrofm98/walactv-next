# Tasks

Cada tarea de implementación debe mantenerse acotada y conservar el diff previo. Los campos compartidos de `models.ts`/`ApiService` tendrán un solo propietario y se integrarán antes de sus consumidores. El coordinador es responsable de las comprobaciones con el proveedor real; los agentes usan fixtures y PostgreSQL local aislada.

## 1. Diagnóstico de medios

- [ ] 1.1 Ampliar el diagnóstico Go con último fallo, fecha, clase de recurso conocida y contador acotado, conservándolo tras manifiestos correctos; comprobar con un proveedor simulado fallo 502 seguido de éxito, aislamiento de propietario y respuestas tardías, y documentar los campos opcionales en `docs/api-contract.md`.
- [ ] 1.2 Adaptar modelos y lectura del diagnóstico del player para distinguir transporte, sesión y decodificación sin copiar mensajes/URLs remotos; comprobar que un fallo anterior sigue visible y que MEDIA_ERR_DECODE no afirma ningún códec concreto.

## 2. Recuperación del directo

- [ ] 2.1 Implementar el helper acotado de avance y recuperación live con pausa voluntaria, estados de conexión, umbral de 12 s y presupuesto de tres operaciones/120 s reiniciado tras 60 s de avance; comprobar con reloj controlable progreso, stall, pausa y agotamiento sin modificar el flujo VOD.
- [ ] 2.2 Integrar recuperación HLS de red, una recuperación de medios por intento y recarga al borde live sobre el playback vigente; comprobar con HLS sintético un segmento fallido, manifiesto estancado y discontinuidad, y que no se repite deliberadamente un minuto ya visto.
- [ ] 2.3 Acotar heartbeat a 5 s, cancelar intentos antiguos y reconciliar en online/pageshow/retorno visible; comprobar interrupciones de 10/40/90 s y un heartbeat que nunca responde, sin superposición ni llamadas tras salir.
- [ ] 2.4 Implementar reapertura autorizada tras lease perdido con cierre idempotente confirmado, guards de selección y respeto a 401/403/409; comprobar caducidad recuperable, logout, fuente eliminada, cierre lento y respuestas tardías sin dos medios simultáneos.
- [ ] 2.5 Mantener reintento/salida y alternativas disponibles cuando persiste el fallo de decodificación, y documentar límites y estados live en `docs/local-verification.md`; comprobar un error persistente y una recuperación válida sin activar conversión live.

## 3. Biblioteca y búsqueda del servidor

- [ ] 3.1 Normalizar consulta y títulos locales/localizados/originales vigentes y ordenar coincidencia completa, prefijo/palabras y subcadena de forma estable; comprobar acentos, signos, El padrino/Godfather y LA 1 con fixtures sin fusionar títulos por parecido ni realizar llamadas externas por resultado.
- [ ] 3.2 Mantener agrupación por identidad confirmada, filtros antes de seleccionar versión y paginación aislada; comprobar remakes, resoluciones vencidas, sin identificar y dos cuentas, y registrar EXPLAIN/latencia sobre el catálogo local representativo antes de decidir si hace falta otro índice.
- [ ] 3.3 Actualizar `docs/catalog-contract.md` con normalización, relevancia y alcance de Biblioteca/Explorar; comprobar que el contrato distingue obra, versión y entrada pendiente, y que cualquier cambio de esquema necesario se diseña de forma aditiva antes de ejecutarlo.

## 4. Catálogo Angular y filtros

- [ ] 4.1 Hacer Biblioteca el modo VOD predeterminado y Explorar un modo explícito persistido en ruta, eliminando la inferencia por consulta vacía; comprobar buscar/borrar, cambio de sección, enlaces antiguos, Atrás/Adelante y regreso de ficha/player con filtros, página y foco conservados.
- [ ] 4.2 Añadir recuperación Ver mi biblioteca desde un fallo Cinemeta conservando filtros aplicables y el acceso Sin identificar; comprobar timeout, unavailable y 429 con discovery bloqueado mientras la búsqueda local sigue devolviendo resultados.
- [ ] 4.3 Corregir los filtros cerrados con summary oculto y reunir controles secundarios en un panel móvil con chips activos y Limpiar; comprobar Idioma/Categoría/Género con teclado y touch a 320/390/768/1440 px y al cambiar de breakpoint sin resetear filtros.
- [ ] 4.4 Compactar estado de catálogo y notas repetidas para alcanzar primeros resultados en la pantalla móvil de 740 px, conservando avisos accionables; comprobar catálogo vacío, carga y error y registrar capturas sin secretos en la evidencia local.

## 5. Versiones y ficha

- [ ] 5.1 Diferenciar opciones con categoría y atributos públicos disponibles y, si son iguales, alternativa numerada estable; comprobar dos versiones idénticas, títulos largos y selección persistida sin inventar calidad/códec/audio.
- [ ] 5.2 Compactar encabezado móvil de series, plegar versiones y sinopsis larga y adelantar temporada/episodios respecto a datos técnicos; comprobar 320/390/768/1440 px, título largo, varias temporadas, Escape, cierre fijo y restauración de foco sin scroll vertical anidado.

## 6. Navegación de directo

- [ ] 6.1 Presentar canales en filas compactas con acceso a favoritos, recientes y grupos, reutilizando búsqueda/guía existentes; comprobar recientes acotados por cuenta/fuente, canales desaparecidos y programación no disponible sin inventar identidades o EPG.
- [ ] 6.2 Añadir lista opcional de canales al player y cambio sobre el coordinador de cierre seguro; comprobar diez cambios secuenciales, cancelación de consultas antiguas, máximo un lease y regreso al contexto filtrado, documentando el recorrido y sus límites.

## 7. Progreso e integraciones

- [ ] 7.1 Devolver progreso local etiquetado con estado remoto degradado cuando Trakt falla o no puede consultarse, conservando precedencia remota cuando funciona; comprobar timeout/429/rechazo remoto, avance durable pendiente, identidades exactas y ausencia de duplicados sin modificar tokens reales.
- [ ] 7.2 Adaptar Inicio y Cuenta al resultado parcial y centralizar fecha/causa/reintento de Trakt con un aviso compacto; comprobar que Seguir viendo y playback permanecen utilizables y documentar el contrato opcional de salud/origen.

## 8. Runtime y acceso

- [ ] 8.1 Exponer versión de contrato y capacidades saneadas y comprobarlas desde la web antes de funciones nuevas; comprobar API actual, endpoint antiguo 404 y capacidades ausentes, conservando healthcheck y evitando confundir incompatibilidad con datos vacíos.
- [ ] 8.2 Traducir errores de login por código y usar fallback español seguro para códigos desconocidos; comprobar INVALID_CREDENTIALS, 429 con Retry-After, red y cuerpo inesperado, conservando role=alert y limpieza de contraseña.
- [x] 8.3 Documentar actualización local coherente, aplicación previa de migraciones 016/017 y recuperación de imagen sin revertir esquema; comprobar Compose `config --quiet` sin imprimir secretos y que no cambian recursos productivos.

## 9. Jerarquía general y estilos

- [ ] 9.1 Organizar Cuenta en preferencias, integraciones, fuente y administración, reducir rótulos técnicos y nombrar recomendaciones como categorías de la lista; comprobar permisos, acciones destructivas y alertas a 320/390/768/1440 px sin perder atribuciones.
- [x] 9.2 Retirar el catálogo Ace Stream de ejemplo de la navegación principal y presentar su función real en herramientas; comprobar acceso, retorno y estado sin contenido útil sin lanzar handlers externos automáticamente.
- [ ] 9.3 Retirar únicamente los selectores/overrides causantes o competidores de las superficies corregidas y usar sus tokens existentes; comprobar ausencia de cambios masivos o de una refactorización estructural y registrar la división general de Library/Player/CSS como fase posterior.

## 10. Aceptación integrada local

- [x] 10.1 Compilar Go y Angular, comprobar el diff y validar este cambio OpenSpec en modo estricto; ejecutar únicamente las comprobaciones deterministas pertinentes autorizadas, registrar resultados actuales y corregir sus fallos.
- [x] 10.2 Reconstruir únicamente el stack local del checkout coherente, conservar su volumen/clave/fuente y ejecutar los jobs existentes tras revisar compatibilidad; comprobar código de salida, esquema 17, runtime, salud y endpoints de follows/estado/admin según rol sin tocar producción.
- [ ] 10.3 Recorrer biblioteca, discovery caído, filtros, ficha, versiones, temporadas, reproducción y regreso a cuatro tamaños y zoom 200 %; comprobar foco, movimiento reducido, objetivos 44 px y ausencia de overflow, y entregar evidencia saneada que distinga fixtures de catálogo real.
- [x] 10.4 Principal: repetir LA 1, ANTENA 3 y un canal deportivo durante un máximo de 10 minutos cada uno, de forma secuencial y con salida y cleanup confirmados entre canales; registrar primer frame, avance, rebuffering, mayor congelación, diagnóstico/recuperación y límites de navegador/dispositivo con telemetría saneada. Documentar que se comprueba el intervalo de corte reportado de 5–10 minutos y que esta observación no equivale a un soak de 30 minutos ni una interrupción temprana acredita los 10 minutos completos.
- [ ] 10.5 Obtener revisión independiente de Sol de los trece hallazgos y criterios nuevos, corregir incidencias y actualizar el informe de resolución con evidencia o límites observados; no marcar resuelto un fallo de proveedor que continúe reproduciéndose.

## Workflow follow-up

- ISSUE-001 y 004: grupo 4; ISSUE-002/003/011: grupos 3–4; ISSUE-005: grupo 8 y 10.2; ISSUE-006: grupo 7; ISSUE-007/008: grupo 5; ISSUE-009/012: grupos 1–2 y 10.4; ISSUE-010: 9.3 acota los cambios y deja la consolidación estructural para otra fase; ISSUE-013: 8.2.
- Las tareas de cambios activos anteriores se comprueban separadamente antes de marcarlas o archivarlas; este cambio no da por completadas funcionalidades históricas como inspección de pistas VOD.
- Publicar requiere otra autorización y comprobar el destino real. Un push a la rama con Auto Deploy puede afectar producción; la aceptación local no acredita un despliegue de Dokploy.
