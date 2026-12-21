# Spec Delta

## ADDED Requirements

### Requirement: Siguiente episodio con elección explícita
Al terminar un episodio, el reproductor SHALL ofrecer el siguiente episodio autorizado determinable con temporada, número y título disponibles, junto a volver o cancelar. SHALL esperar una acción explícita y preservar las reglas actuales de progreso, cierre de medios y lease antes de abrirlo.

#### Scenario: Siguiente episodio disponible
- **WHEN** termina un episodio y existe un sucesor inequívoco en el catálogo de la misma serie y versión
- **THEN** se muestra una acción para abrirlo sin reproducción automática ni cuenta atrás obligatoria
- **AND** aceptar cierra la reproducción anterior y autoriza una nueva antes de pedir medios

#### Scenario: Cambio de versión o fin de serie
- **WHEN** no existe sucesor seguro, el inventario falla o se necesita cambiar versión o idioma
- **THEN** se ofrece volver a la ficha o elegir explícitamente y no se reproduce otra versión en silencio
