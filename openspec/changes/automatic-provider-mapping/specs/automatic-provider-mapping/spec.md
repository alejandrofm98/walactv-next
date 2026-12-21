# automatic-provider-mapping Specification

## ADDED Requirements

### Requirement: Sincronización periódica

El sistema SHALL comprobar automáticamente el catálogo de cada fuente guardada con una frecuencia de una hora, sin solapar sincronizaciones de una misma cuenta y conservando el último catálogo completo si falla la actualización.

#### Scenario: Inicio y recuperación
- **WHEN** se inicia la API o finaliza una interrupción
- **THEN** el planificador recupera las tareas pendientes y respeta sus próximas fechas y límites.

### Requirement: Identificación automática

El sistema SHALL identificar películas, series y episodios pendientes en segundo plano, conservar progreso durable y reutilizar identidades verificadas sin depender de una sesión web.

#### Scenario: Nuevo contenido
- **WHEN** una sincronización publica contenido nuevo
- **THEN** el sistema encola su identificación y mantiene accesible el catálogo durante el procesamiento.

#### Scenario: Interrupción o límite del proveedor
- **WHEN** la API se reinicia o TMDB responde con limitación temporal
- **THEN** el sistema conserva el progreso y reanuda con límites y tiempos de espera apropiados.

### Requirement: Aislamiento de cuentas

El sistema SHALL conservar las credenciales y disponibilidad por usuario y validar fuente, propietario, identidad y generación antes de realizar llamadas o guardar resultados.

#### Scenario: Fuente eliminada
- **WHEN** se elimina una fuente durante el trabajo
- **THEN** se cancela el trabajo y ninguna operación pendiente vuelve a crear datos de esa fuente.

### Requirement: Proveedor configurado

El sistema SHALL permitir configurar una vez la dirección del proveedor y que cada usuario facilite su usuario y contraseña IPTV.

#### Scenario: Conexión del usuario
- **WHEN** un usuario conecta su cuenta IPTV
- **THEN** el servidor usa la dirección configurada y guarda sus credenciales cifradas de forma independiente.
