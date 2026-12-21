# Spec Delta

## MODIFIED Requirements

### Requirement: Progreso local para contenido sin identidad externa
El sistema SHALL guardar y consultar progreso local de películas y episodios incluso con Trakt conectado. SHALL distinguir su origen y conservar Trakt como fuente canónica cuando esté disponible para contenido identificado, sin coincidencias por título aproximado ni duplicados por identidad exacta. Un fallo remoto SHALL conservar la lectura local y comunicar la degradación sin presentarla como progreso confirmado por Trakt.

#### Scenario: Película o episodio sin identificar
- **WHEN** un usuario conectado a Trakt pausa y vuelve a abrir contenido sin identidad verificada
- **THEN** conserva su posición local y aparece en Seguir viendo con origen local
- **AND** no envía scrobble con una identidad inventada

#### Scenario: Consulta remota falla
- **WHEN** falla Trakt para contenido identificado
- **THEN** se devuelve el progreso local disponible con su origen y estado remoto degradado
- **AND** se comunica el fallo de sincronización y no se presenta progreso local como respuesta remota satisfactoria
- **AND** el contenido local sin identidad conserva su persistencia

#### Scenario: Recuperación remota
- **WHEN** una consulta posterior obtiene progreso de Trakt correctamente
- **THEN** vuelve a aplicarse la precedencia remota y la combinación por identidad exacta conserva avances locales pendientes sin duplicarlos
