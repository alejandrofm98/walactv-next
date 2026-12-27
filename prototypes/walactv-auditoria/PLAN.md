# WalacTV · Auditoría y plan de mejora

27 de diciembre de 2026 · [Abrir propuesta navegable](index.html)

**Decisión recomendada:** corregir primero el salto en vídeo y los callejones sin salida. Después probar si una portada centrada en continuar y consultar la programación reduce los pasos hasta reproducir. Conservar Coral editorial, las fuentes locales y las funciones de biblioteca existentes.

## Evidencia y límites

Build de producción de Angular servido en Chromium con respuestas interceptadas, sin credenciales. Probé acceso, alta de fuente, Inicio, Películas, Series, Directo, Eventos, Mi lista, Ajustes, Multivista, ficha y error del reproductor a 320, 375, 390 y 1280 × 740 CSS px. Revisé capturas y axe WCAG A/AA a 320 y 1280; en los cuatro anchos comprobé el ancho del documento. Abrí una ficha desde Películas, desplegué programación y reintenté una URL inválida. Sin desbordamiento global en esta muestra; las filas con scroll propio requieren revisión separada.

Revisión dirigida de rutas, plantillas, estilos, estado, temporizadores y transcodificación. No cubre cada línea, sesión de administración, búsqueda real, importación, sincronización Trakt, emisión, mando físico, Safari, ni reproducción extremo a extremo. Datos, portadas repetidas y disponibilidad simulados: no inferir calidad del catálogo ni tiempos de red. La primera simulación omitía capacidades y preferencias; al corregirlas desaparecieron el aviso de diagnóstico y cinco alertas ARIA. No se contabilizan como defectos.

## Incidencias, por prioridad

1. **Alta · Salto en Matroska.** `cd apps/api` y `go test ./...` falla en `internal/api/vod_transcode_test.go:633`. `go test ./internal/api -run TestVODGatewayTranscodesMatroskaFixtureAndSeeksWithoutParallelUpstream -count=3` falla 3/3 con FFmpeg n9.1. Al abrir en 0 y 2 s se observa `[bytes=0- bytes=0-]`. `vod_transcode.go:680` ya pasa `-ss` antes de `-i`. Puede haber lectura secuencial, índice insuficiente o diferencia de versión. No demuestra que el usuario vuelva al minuto cero. Comparar FFmpeg local y el de `docker/api.Dockerfile`, fixture largo con índice y saltos cercanos/lejanos. Medir bytes, primer fotograma y posición efectiva. Exigir un solo origen concurrente, salto lejano eficiente, subtítulos sincronizados y suite verde sin eliminar la aserción a ciegas.
2. **Media · Recuperación imposible.** Abrir `/peliculas/1/ver` con sesión simulada y pulsar Reintentar reproduce el mismo mensaje. `player.component.html` ofrece esa acción para todo `failed()` y `player.component.ts:2650` vuelve a procesar la ruta. Clasificar errores permanentes y transitorios. Enlace inválido → Buscar título / Volver a Inicio; fallo temporal → Reintentar. Probar ambos con teclado y botón atrás. Véase Ajustes → Enlace inválido.
3. **Media · Contraste del avatar.** axe señala `.avatar` y `.user-pill > span` (`library.component.css:619,783`). La inicial pequeña usa coral sobre una mezcla coral. Aplicar tinta oscura sobre coral claro como en la propuesta y verificar ≥4,5:1 en ambos tamaños.
4. **Media · Cobertura web.** `apps/web/package.json` no expone un comando de pruebas. Incorporar casos Playwright con contratos tipados, permisos, respuestas lentas y estados sin guía, sin arte y sin progreso. Bloquear regresiones de foco y navegación por URL. Los scripts temporales de esta exploración no son una suite de CI.

## Comparación y propuesta visual

