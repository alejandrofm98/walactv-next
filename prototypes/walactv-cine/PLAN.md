# WalacTV · Revisión visual y plan de diseño

**Estado: propuesta para decidir.** [Abrir el mockup inicial](index.html). Empieza en Separación. Prueba «Español de España · 4K», cambia de temporada, abre un episodio, vuelve y entra en Películas → Dune. En Directo, compara las cuatro tarjetas y prueba Favoritos.

> **Revisión con el catálogo local real (27-12-2026):** [maqueta con 14 títulos y EPG local](../../artifacts/cine-local/index.html) · [comparador actual / propuesta](../../artifacts/cine-local/comparar.html) · [informe de hallazgos](../../artifacts/cine-local/INFORME.md). La muestra de abajo se conserva como primera aproximación. Con datos reales se confirmaron los fallos de selectores de Ajustes, controles ocultos del reproductor en móvil, formato sin redondear en Historial, la ficha como popup y la lista de 10–24 versiones con extensiones. En Directo, la EPG completa mejora la alineación de tarjetas; en móvil sigue pesando el encabezado de la guía.

## Evidencia

Revisé el build local existente de Angular en Chromium a 1280 × 760 y 390 × 760 con las respuestas simuladas de `apps/web/tests/library.spec.ts`, ampliadas con episodios y versiones de prueba. Imágenes reducidas para comparar. El catálogo sintético permite ver qué ocurre sin arte; la frecuencia de este caso en un catálogo real se desconoce.

- [Mosaico de escritorio](desk.jpg) · [Mosaico móvil](mob.jpg). En orden: Inicio, búsqueda, Ajustes, película, Directo, enlace inválido, Eventos, conectar fuente, acceso, Mi lista, Multivista, Películas y Series.
- [Serie en escritorio](serie1280.png) · [Serie en móvil](serie390.png) · [Directo con guía parcial](1280directo.png).
- [Guía en escritorio](guia1280.png) · [Guía en móvil](guia390.png) · [Vídeo local de prueba en escritorio](play1280.png) y [en móvil](play390.png). El fondo negro y los 160 × 90 son del clip.
- [Selector propuesto en móvil](choices.jpg). El resto de capturas anteriores son de la interfaz actual.

## Qué cambiaría, por prioridad

