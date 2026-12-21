# Design

## Context

La biblioteca vive en `LibraryComponent`; la selección de sección se conserva en `CatalogViewStateService`. Progreso, descubrimiento Cinemeta, categorías, resultados IPTV, metadatos en español y rutas de ficha ya tienen endpoints y servicios. La primera implementación ya separa Inicio de los catálogos, pero su cabecera genérica y sus filas pequeñas no forman una portada audiovisual reconocible. Los fallos de recomendaciones también desembocan en un vacío sin una recuperación específica.

## Goals / Non-Goals

**Goals:**

- Convertir Inicio en la portada autenticada y en el punto de reunión de progreso y descubrimiento.
- Dar prioridad visual a un título disponible, seguido de «Seguir viendo» y estanterías de películas y series, tomando como referencia la composición amplia de Nuvio y manteniendo la identidad de WalacTV.
- Mantener la portada útil cuando falten imágenes, una fuente de recomendaciones falle o no haya coincidencias disponibles.
- Dejar Películas y Series como superficies previsibles para buscar, filtrar y paginar.
- Restaurar Inicio o el catálogo de origen después de abrir contenido.

**Non-Goals:**

- Añadir un nuevo agregador o cambiar la identidad/grupo de títulos.
- Crear listas editoriales por conjetura: las filas de plataforma salen de categorías de la fuente.
- Cambiar el modelo de progreso, la API o el esquema PostgreSQL.

## Decisions

- Añadir `home` como sección de biblioteca y destino raíz predeterminado. El contexto de navegación validado tiene prioridad: una ficha abierta desde el catálogo debe volver al mismo catálogo y filtros; una ficha abierta desde Inicio vuelve a Inicio.
- Mantener la portada en la carga diferida existente de `LibraryComponent`, reutilizando el mismo shell de navegación y controles. No crear una segunda navegación que diverja en móvil.
- Componer Inicio con una pieza destacada y estanterías horizontales. La escena de uso es una persona eligiendo qué ver en una habitación con luz tenue, desde el sofá o el móvil; conservar el tema oscuro cálido, los tokens y los recursos de marca propios de WalacTV. La referencia a Nuvio afecta a la jerarquía de contenido, sin copiar sus marcas ni recursos.
- Elegir la pieza destacada entre los títulos realmente devueltos por las recomendaciones disponibles. Mostrar título, tipo y una acción explícita para abrir su ficha; utilizar sinopsis en español solo cuando exista en los metadatos actuales. No presentar esta selección como una recomendación personal calculada.
- Solicitar los metadatos existentes únicamente para la pieza destacada, sin retrasar la publicación de las estanterías ni consultar los metadatos de cada cartel. Usar su imagen panorámica cuando esté disponible; si falta o falla, mantener una composición legible con el cartel en su proporción y una superficie de respaldo. No estirar un cartel vertical para simular una panorámica.
- Cargar el progreso local para «Seguir viendo», y pedir a Cinemeta la primera página popular de películas y series. El API actual ya limita resultados y devuelve únicamente títulos con disponibilidad IPTV identificada.
- Presentar «Seguir viendo» antes de las estanterías de descubrimiento, con título, posición o tiempo restante, barra de progreso acotada entre 0 y 100 y acción de retomar. La falta de imagen no puede ocultar el título ni impedir la acción; el registro de progreso actual no exige ampliar la API para añadir carátulas.
- Mostrar los carteles de las estanterías en proporción vertical estable, con el título una sola vez bajo la imagen y sin etiquetas de contenedor MKV/MP4. Las filas se recorren con gesto táctil y teclado; sus acciones y foco permanecen visibles sin depender de hover. Los enlaces a los catálogos conservan un nombre accesible concreto.
- Consultar categorías de películas y series y crear filas Netflix, HBO/Max y tendencias solo cuando el nombre de categoría coincide y devuelve elementos. Combinar títulos de ambos tipos bajo una fila por marca; si no hay resultados, ocultarla.
- Reutilizar la ficha/rutas existentes y conservar el comportamiento actual de «Seguir viendo»: seleccionar un registro busca su título en el catálogo para elegir una versión disponible y reanudar el progreso guardado.
- Retirar las filas de recomendaciones y el bloque «Seguir viendo» del final de Películas, Series y Mi lista. Estas superficies se quedan con su propósito actual.
- Reservar espacio con esqueletos durante la carga inicial. Publicar las filas que sí estén disponibles aunque otra solicitud falle y conservar el progreso de forma independiente. Distinguir el error de carga de una respuesta correcta sin coincidencias: el error ofrece «Reintentar», y el vacío ofrece acceso a Películas y Series. Reintentar repite solo las solicitudes de recomendaciones; no añade un control de actualización o mapeo del proveedor.
- Adaptar la pieza destacada a una composición apilada en móvil y mantener el desplazamiento horizontal dentro de cada fila. Validar 320, 390, 768 y 1440 px, zoom al 200 %, controles táctiles de al menos 44 px, foco visible y movimiento reducido, sin desbordamiento horizontal del documento.

## Risks / Trade-offs

- [Cinemeta no responde] → Mantener el progreso y las filas IPTV verificables; distinguir el error del catálogo sin coincidencias y permitir reintentar las recomendaciones.
- [Falta la panorámica o una imagen falla] → Mantener título y acciones sobre una superficie legible, usar el cartel sin deformarlo y disponer de un respaldo sin imagen.
- [Los metadatos de la pieza destacada llegan tarde] → Publicar primero las estanterías y descartar respuestas que ya no correspondan a la fuente o al título destacado actual.
- [El proveedor no tiene categorías de plataforma] → Omitir esas filas; no etiquetar títulos por heurística.
- [Hay muchos títulos por categoría] → Leer solo la primera página acotada, no cargar el catálogo completo para la portada.
- [La fuente cambia mientras cargan recomendaciones] → Asociar las respuestas al identificador de fuente y descartar respuestas obsoletas.

## Migration Plan

No hay cambios de API, Compose, variables de entorno, dependencias ni esquema PostgreSQL, y no se ejecutan migraciones. La revisión visual requiere reconstruir la web local y comprobar Inicio con datos disponibles, sin progreso, sin imágenes y con errores de recomendaciones. La publicación sigue siendo una acción separada; un push a `origin/main` dispara producción según la verificación de Dokploy del 2026-11-01. Rollback: recuperar la versión anterior de la interfaz conservando los datos de progreso y catálogo.
