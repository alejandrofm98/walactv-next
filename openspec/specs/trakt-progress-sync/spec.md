# Trakt Progress Sync Specification

## Purpose

Conservar el avance sin identidad externa y comunicar de forma veraz el estado de sincronización Trakt durante fallos o actualizaciones del catálogo.

## Requirements

### Requirement: Progreso local para contenido sin identidad externa
El sistema SHALL guardar y consultar progreso local de películas y episodios sin identidad externa verificada incluso con Trakt conectado. SHALL distinguir su origen y conservar Trakt como fuente canónica del contenido identificado, sin coincidencias por título aproximado ni duplicados por identidad exacta.

#### Scenario: Película o episodio sin identificar
- **WHEN** un usuario conectado a Trakt pausa y vuelve a abrir contenido sin identidad verificada
- **THEN** conserva su posición local y aparece en Seguir viendo con origen local
- **AND** no envía scrobble con una identidad inventada

#### Scenario: Consulta remota falla
- **WHEN** falla Trakt para contenido identificado
- **THEN** se comunica el fallo de sincronización y no se presenta progreso local como respuesta remota satisfactoria
- **AND** el contenido local sin identidad conserva su persistencia

### Requirement: Resultado remoto observable
El sistema SHALL distinguir un scrobble enviado, uno omitido por no aplicar, uno pendiente durable y un fallo sin persistencia. Un fallo de tokens, almacenamiento, red o proveedor SHALL producir un resultado accionable y saneado, sin detener los medios ni impedir salir.

#### Scenario: Timeout o rechazo remoto
- **WHEN** falla el envío de pausa o fin a Trakt por timeout, autenticación remota o error del proveedor
- **THEN** la API no devuelve 204 como si se hubiera enviado correctamente
- **AND** la interfaz informa que el avance no se sincronizó

### Requirement: Avance remoto pendiente durable
El sistema SHALL persistir el último avance identificado antes de intentar enviarlo a Trakt y conservarlo tras fallos o reinicio. SHALL reintentar con límites, deduplicar eventos locales y evitar que versiones antiguas reemplacen las nuevas. SHALL distinguir pendiente de sincronizado y no prometer entrega exactamente una vez cuando la respuesta remota sea ambigua.

#### Scenario: Proveedor no disponible y reinicio
- **WHEN** una pausa o salida se acepta localmente pero Trakt falla y la API reinicia
- **THEN** el avance permanece pendiente y se recupera para reintento tras restaurar el proveedor
- **AND** la interfaz indica pendiente sin presentarlo como progreso confirmado por Trakt

#### Scenario: Respuesta ambigua y eventos repetidos
- **WHEN** se repite un evento local o se pierde la respuesta a una finalización remota
- **THEN** la cola coalesce eventos del mismo playback, reintenta con entrega al menos una vez y permite duplicación remota si el timeout fue ambiguo
- **AND** una posición posterior sustituye el pendiente anterior sin ser sobrescrita por su respuesta tardía
- **AND** la interfaz no afirma entrega exactamente una vez

#### Scenario: Integración no aplicable
- **WHEN** no hay cuenta vinculada o identidad verificada
- **THEN** la omisión no se muestra como una sincronización realizada ni como un fallo remoto

### Requirement: Identidad estable durante actualización del catálogo
El sistema SHALL resolver identidades y progreso contra la última generación publicada disponible durante una actualización o fallo de sincronización, validando propietario, fuente y vigencia de la identidad. SHALL excluir generaciones incompletas y fuentes eliminadas.

#### Scenario: Sincronización en curso o fallida
- **WHEN** existe una generación publicada y una actualización cambia el estado a syncing o error
- **THEN** siguen funcionando las coincidencias exactas para películas, series y episodios de la generación publicada
- **AND** no se usa contenido parcial de la generación en construcción

#### Scenario: Fuente eliminada
- **WHEN** la fuente desaparece mientras se resuelve una identidad
- **THEN** el resultado pendiente no habilita reproducción ni vuelve a crear datos de la fuente