| Prioridad | Hallazgo | Cambio y criterio para comprobarlo |
|---|---|---|
| 1 | La ficha ocupa casi toda la ventana dentro de un marco. Flecha y X llaman a `closeDetail()`. La marca vuelve a aparecer en medio. | Página con un `h1`, un solo desplazamiento y una vuelta contextual a la búsqueda, fila o catálogo de origen. Sin fondo inerte ni foco atrapado. |
| 1 | En la serie móvil el selector de idioma corta «Español (sin especificar)». El título de temporada, el selector y la insignia del póster repiten información. | Una selección de temporada junto a Episodios. Idioma completo en una lista que admite dos líneas. Mostrar cobertura si cambian los capítulos disponibles. |
| 1 | Las versiones aparecen como botón, sección, recuento y a veces resumen «Actual». En la captura se ve `.mkv`. | Un selector junto a Reproducir que ya indique idioma y calidad. Si solo hay una versión, texto simple. Misma terminología en el reproductor. |
| 1 | La ficha sin imagen mantiene un rectángulo vacío que desplaza los capítulos. | Con fondo, arte panorámico; con póster solo, composición compacta lateral; sin ambos, título y acción desde arriba, sin reservar el hueco. |
| 1 | En Directo, «Ver programación» queda a distintas alturas según exista programa actual y siguiente. | Reservar filas comunes para título, horario y acción. Mostrar «Sin programación» solo si se confirma. Comprobar títulos de dos líneas y canales sin guía juntos. |
| 1 | En la guía móvil, a 760 px de alto apenas aparece el encabezado de la parrilla. Se explica `Shift` + rueda incluso en la vista estrecha. | Agrupar filtros y vista, conservar «Ahora» y flechas, plegar el recorrido diario y adaptar instrucciones al dispositivo. Objetivo: ver el primer programa sin desplazar a 390 × 740. |
| 1 | En móvil el reproductor se concentra arriba y el volumen horizontal consume espacio entre saltos y subtítulos. La resolución está junto al título. | Centrar el vídeo, situar controles en zona segura, volumen desplegable y resolución en información. Separar reproducción, pistas y pantalla. Verificar horizontal, vertical y controles ocultos. |
| 1 | En Inicio las opciones de valoración miden 34 px de alto; en Ajustes vi interruptores de 30 px y tallas de 36 px. | Medir también etiquetas activables. Garantizar al menos 44 × 44 px de área efectiva sin agrandar todos los dibujos. Un foco inequívoco en teclado y mando. |
| 2 | Botón de reproducir y de tráiler usan el mismo triángulo. El icono de Series se parece a un documento; Ajustes usa un escudo en escritorio y deslizadores en móvil. | Triángulo sólido solo para reproducir, claqueta para tráiler, pantallas superpuestas para series y engranaje consistente para ajustes. Símbolo de guardar con estado añadido visible y nombre accesible. |
| 2 | La ficha puede sumar seguir, versiones, tráiler, listas, reacciones, recordatorio y `.ics` según los datos. | Mantener Reproducir/Continuar y Mi lista. Agrupar acciones ocasionales en «Más». Cambiar `.ics` por «Añadir al calendario». Distinguir guardar de recibir avisos. |
| 2 | La frase de preferencias ocupa la zona de decisión aun sin pistas verificadas. | Llevar preferencias a Ajustes. En el reproductor enseñar pistas detectadas y distinguir las que aún se están buscando. |
| 2 | En Inicio conviven dos triángulos: reproducir el título y activar el carrusel. La cabecera reúne varias acciones de personalización. | Carrusel manual por defecto, controles de avance con nombre y una entrada «Personalizar». Conservar reanudación, progreso y deshacer al quitar. |
| 2 | Películas y Series separan búsqueda, filtros, limpiar y resumen de idioma. «Sin identificar» tiene tanto peso como Biblioteca. | Búsqueda y Filtros (n) en una fila, filtros activos eliminables. Mantener el acceso a títulos sin identificar en filtros. Comprobar 320 px con categoría larga. |
| 2 | Búsqueda vacía ofrece accesos de navegación en dos líneas en móvil; el catálogo ya tiene su propia búsqueda. | Diferenciar «Buscar en todo» de «Filtrar películas». Dar prioridad a resultados, conservar consulta al volver y restaurar el foco al cerrar. |
| 2 | En Mi lista se repiten título, pestaña, varios ceros y «Tu lista está vacía». Eventos vacío conserva un botón de actualización destacado. | Un mensaje, una salida útil. Separar estado vacío, fallo y carga. En Eventos mantener reintento visible si falla la consulta. |
| 2 | En Ajustes móvil la vista previa de subtítulos precede a los controles de audio. «No debería estar aquí» puede parecer un error. | Poner la muestra junto a Estilo de subtítulos con una frase neutra. Mostrar confirmación de guardado cerca del cambio. |
| 3 | En conexión de fuente se repite el mensaje de protección y el envío queda bajo el pliegue móvil. | Un único aviso junto a los campos; priorizar formato, datos y acción. Conservar mostrar contraseña y errores asociados. |
| 3 | En Multivista vacía se repite cuatro veces la misma llamada y la capacidad se explica arriba y abajo. | Numerar huecos, explicar una vez el límite, señalar el canal con sonido por texto e icono. |
| Conservar | Acceso legible, error de enlace con salidas útiles, barra móvil persistente y acción coral reconocible. | Ajustar controles comunes y probar contraste sin rehacer esos recorridos de entrada. |

## Decisiones de diseño propuestas

Tomar de Nuvio la continuidad entre portada, versión y episodio; de Netflix, la lectura rápida de la portada y las filas. Mantener Instrument Serif para títulos e Instrument Sans para controles. Grafito `#101013`, panel `#1c1c22`, texto `#f6f1e9`, apoyo `#c8c7c7`, coral `#ff7885` y menta de directo `#7fe0b8`. Alinear título, acción y primera miniatura al 5,2 % del ancho. Iconos de 22 px sobre una caja de 24, trazo 1,75; acciones principales de 52 px en escritorio y 48 en móvil.

