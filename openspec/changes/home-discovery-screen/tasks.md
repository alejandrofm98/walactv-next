# Tasks

## 1. Inicio y navegación

- [x] 1.1 Añadir Inicio a la navegación, establecerlo como destino raíz sin contexto válido y preservar el origen al abrir una ficha; verificar compilación Angular y restauración de estado.

## 2. Portada personalizada

- [x] 2.1 Cargar progreso local, populares Cinemeta de películas/series y categorías IPTV verificadas; verificar que las filas vacías se omiten y las respuestas obsoletas no sustituyen la fuente actual.
- [x] 2.2 Mover recomendaciones a Inicio y retirar «Seguir viendo» y filas promocionales de Películas, Series y Mi lista; verificar que esos catálogos empiezan por búsqueda, filtros y resultados.

## 3. Integración visual

- [x] 3.1 Mostrar «Seguir viendo» con progreso y acceso para retomar; verificar el regreso a Inicio desde recomendación y el regreso a catálogo con sus filtros restaurados.
- [x] 3.2 Adaptar portada y filas horizontales a móvil, ejecutar compilación Angular y validar el sitio local en `127.0.0.1:8081`.

## 4. Revisión de portada cinematográfica

- [x] 4.1 Sustituir la cabecera genérica por una pieza destacada basada en un título disponible, con título, acción de ficha y metadatos españoles cuando existan; cargar su panorámica mediante los endpoints actuales sin retrasar las estanterías y resolver la falta o fallo de imagen con un cartel proporcionado o respaldo legible.
- [x] 4.2 Reforzar la jerarquía de «Seguir viendo» y las estanterías horizontales de películas, series y categorías verificadas, con título único bajo cada cartel, progreso acotado y acciones accesibles mediante teclado y gesto táctil; conservar el regreso a Inicio y los filtros de los catálogos.
- [x] 4.3 Diferenciar esqueletos de carga, fallo parcial, error recuperable y respuesta correcta sin coincidencias; conservar progreso/filas disponibles y añadir reintento exclusivo de recomendaciones y accesos a Películas y Series, sin controles de actualización o mapeo manual.
- [x] 4.4 Compilar Angular y revisar visualmente Inicio local a 320, 390, 768 y 1440 px y zoom al 200 %, con y sin progreso, imágenes ausentes/fallidas y errores de recomendaciones; comprobar foco, controles de 44 px, movimiento reducido y ausencia de desbordamiento horizontal, y registrar las comprobaciones ejecutadas y las limitaciones reales.

### Registro de revisión visual

- `npm run build` completó correctamente; `git diff --check` no detectó errores de formato y OpenSpec validó este cambio en modo estricto.
- Se inspeccionó la Home local a 320, 390, 768 y 1440 px; también se probó un viewport CSS efectivo de 720 px como aproximación a zoom del 200 %. No apareció desbordamiento horizontal del documento. Los carruseles conservan su desplazamiento horizontal interno.
- Con datos simulados se revisaron progreso disponible, carga, error total recuperable, fallo parcial, catálogo vacío e imágenes de cabecera/cartel ausentes o fallidas. El reintento conserva el progreso y las filas que siguen disponibles.
- Se abrió la ficha destacada y se volvió a Inicio: el foco regresó al mismo enlace. Los accesos y controles visibles de Inicio medidos tienen al menos 44 px de alto; movimiento reducido quedó activado y respetado por el navegador.
- La revisión de iconos detectó símbolos SVG con relleno negro por falta de estilo de trazo en Home; se corrigió el estilo común de sus SVG, se reconstruyó el contenedor web local y se confirmó su representación en escritorio y móvil.
- La automatización no controla el zoom de interfaz del navegador; 720 px efectivos sirven como aproximación de reflujo, no como comprobación literal del ajuste «200 %». Los datos de catálogo usados para la inspección visual eran ficticios y no verifican disponibilidad ni metadatos del proveedor real.
