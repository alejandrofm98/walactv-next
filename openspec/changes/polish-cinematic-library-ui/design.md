# Design

## Context

WalacTV es una aplicación Angular standalone con tres rutas diferidas: acceso, un shell común para Inicio, directo, películas, series, lista guardada, cuenta, fuente, fichas y episodios, y el reproductor. La biblioteca reúne muchas secciones y estilos locales en un componente; `styles.css` contiene varias capas de ajustes. El registro de producto define una identidad cálida, oscura y editorial de cine en casa. El usuario ha señalado específicamente que «Seguir viendo» se ve débil.

La tarjeta de progreso actual es una fila genérica con icono y texto repetido. Aunque se pulse, filtra el catálogo en vez de abrir directamente una ruta de reproducción. El progreso procede de Trakt cuando está conectado y de la aplicación en los demás casos. La interfaz debe conservar ese origen y el flujo actual de búsqueda y continuación.

## Goals / Non-Goals

Objetivos:
- Hacer visible y útil el progreso actual con una barra clara y una acción que describa correctamente la búsqueda en catálogo.
- Unificar el lenguaje visual y los iconos de todas las vistas y estados existentes.
- Mantener una interfaz intencional en escritorio, tablet, móvil, 320 px CSS y zoom del 200 %.
- Conservar funciones, contenido, idiomas, nombres accesibles, teclado/foco y datos de usuario.

Fuera de alcance:
- Copiar la marca o las pantallas de Nuvio, Stremio o Netflix.
- Añadir recomendaciones, imágenes o llamadas de backend solo para decorar el progreso.
- Cambiar la selección de progreso Trakt/local, reproducción, consultas, rutas, preferencias o proveedor.
- Añadir fuentes remotas, dependencias visuales grandes, consultas de metadatos o carteles generados.

## Decisions

### WalacTV visual language

Mantener las superficies cálidas casi negras, las acciones en latón apagado y el coral moderado para el directo. El arte seguirá siendo la fuente principal de color. Usar el logo, favicon y conjunto SVG locales de WalacTV; normalizar iconos con el estilo lineal existente y conservar nombres accesibles. No añadir resplandores, paneles de cristal, gradientes decorativos ni microetiquetas que compitan con el contenido. Reducir reglas duplicadas donde sea práctico y dejar los ajustes en una capa de estilos reconocible y mantenible.

### Continue watching

Usar una fila horizontal de tarjetas con imagen. Resolverla solo entre elementos ya cargados de Inicio/catálogo por clave de contenido o coincidencia segura de título/tipo; no hacer una solicitud por entrada. Si no hay imagen coincidente, mostrar un recurso local deliberado con icono del tipo. Mostrar el título una vez, el episodio cuando corresponda, el progreso restante/visto y una barra visible. La acción debe decir «Buscar en catálogo» (traducido) porque `resume()` filtra el catálogo y no inicia la reproducción. La tarjeta debe funcionar con teclado, ajuste de desplazamiento y sin hover. No inventar progreso ni cambiar si los datos son de Trakt o locales.

### Whole-site hierarchy

 - Shell: identidad estable de sección, espaciado coherente, estado activo reconocible, acciones claras para cuenta/fuente y navegación móvil visible sin controles diminutos.
- Inicio: cabecera, portada destacada cuando exista, progreso en curso y después estanterías de recomendaciones. Si no hay portada, el progreso aparece inmediatamente tras la cabecera. Tarjetas y encabezados comparten ritmo; imágenes ausentes conservan una alternativa deliberada.
 - Directo: mantener la cuadrícula de tarjetas que prefiere el usuario. Contener logos, separar canales de carteles VOD y hacer legibles el estado y la acción.
 - Películas/series: proporción común de cartel, título legible, metadatos concisos, barra de controles alineada y estados claros de filtros/paginación.
 - Fichas/episodios: jerarquía legible, tratamiento estable de cartel/fondo, controles de temporada y episodios que no desbordan móviles estrechos.
 - Cuenta, fuente y lista guardada: campos coherentes, mensajes de estado claros, integraciones agrupadas y estados vacíos/error moderados.
 - Reproductor: conservar composiciones distintas para directo y VOD, prioridad del vídeo, retorno claro y controles existentes; no añadir controles sin soporte.

### Responsive and accessible behavior

Usar CSS grid/flex que se encoja sin desplazamiento horizontal del documento. Mantener controles de al menos 44 px CSS, foco visible frente a superficies próximas, etiquetas persistentes, títulos accesibles completos y acciones visibles en anchuras táctiles. Respetar zonas seguras y movimiento reducido. Los estados de carga/error/vacío conservan su función e indican qué acción sigue.

## Verification

Usar únicamente una fixture sintética local para revisar lo visual; no mostrar credenciales ni URLs de origen y no solicitar datos al proveedor. Revisar acceso y vistas autenticadas a 1440×900, 768 px, 390×844, 320×740 y zoom del 200 % cuando lo permita el navegador. Inspeccionar Inicio con progreso, tarjetas de directo, cuadrículas de carteles y fichas/episodios; comprobar cuenta, fuente y reproductor para controles comunes. Revisar foco, movimiento reducido y que no haya desbordamiento horizontal. Ejecutar la build de Angular y `git diff --check`. No ejecutar la batería automatizada salvo petición. Anotar las vistas autenticadas inaccesibles y límites de la fixture.