La navegación superior de escritorio es una prueba para liberar anchura al arte. Se puede aprobar la ficha y conservar la barra lateral en el resto de la biblioteca. Antes de extender la cabecera, comprobar acceso a avisos, fuente, cuenta, ajustes, administración y cierre de sesión.

**Qué merece un popup:** elegir una versión, valorar, añadir a otra lista y confirmar una eliminación. Diálogo breve en escritorio, hoja inferior en móvil. Una capa a la vez; Escape, cierre visible y foco devuelto al activador. Catálogos, ficha, temporadas y ajustes extensos se navegan como páginas. El reproductor conserva su ruta.

**Versiones:** ofrecer «Español de España · 4K» solo si se conocen ambos datos. Si solo consta `es`, usar «Español». Si falta todo, «Versión 1» y detalle de datos no disponibles. Conservar el acceso voluntario a nombre original y formato en información técnica, sin URL privada. Dos fuentes con los mismos atributos visibles necesitan «Opción 1/2» estable. `versionOptionLabel()` y `versionOptionKey()` hoy incluyen formato: cambiar ambas y revisar las etiquetas del reproductor. No deducir idioma, pistas o calidad por extensión. Si desaparece la elegida, pedir selección; nunca cambiar de fuente en silencio.

## Plan de implementación posterior a aprobación

1. **Acordar alcance y actualizar contratos.** Decidir cabecera global frente a solo fichas. Revisar `DESIGN.md`, `content-version-presentation`, navegación y pruebas que esperan `.detail-dialog`. Documentar retorno a origen, enlace directo y disponibilidad de datos de episodios y similares.
2. **Controles comunes.** Normalizar `icons.svg`, botones de texto, iconos, selectores, estados de carga, error y foco. Probar primero en una ficha y Directo. No sustituir todos los controles de golpe.
3. **Ficha y versiones.** Reutilizar `/peliculas/:itemRef` y `/series/:seriesRef` de `app.routes.ts`, incluidos enlaces antiguos. Separar el contenido de `library-detail` del diálogo. Conservar fuente, filtros, scroll, foco, temporada, versión y progreso al ir y volver del vídeo. Mantener reintento de episodios, ocultación de spoilers, listas, avisos y seguimiento. Omitir similares si no hay datos fiables.
4. **Catálogo y directo.** Aplicar las correcciones de alineación, filtros, búsqueda y guía. Probar sin arte, con programación parcial, títulos largos y fallos de red. Después extender el sistema a Inicio, Eventos, Mi lista, Ajustes, acceso, fuente y Multivista.
5. **Reproductor y validación.** Revisar `player-controls` con y sin versiones, audio, subtítulos externos y pantalla completa. Pruebas visuales a 320, 375, 390, 768, 1280 y 1440 px, zoom 200 %, teclado, mando, lector de pantalla, movimiento reducido, contraste AA y retorno de foco. Actualizar Playwright y axe; verificar que volver cierre reproducción y latidos. Comparar capturas antes de publicar.

## Límites de la muestra

HTML y CSS locales con JavaScript para simular estados. Separación y Dune son las fichas de referencia. El resto del catálogo, cuenta, Directo, búsqueda y reproductor ilustran interacciones parciales: no hay emisión, vídeo real, sincronización ni guardado permanente. La muestra usa miniaturas visibles; respetar la preferencia de ocultar episodios no vistos en la aplicación. Arte de ejemplo de [MetaHub](https://images.metahub.space/) y fotogramas de [TVmaze](https://www.tvmaze.com/shows/44933/severance/episodes), para evaluación local; revisar derechos antes de distribuir. En producción usar el arte disponible del catálogo.

Validé la maqueta en Chromium a 320, 390, 768, 841, 1024 y 1440 px: cambio de versión, temporada, apertura y retorno de episodio, búsqueda y acceso a película. Sin desbordamiento del documento en las vistas principales probadas. La auditoría no cubre proveedor real, contenido de cuentas privadas, todos los estados de administración, Safari, televisor físico ni mando.