Comparación de patrones documentados, sin pruebas lado a lado en cuentas privadas. [Nuvio TV](https://github.com/NuvioMedia/NuvioTV) destaca la continuidad entre pantallas, arte, valoraciones y subtítulos sobre fuentes propias. [Netflix](https://help.netflix.com/es-es/node/115312) documenta cómo quitar títulos de Seguir viendo. WalacTV ya tiene progreso, acciones contextuales, preferencias y múltiples versiones. Conviene hacerlas fáciles de encontrar y preservar su ventaja específica: guía, canales y Multivista en la misma biblioteca.

| Vista | Observación y cambio que probar en el mockup |
|---|---|
| Acceso y fuente | Mantener el acceso en dos columnas en la app. En móvil la explicación previa desplaza el formulario. Probar primero la elección M3U/Xtream con requisitos en lenguaje sencillo. El prototipo solo muestra el flujo de demostración. |
| Inicio | En móvil las acciones de personalización envuelven varias líneas antes de la portada. Probar título y acción alineados a la izquierda, una sola imagen de fondo cuando exista y acceso a Ajustes por avatar. Conservar la portada compacta sin arte de OpenSpec. |
| Continuar y ficha | Mantener el menú existente y mostrar minutos restantes y Deshacer. Diferenciar «Continuar» de «Ver ficha». Mostrar idioma y subtítulos antes de iniciar. Conservar versiones y episodios en la implementación. |
| Catálogo y búsqueda | Agrupar filtros secundarios en un desplegable con selección visible. Probar búsqueda sin resultados y limpiar. Verificar categoría + idioma a 320 px y restauración al volver. |
| Mi lista | En vacío, las pestañas, chips, orden y búsqueda desplazan la acción. Mostrar «Explorar películas» antes de filtros innecesarios. Conservar Historial y Listas cuando haya contenido. |
| Directo y Eventos | Unificar «En vivo» y «En directo». Mostrar ahora/después sin abrir cada tarjeta. Sustituir «mapear sus canales» por una explicación y acceso a canales. La demo de Eventos yuxtapone estado disponible y no disponible para comparar. |
| Reproductor y Multivista | Probar minutos restantes legibles y selector de audio sencillo; destacar el canal audible. En `player-controls.component.css` hay tiempos a 0,6875 rem y títulos técnicos a 0,625 rem. Validar 14 px para tiempos relevantes desde sofá. |
| Ajustes y navegación | Preservar la previsualización actual. La demo concentra accesos de prueba en Ajustes. Comprobar recorrido con Tab, Escape, flechas y retorno de foco antes de adoptar la barra móvil desplazable. |

Tipografía: Instrument Serif 28–46 px para secciones y 44–96 px para portada, Instrument Sans 14–17 px para lectura y controles, DM Mono reservado en la app para tiempos técnicos. Objetivo táctil ≥44 px. Coral para acción y progreso, menta solo para emisión. Verificar contraste sobre fondos claros además de Dune.

## Rendimiento y orden de implementación

`npm run build` en `apps/web`: inicial 344,69 kB (92,21 kB estimados en transferencia); biblioteca 792,05 (119,36); reproductor 259,82 (46,38); HLS 586,35 (151,13). Son tamaños del compilador, no mediciones de velocidad. HLS ya está separado.

1. **Fiabilidad.** Resolver puntos 1–3 y registrar escenarios de regresión. Antes de optimizar, obtener mediana de 5 cargas frías y calientes por ruta, bytes y tareas >50 ms. Medir p75 real después, con autorización y sin URLs privadas.
2. **Carga por pantalla.** `app.routes.ts` dirige ocho secciones principales al mismo componente. `library.component.ts:110` importa incluso Ajustes y Eventos. Probar `@defer` por sección empezando por Ajustes y diálogos; preservar enlaces y foco. Objetivo experimental: reducir ≥20 % la transferencia estimada del bloque de biblioteca, sin aumentar la suma de recursos necesarios en Inicio ni crear esperas en cascada.
3. **Estado y mantenimiento.** `library.component.ts` (4517 líneas) y `player.component.ts` (4238) concentran varias responsabilidades. Extraer primero coordinación de guía y búsqueda con cancelación por cambio de fuente; después separar sesión en directo de vídeo bajo demanda. Comprobar que una respuesta antigua no sustituya resultados actuales, y que tras diez aperturas y cierres no queden peticiones periódicas ni reproductores activos. Conservar limpieza y carga diferida existentes.
4. **Diseño por etapas.** Validar primero Inicio y Directo; después catálogo, ficha y reproductor. Medir pasos para reanudar, encontrar qué emite un canal y recuperar un enlace roto. Criterios: reanudar desde Inicio en una pulsación, consultar programa actual sin abrir ficha, volver sin perder filtros ni posición. Objetivos web p75: LCP ≤2,5 s, INP ≤200 ms, CLS ≤0,1. Pendientes de medición.

## Alcance del prototipo

HTML/CSS con JavaScript local para cambiar vistas. Probar `…` → Quitar de Seguir viendo → Deshacer, Ver ficha, Mi lista, Buscar, Ajustes y Multivista. Sin vídeo, autenticación, cambios de cuenta ni persistencia. Series reutiliza títulos de muestra; las estaciones enlazan a la demostración de Multivista. Imágenes de ejemplo de [MetaHub](https://images.metahub.space/) vía Cinemeta (tt15239678, tt0816692, tt1856101, tt1375666, tt15398776, tt0133093), solo para revisión local. Sustituir por arte autorizado del catálogo antes de publicar. Iconos y fuentes del proyecto.
