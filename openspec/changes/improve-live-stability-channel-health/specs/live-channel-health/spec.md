# Spec Delta

## Purpose

Ocultar temporalmente los canales en directo que fallan de forma reiterada sin sondeos masivos ni ocultar canales por una caída global o un fallo del cliente.

## ADDED Requirements

### Requirement: Salud pasiva por canal
El sistema SHALL registrar por fuente y canal solo fallos confirmados del proveedor observados en peticiones de medios y éxitos de segmentos o archivos, con coalescencia de 15 segundos. Dos fallos consecutivos sin éxito SHALL poner el canal en cuarentena temporal de 6 horas; un éxito posterior SHALL limpiar la cuarentena. Si en 2 minutos fallan 8 canales distintos de la misma fuente SHALL considerarse caída global y no ocultar canales.

#### Scenario: Canal roto de forma reiterada
- **WHEN** un canal en directo recibe dos ráfagas separadas de fallos confirmados del proveedor
- **THEN** queda en cuarentena y se excluye por defecto de las listas de directo
- **AND** al reproducirse correctamente un segmento o archivo se limpia la cuarentena

#### Scenario: Fallo del cliente o caída global
- **WHEN** el cliente cierra la petición o fallan muchos canales distintos a la vez
- **THEN** no se marca en cuarentena a los canales por ese motivo

### Requirement: Filtro y visibilidad de canales con problemas
`GET /sources/{id}/items` SHALL aceptar `includeHidden=1` solo para `type=live`. Por defecto SHALL excluir canales en cuarentena del catálogo, guía, lista del reproductor y selector de Multivista; con el parámetro SHALL incluirlos marcados con `health:"degraded"`. El catálogo SHALL ofrecer el conmutador «Mostrar con problemas» cuando la API anuncie `live-channel-health`, y las variantes agrupadas SHALL ordenar las sanas antes que las degradadas.

#### Scenario: Catálogo oculta canales caídos
- **WHEN** un canal está en cuarentena y la persona abre Directo sin activar el conmutador
- **THEN** el canal no aparece en la página ni en la guía
- **AND** al activar «Mostrar con problemas» aparece marcado como «Con problemas»

#### Scenario: Compatibilidad con API anterior
- **WHEN** la API no anuncia `live-channel-health`
- **THEN** la web no muestra el conmutador y el catálogo funciona como antes

### Requirement: Persistencia acotada de salud
La salud SHALL persistirse de forma aditiva en PostgreSQL con borrado en cascada al eliminar la fuente y limpieza de registros antiguos, sin bloquear el proxy de medios ni depender de sondeos masivos.

#### Scenario: Reinicio de la API
- **WHEN** la API se reinicia tras marcar un canal en cuarentena
- **THEN** el catálogo sigue ocultándolo y una reproducción correcta posterior limpia la cuarentena
