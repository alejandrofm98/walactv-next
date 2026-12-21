# Personal Viewing Library Specification

## Purpose

Permitir continuar y organizar películas, episodios y series de la biblioteca privada mediante identidades verificadas y decisiones de visionado persistentes.

## Requirements

### Requirement: Continuidad por destino exacto
Seguir viendo SHALL abrir el destino vigente exacto cuando pueda resolverse por la referencia original o una identidad verificada inequívoca. SHALL distinguir ausencia y ambigüedad, ofreciendo búsqueda o selección explícita sin reproducir contenido por semejanza de título.

#### Scenario: Película o episodio disponible
- **WHEN** una entrada tiene un único destino exacto autorizado en la fuente vigente
- **THEN** Continuar abre su reproducción con el progreso correspondiente y conserva el contexto de retorno

#### Scenario: Versión no resuelta
- **WHEN** la referencia ya no existe o varias versiones impiden elegir inequívocamente
- **THEN** se explica el estado y se ofrece buscar o elegir una versión sin inicio automático

### Requirement: Acciones locales de visionado
La biblioteca SHALL permitir marcar películas y episodios como vistos/no vistos, ocultarlos de Seguir viendo y empezar desde cero. SHALL persistir cada decisión local y mostrar su estado después de recargar.

#### Scenario: Marcar visto u ocultar
- **WHEN** el usuario confirma marcar visto u ocultar una entrada propia
- **THEN** el resultado local persiste tras recarga y la entrada deja de aparecer en Seguir viendo
- **AND** la ficha conserva una forma de consultar y modificar el estado y su sincronización

#### Scenario: Empezar desde cero
- **WHEN** el usuario confirma empezar desde cero
- **THEN** se borra el avance local y el progreso remoto coincidente sin borrar historial Trakt
- **AND** la siguiente reproducción exacta comienza desde el inicio aunque siga existiendo un guardado remoto anterior al procesado
- **AND** el nuevo avance posterior vuelve a conservarse normalmente

#### Scenario: Acción remota pendiente o no aplicable
- **WHEN** no hay vinculación Trakt, falta una identidad exacta o la operación remota todavía no termina
- **THEN** la decisión local queda guardada y la interfaz presenta «No sincronizado», «Pendiente» o «Error» sin anunciar éxito remoto
- **AND** ocultar o reiniciar no solicita quitar registros de historial

### Requirement: Sincronización durable de visionado con Trakt
Con Trakt vinculado e identidad externa exacta, la biblioteca SHALL encolar una intención durable. Visto añade historial; no visto lo quita tras confirmación explícita. Ocultar y reiniciar quitan solo progreso remoto y conservan historial. SHALL mostrar el estado remoto pendiente, confirmado, no aplicable o fallido.

#### Scenario: Marcar visto u ocultar en Trakt
- **WHEN** la acción local de visto u ocultar tiene identidad externa exacta
- **THEN** se añade historial para visto o se borra solo progreso remoto para ocultar

#### Scenario: Confirmar quitar el historial de Trakt
- **WHEN** el usuario marca no visto un título visto
- **THEN** la interfaz confirma que se quitarán los registros de visionado de ese elemento en Trakt
- **AND** al confirmar, se elimina la marca local y se solicita quitar el historial remoto sin borrar el avance ni iniciar reproducción

### Requirement: Acciones de biblioteca ordenadas
Una acción explícita de visionado SHALL prevalecer frente a guardados tardíos de una reproducción iniciada antes de esa acción. Una reproducción nueva posterior SHALL poder generar avance sin reactivar datos antiguos ni modificar la biblioteca de otra cuenta.

#### Scenario: Guardado pendiente tras reiniciar u ocultar
- **WHEN** termina un guardado antiguo después de confirmar reiniciar, visto u ocultar
- **THEN** no revierte la acción ni recupera la posición descartada

### Requirement: Seguimiento de series completas
La biblioteca SHALL permitir seguir y dejar de seguir una serie completa sin guardar individualmente todos sus episodios. SHALL conservar el seguimiento tras recarga y presentar disponibilidad actual, acceso a ficha y continuación conocida usando solo episodios autorizados.

#### Scenario: Serie seguida con episodios conocidos
- **WHEN** una serie seguida tiene un episodio empezado o un siguiente episodio determinable
- **THEN** se ofrece continuar ese episodio con temporada, número y título disponibles

#### Scenario: Serie sin disponibilidad confirmada
- **WHEN** la fuente o los episodios de una serie seguida no están disponibles
- **THEN** se conserva el seguimiento con estado explícito y opción de reintentar, abrir ficha cuando sea posible o dejar de seguir
- **AND** no se inventa el siguiente episodio ni se abre otra serie por nombre
