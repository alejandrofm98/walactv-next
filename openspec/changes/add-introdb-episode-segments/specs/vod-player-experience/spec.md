# Spec Delta

## MODIFIED Requirements

### Requirement: Siguiente episodio con elección explícita
Al terminar un episodio o al entrar en su tramo de créditos/outro cuando el reproductor conozca ese tramo, el reproductor SHALL ofrecer el siguiente episodio autorizado determinable con temporada, número y título disponibles, junto a volver o cancelar. Durante los créditos previos al fin natural SHALL mostrar una tarjeta superpuesta (en móvil, la tarjeta equivalente bajo el vídeo) con el still del siguiente episodio cuando exista, un respaldo editorial con temporada y código si falta, el código `Txx Exx`, título, temporada/episodio, duración y valoración solo cuando estén disponibles, una cuenta atrás de 8 s y acciones explícitas «Ver ahora», «Volver a la serie» y descartar. La cuenta atrás SHALL avanzar solo mientras el vídeo se reproduce y la tarjeta no esté bajo puntero ni foco de teclado; al agotarse SHALL aceptar el episodio con la misma validación, guardado de avance, `stop` de Trakt, marca de visto y cierre/lease que «Ver ahora». Un fallo de guardado o validación SHALL NOT navegar. SHALL conservar la oferta y el cierre al final natural como respaldo si no hay datos de outro, si falla la consulta temprana o si se descarta la tarjeta temprana.

#### Scenario: Siguiente episodio disponible
- **WHEN** el episodio entra en su outro conocido o termina y existe un sucesor inequívoco en el catálogo de la misma serie y versión
- **THEN** se muestra la tarjeta con el código, título y metadatos conocidos del siguiente episodio y una cuenta atrás pausable de 8 s
- **AND** al agotarse la cuenta atrás o pulsar «Ver ahora» se valida el episodio candidato, se guarda el avance/estado de visto y se cierra la reproducción anterior antes de autorizar la nueva
- **AND** el reproductor no cambia de versión ni salta ambigüedades o especiales

#### Scenario: Cuenta atrás pausada o descartada
- **WHEN** el vídeo está en pausa, la tarjeta recibe puntero o foco de teclado, o la persona pulsa «Ahora no»
- **THEN** la cuenta atrás se detiene y no se navega mientras tanto
- **AND** al descartar la tarjeta el episodio continúa hasta el final natural, donde la oferta sigue disponible como respaldo

#### Scenario: Cambio de versión o fin de serie
- **WHEN** no existe sucesor seguro, el inventario falla o se necesita cambiar versión o idioma
- **THEN** no se ofrece un sucesor temprano y se mantiene volver a la ficha o elegir explícitamente, sin reproducir otra versión en silencio

#### Scenario: Fallo al guardar o validar al aceptar
- **WHEN** falla el guardado de visto o la validación del candidato al aceptar la oferta
- **THEN** no se navega al siguiente episodio y se permite reintentar desde la oferta inferior sin perder el episodio actual

## ADDED Requirements

### Requirement: Marcas de resumen, intro y créditos en la línea de tiempo
El reproductor de episodios SHALL consultar los segmentos de forma asíncrona tras abrir la reproducción y, cuando existan resumen, intro u outro válidos y duración conocida, SHALL marcar los tramos proporcionalmente en la línea de tiempo con un resumen accesible. Las marcas SHALL ser decorativas, no interceptar el control de rango y descartar respuestas tardías de otro playback o ruta.

#### Scenario: Episodio con resumen, intro y outro
- **WHEN** el episodio abierto recibe segmentos `ready` con resumen, intro u outro válidos
- **THEN** la línea de tiempo muestra marcas diferenciadas para resumen (arena), intro (coral) y créditos (menta) ajustadas a la duración y un resumen accesible
- **AND** la reproducción, búsqueda y controles existentes funcionan igual

#### Scenario: Respuesta tardía o sin segmentos
- **WHEN** la consulta devuelve `empty`/`unavailable`, falla o llega después de cambiar de episodio o versión
- **THEN** no se muestran marcas ni acciones de salto de la respuesta obsoleta o ausente

### Requirement: Avisos temporales de resumen e intro
Mientras la posición lógica del episodio esté dentro de un segmento válido de resumen o intro, el reproductor SHALL ofrecer una píldora superpuesta «Saltar resumen» o «Saltar intro» con anillo de progreso y segundos restantes, visible durante un máximo de 7 s. El aviso SHALL pausarse con el vídeo en pausa, al pasar el puntero o al recibir foco de teclado, ocultarse al agotarse o al salir del tramo y volver a armarse al entrar de nuevo o al buscar explícitamente dentro del tramo. Al pulsarlo SHALL avanzar al fin del segmento acotado a la duración mediante la búsqueda o conversión existente sin crear un playback ni lease nuevos. SHALL ocultarse o deshabilitarse durante carga, fallo, fin natural, petición de toque o conversión ocupada, sin afectar Live ni películas.

#### Scenario: Saltar resumen o intro durante la reproducción
- **WHEN** la reproducción de un episodio entra en el resumen o la intro conocidos y la persona pulsa el aviso
- **THEN** la posición avanza al fin del segmento mediante la búsqueda o conversión existente sin crear un playback ni lease nuevos
- **AND** si el fin del resumen coincide con el inicio de la intro se muestra el aviso de intro correspondiente

#### Scenario: Aviso ignorado, pausado o reactivado
- **WHEN** el aviso permanece visible sin interacción, se pausa el vídeo o se deja el puntero/foco encima
- **THEN** la cuenta de 7 s se detiene y el aviso desaparece al agotarse o al salir del tramo
- **AND** al volver a entrar en el tramo o buscar dentro de él el aviso se reactiva con el tiempo completo

#### Scenario: Intro en conversión ocupada
- **WHEN** hay una conversión en curso o el reproductor está fallando
- **THEN** el aviso no inicia otra conversión ni altera la recuperación existente

### Requirement: Oferta de siguiente episodio al entrar en créditos
Al cruzar el inicio del outro conocido de un episodio, el reproductor SHALL consultar la continuación de forma silenciosa una sola vez por playback y, solo si hay un sucesor concreto, mostrar la tarjeta de siguiente episodio con una acción superpuesta visible también en pantalla completa. SHALL resolver el still y los datos extendidos del episodio mediante la metadata de temporada existente de forma asíncrona, sin bloquear ni mostrar carga, y usar un respaldo editorial si falta la imagen o falla la metadata. El cierre y la navegación SHALL conservar las reglas de lease y progreso.

#### Scenario: Entrada en créditos con sucesor
- **WHEN** la reproducción alcanza el inicio del outro y la continuación devuelve un episodio listo
- **THEN** aparece la tarjeta de siguiente episodio con still o respaldo, código, título, temporada/episodio y metadatos conocidos, sin mover el foco automáticamente
- **AND** durante los créditos el vídeo no se detiene solo y la tarjeta sigue disponible en pantalla completa

#### Scenario: Imagen o metadata no disponibles
- **WHEN** la metadata de temporada falla, tarda o el episodio no tiene still
- **THEN** la tarjeta aparece igualmente con el respaldo editorial de temporada y código y el resto de datos disponibles del episodio
- **AND** la respuesta tardía de otro episodio o playback se descarta

#### Scenario: Fin de serie o continuación no disponible
- **WHEN** la continuación devuelve fin, ambigüedad, indisponibilidad o error al entrar en créditos
- **THEN** no se muestra una oferta temprana ni un mensaje bloqueante durante los créditos
- **AND** al terminar el vídeo se mantiene el comportamiento existente de fin de episodio
