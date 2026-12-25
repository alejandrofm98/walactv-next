# Spec Delta

## Purpose

Completar la experiencia de navegación y reproducción de WalacTV con preferencias persistentes, guía TV enriquecida, Multivista 2×2 y Picture-in-Picture, manteniendo los contratos y límites existentes.

## ADDED Requirements

### Requirement: Multivista 2×2 de canales en directo
La aplicación SHALL ofrecer una vista `/multivista` autenticada con cuatro recuadros capaces de reproducir hasta cuatro canales en directo de la fuente activa, con selección de canal por recuadro, búsqueda de canales, audio exclusivo del recuadro activo, pantalla completa por recuadro y cierre de cada reproducción al quitarla, reemplazarla o abandonar la vista.

#### Scenario: Elegir varios canales
- **WHEN** una persona añade canales a dos o más recuadros
- **THEN** cada recuadro abre su propio playback autorizado, solo el recuadro activo suena y los canales ya colocados aparecen deshabilitados en el selector
- **AND** al salir de la vista se cierran todos los playbacks abiertos

#### Scenario: Límite de conexiones del proveedor
- **WHEN** el proveedor rechaza una conexión simultánea por `max_connections`
- **THEN** el recuadro afectado muestra un error recuperable con opciones de reintentar o elegir otro canal
- **AND** los recuadros ya establecidos siguen funcionando

### Requirement: Picture-in-Picture del reproductor
El reproductor SHALL mostrar una acción de Picture-in-Picture cuando el navegador la soporte y SHALL activar o desactivar la ventana flotante nativa del vídeo en curso sin alterar la reproducción.

#### Scenario: Navegador compatible
- **WHEN** la persona pulsa Picture-in-Picture durante una reproducción de VOD o directo
- **THEN** el vídeo pasa a la ventana flotante nativa y puede volver a integrarse desde el mismo control

#### Scenario: Navegador sin soporte
- **WHEN** el navegador no expone Picture-in-Picture
- **THEN** el botón no se muestra y la reproducción no cambia

## MODIFIED Requirements

### Requirement: Guía privada basada en datos reales
Directo SHALL mostrar programa actual, siguiente y la lista de programas válidos devuelta por el proveedor cuando esté disponible, y SHALL usar esa información para la tarjeta «Ahora» y la guía en línea de tiempo sin fabricar programación ausente.

#### Scenario: Guía con varios programas
- **WHEN** el proveedor devuelve varios programas válidos para un canal
- **THEN** la guía TV dibuja sus bloques en el eje horario, resalta el programa en curso y marca la hora actual
- **AND** los programas fuera de la ventana visible o de la caché acotada no se inventan

### Requirement: Consulta de guía acotada
La guía SHALL limitar tiempo, respuesta, entradas, frecuencia y caché por fuente y canal, y SHALL servir la guía por lotes con un máximo de 24 IDs, 8 canales sin caché por petición y un presupuesto total de 8 s, compartiendo los límites por usuario y cuenta con la guía individual.

#### Scenario: Lote parcial por límite del proveedor
- **WHEN** se piden más guías de las permitidas o el proveedor no responde a tiempo para algún canal
- **THEN** la respuesta incluye las guías disponibles y omite el resto sin fallar la rejilla
- **AND** el cliente respeta un tiempo de espera antes de volver a pedir más guías

### Requirement: Preferencias de navegación persistidas
La aplicación SHALL recordar por usuario en el dispositivo la vista de canales, el orden de cada sección del catálogo y la sección inicial elegida, y SHALL aplicar la sección inicial solo en la primera carga de la ruta raíz cuando exista una única fuente activa.

#### Scenario: Preferencias tras recargar
- **WHEN** una persona elige vista Lista, orden Z-A en Directo y sección inicial Películas y vuelve a iniciar sesión en el mismo navegador
- **THEN** el catálogo de Directo usa la vista y el orden guardados, y la ruta raíz abre Películas una sola vez

### Requirement: Categorías en mosaico con recuento
El catálogo SHALL ofrecer un selector de grupos/categorías en mosaico con búsqueda cuando haya muchas, orden alfabético opcional y el recuento de elementos por categoría cuando la API lo proporcione.

#### Scenario: Recuento y orden
- **WHEN** la API devuelve categorías con `count`
- **THEN** cada recuadro muestra su número de canales o títulos y el mosaico puede ordenarse de A a Z sin perder el filtro activo
