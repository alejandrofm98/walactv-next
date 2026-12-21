# Spec Delta

## ADDED Requirements

### Requirement: Progreso consultado con coste acotado
La consulta de progreso SHALL resolver estados y destinos de películas y episodios con un número acotado de consultas y sin escanear el JSONB completo de todos los episodios cacheados por petición. SHALL conservar el origen local/Trakt, la deduplicación por identidad exacta, el fallback degradado y los campos de la respuesta existente.

#### Scenario: Historial grande
- **WHEN** una cuenta tiene muchas entradas de progreso y series cacheadas
- **THEN** la consulta usa un número acotado de consultas y no recorre episodios de series no relacionadas con las claves solicitadas
- **AND** las posiciones, estados y destinos devueltos coinciden con los actuales

#### Scenario: Fallo remoto y duplicados
- **WHEN** Trakt falla o dos versiones comparten título pero no identidad exacta
- **THEN** el progreso local disponible se devuelve etiquetado con su origen y estado degradado
- **AND** no se fusionan entradas por título aproximado ni se inventan identidades
