## ADDED Requirements

### Requirement: Finalización cerca del final
El reproductor SHALL considerar completada una película o episodio al llegar al final natural, al entrar en un segmento `outro` fiable durante la segunda mitad o al salir con un progreso igual o superior al 95 %. SHALL marcar el elemento como visto y respetar el orden de guardado final y `stop` de Trakt antes de la decisión de biblioteca sin bloquear la salida más allá del presupuesto existente.

#### Scenario: Salir de un episodio al 95–99 %
- **WHEN** el usuario abandona un episodio con progreso igual o superior al 95 %
- **THEN** el episodio se marca como visto, desaparece de Seguir viendo como progreso y se conserva el siguiente episodio regular validado si existe
- **AND** la salida no espera indefinidamente a la red

#### Scenario: Salir de una película cerca del final
- **WHEN** el usuario abandona una película con progreso igual o superior al 95 %
- **THEN** se marca como vista y deja de aparecer en Seguir viendo
- **AND** no se intenta abrir ni guardar otro contenido

#### Scenario: Episodio sin sucesor seguro
- **WHEN** el episodio termina o se abandona cerca del final y no hay un sucesor regular inequívoco en la misma serie y versión
- **THEN** el episodio actual se marca como visto y no se inventa ni se guarda otro episodio
- **AND** no se reproduce automáticamente otro contenido

### Requirement: Continuación persistida del siguiente episodio
Tras completar un episodio, el sistema SHALL guardar una referencia validada al siguiente episodio regular y exponerla en Seguir viendo como una entrada sin progreso de reproducción falso. La referencia SHALL invalidarse cuando exista progreso real de la serie o del episodio, o tras ocultar, reiniciar o marcar no visto.

#### Scenario: Siguiente episodio en Seguir viendo
- **WHEN** se completa un episodio y existe un siguiente episodio regular autorizado
- **THEN** Seguir viendo muestra una tarjeta de siguiente episodio con la serie, temporada, episodio y título disponibles
- **AND** al activarla se valida el destino exacto y se abre el episodio desde el principio

#### Scenario: Progreso real posterior
- **WHEN** el usuario empieza a reproducir el episodio ofrecido o cualquier episodio de la misma serie
- **THEN** la tarjeta sintética deja de mostrarse y prevalece el progreso real

#### Scenario: Acción de biblioteca sobre el episodio
- **WHEN** el usuario oculta, reinicia o marca no visto el episodio actual o el ofrecido
- **THEN** la referencia al siguiente episodio se elimina y deja de ofrecerse
