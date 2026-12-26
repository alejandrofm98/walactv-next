# Spec Delta

## MODIFIED Requirements

### Requirement: Siguiente episodio con elección explícita
Al terminar un episodio o al entrar en su tramo de créditos/outro cuando el reproductor conozca ese tramo, el reproductor SHALL ofrecer el siguiente episodio autorizado determinable con temporada, número y título disponibles, junto a volver o cancelar. SHALL esperar una acción explícita y preservar las reglas actuales de progreso, marca de visto, scrobble, cierre de medios y lease antes de abrirlo. SHALL conservar la oferta y el cierre al final natural como respaldo si no hay datos de outro o la consulta temprana falla.

#### Scenario: Siguiente episodio disponible
- **WHEN** termina un episodio o entra en su outro conocido y existe un sucesor inequívoco en el catálogo de la misma serie y versión
- **THEN** se muestra una acción para abrirlo sin reproducción automática ni cuenta atrás obligatoria
- **AND** aceptar valida el episodio candidato, guarda la decisión de visto y cierra la reproducción anterior antes de autorizar una nueva

#### Scenario: Cambio de versión o fin de serie
- **WHEN** no existe sucesor seguro, el inventario falla o se necesita cambiar versión o idioma
- **THEN** no se ofrece un sucesor temprano y se mantiene volver a la ficha o elegir explícitamente, sin reproducir otra versión en silencio

#### Scenario: Oferta temprana descartada o fallo al guardar
- **WHEN** la oferta mostrada al entrar en créditos se descarta o falla el guardado de visto al aceptarla
- **THEN** el episodio actual continúa hasta el final natural y el flujo de fin sigue disponible
- **AND** si falla el guardado no se navega al siguiente episodio y se permite reintentar

## ADDED Requirements

### Requirement: Marcas de intro y créditos en la línea de tiempo
El reproductor de episodios SHALL consultar los segmentos de forma asíncrona tras abrir la reproducción y, cuando existan intro u outro válidos y duración conocida, SHALL marcar ambos tramos proporcionalmente en la línea de tiempo con un resumen accesible. Las marcas SHALL ser decorativas, no interceptar el control de rango y descartar respuestas tardías de otro playback o ruta.

#### Scenario: Episodio con intro y outro
- **WHEN** el episodio abierto recibe segmentos `ready` con intro y outro
- **THEN** la línea de tiempo muestra marcas diferenciadas para intro y créditos ajustadas a la duración y un resumen accesible
- **AND** la reproducción, búsqueda y controles existentes funcionan igual

#### Scenario: Respuesta tardía o sin segmentos
- **WHEN** la consulta devuelve `empty`/`unavailable`, falla o llega después de cambiar de episodio o versión
- **THEN** no se muestran marcas ni acciones de salto de la respuesta obsoleta o ausente

### Requirement: Salto explícito de la intro
Mientras la posición lógica del episodio esté dentro de la intro conocida, el reproductor SHALL ofrecer una acción superpuesta «Saltar intro» que avance al fin del segmento acotado a la duración, conservando el mismo playback, lease y progreso. SHALL ocultarla o deshabilitarla durante carga, fallo, fin natural, conversión ocupada o fuera del tramo, sin afectar Live ni películas.

#### Scenario: Saltar intro durante reproducción
- **WHEN** la reproducción de un episodio entra en la intro conocida y la persona pulsa «Saltar intro»
- **THEN** la posición avanza al fin de la intro mediante la búsqueda o conversión existente sin crear un playback ni lease nuevos
- **AND** la acción desaparece al salir del tramo y vuelve a aparecer si se rebobina dentro de la intro

#### Scenario: Intro en conversión ocupada
- **WHEN** hay una conversión en curso o el reproductor está fallando
- **THEN** la acción no inicia otra conversión ni altera la recuperación existente

### Requirement: Oferta de siguiente episodio al entrar en créditos
Al cruzar el inicio del outro conocido de un episodio, el reproductor SHALL consultar la continuación de forma silenciosa una sola vez por playback y, solo si hay un sucesor concreto, mostrar la oferta de siguiente episodio con una acción superpuesta visible también en pantalla completa. No SHALL mostrar carga, mover el foco ni reproducir automáticamente; el cierre y la navegación SHALL conservar las reglas de lease y progreso.

#### Scenario: Entrada en créditos con sucesor
- **WHEN** la reproducción alcanza el inicio del outro y la continuación devuelve un episodio listo
- **THEN** aparece la oferta de siguiente episodio con acciones explícitas para verlo, volver o cancelar
- **AND** durante los créditos sigue disponible la acción superpuesta de siguiente episodio y el vídeo no se detiene solo

#### Scenario: Fin de serie o continuación no disponible
- **WHEN** la continuación devuelve fin, ambigüedad, indisponibilidad o error al entrar en créditos
- **THEN** no se muestra una oferta temprana ni un mensaje bloqueante durante los créditos
- **AND** al terminar el vídeo se mantiene el comportamiento existente de fin de episodio
