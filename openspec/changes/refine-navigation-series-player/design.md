# Design

## Context
La biblioteca concentra plantilla y estilos locales; styles.css tiene reglas globales con prioridad. El reproductor ya ofrece controles propios, pistas, conversión y lease. Se conserva su lógica de autorización y progreso.

## Goals / Non-Goals
**Goals:** navegación disponible al desplazar, episodio fácil de identificar, vídeo dominante con controles utilizables.
**Non-Goals:** copiar recursos de Nuvio, añadir proveedores, autoplay, rediseñar API o publicar.

## Decisions
- Dirección cinematográfica sobria: superficies cálidas, acento latón y arte disponible; referencia de organización Nuvio https://orochibraru.com/nuvio-web/docs/showcase.
- Sidebar sticky de altura 100dvh con nav flexible desplazable y pie acotado, en vez de fijar todo el documento. En móvil conservar navegación adaptable existente.
- Ficha ancha con un solo desplazamiento vertical, cierre siempre accesible, episodios sin lista de altura corta anidada y selector de temporada claro. Agrupar información secundaria de versiones sin eliminarla.
- Controles VOD superpuestos dentro de la superficie, sobre un degradado oscuro inferior como referencia funcional del reproductor web de Netflix. El vídeo determina la escena; el dock y el selector de pistas no añaden altura por debajo. Timeline separada de botones, controles transparentes y popover de pistas hacia arriba acotado a la escena. Mantener errores, next episode explícito y estados de conversión. Sin controles inventados para pistas no disponibles.
- Textos de acceso, biblioteca, Cuenta y reproducción limitados a contenido, estado y acción. Conservar errores útiles, etiquetas y atribuciones, retirando prosa decorativa y explicaciones redundantes por petición del usuario.

## Risks / Trade-offs
- Cascada CSS con reglas importantes → probar estilos computados y alturas pequeñas.
- Fullscreen y controles ocultos → probar entrada/salida, foco y pausa; no esconder acciones enfocadas.
- Sin datos reales → usar catálogo sintético y vídeo local, documentar el límite.

## Migration Plan
Solo frontend; build Angular. Revertir imagen web restaura la interfaz previa. Sin cambios de DB ni despliegue autorizado.
