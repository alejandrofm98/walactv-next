# Spec Delta

## Purpose

Mantener la reproducción en directo continua ante suspensión, cortes temporales o leases vencidos, con recuperación acotada y configuración HLS estable.

## ADDED Requirements

### Requirement: Lease renovado por actividad de medios
El servidor SHALL renovar el lease del playback al recibir heartbeat o una petición de medios autorizada, con un margen de 90 segundos acotado por el vencimiento absoluto de sesión y fuente. Un playback vencido SHALL responder 404 y el reproductor SHALL reabrir la reproducción sin consumir el presupuesto de recuperación.

#### Scenario: Petición de medios mantiene vivo el directo
- **WHEN** un directo activo sigue descargando manifiesto o segmentos aunque el heartbeat se retrase por una pestaña suspendida
- **THEN** el lease sigue vigente y las peticiones no reciben 404
- **AND** al detenerse la actividad o cerrarse la reproducción el lease vence y libera la conexión

#### Scenario: El medio responde 404 por lease vencido
- **WHEN** una petición de medios devuelve 404/410 por playback vencido durante un directo
- **THEN** el reproductor solicita la reapertura autorizada del playback sin gastar intentos de recuperación
- **AND** no abre dos medios simultáneos

### Requirement: Recuperación tolerante y acotada
El reproductor SHALL recuperar cortes de red o medios con 4 intentos por ventana de 180 segundos, backoff creciente con jitter, un solo intento en vuelo hasta observar avance o timeout, y reinicio del presupuesto tras 30 segundos de avance estable. Al volver de segundo plano SHALL conceder una gracia antes de declarar señal detenida. Al agotar intentos SHALL probar como máximo dos variantes disponibles del mismo evento antes de mostrar el error accionable.

#### Scenario: Cortes intermitentes con recuperación
- **WHEN** un canal se corta y vuelve a avanzar varias veces en menos de dos minutos
- **THEN** no se repiten intentos solapados y el presupuesto se renueva tras 30 s de avance
- **AND** si otra variante del evento está disponible se intenta antes de rendirse

#### Scenario: Multivista ante error fatal
- **WHEN** un recuadro de Multivista sufre un error fatal temporal
- **THEN** reintenta con el mismo presupuesto acotado y vuelve a abrir el canal
- **AND** si se agota muestra el error con Reintentar y Elegir otro

### Requirement: Configuración HLS orientada a continuidad
El reproductor y Multivista SHALL compartir una configuración HLS con buffer ampliado, límite de latencia máxima, calidad limitada al tamaño del reproductor y reintentos reducidos, sin multiplicar los del proxy. El proxy SHALL limitar reintentos, cabeceras y cuerpo inactivo, cancelar al cliente y probar las IPs públicas validadas hasta conectar.

#### Scenario: Red lenta o proveedor irregular
- **WHEN** el proveedor tarda o corta un segmento
- **THEN** hls.js dispone de más margen de buffer y un límite de latencia que evita quedarse fuera de la ventana
- **AND** el proxy no encadena reintentos indefinidos ni mantiene conexiones inactivas
