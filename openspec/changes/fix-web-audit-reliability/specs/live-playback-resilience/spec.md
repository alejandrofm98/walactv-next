# Spec Delta

## Purpose

Mantener la televisión en directo utilizable ante cortes temporales y conservar un diagnóstico seguro que permita distinguir transporte, sesión y decodificación sin multiplicar conexiones de la cuenta.

## ADDED Requirements

### Requirement: Último fallo de medios conservado
El sistema SHALL conservar durante el playback el último fallo de transporte con fecha, causa y código HTTP saneados aunque solicitudes posteriores funcionen. El diagnóstico SHALL excluir credenciales, URLs privadas, cabeceras, cuerpos de medios y mensajes remotos sin sanear.

#### Scenario: Fallo seguido de un manifiesto correcto
- **WHEN** una solicitud de medios falla y después se recibe un manifiesto válido
- **THEN** el diagnóstico mantiene el último fallo y distingue su fecha del estado de la solicitud actual
- **AND** otra cuenta no puede consultar ese diagnóstico

### Requirement: Recuperación acotada del directo
El reproductor SHALL detectar un directo que no avanza cuando debería reproducirse y recuperar fallos temporales de transporte o medios con un presupuesto finito. SHALL mostrar Conectando, Reproduciendo, Recuperando o Sin señal según hechos observados y terminar en un error accionable si agota la recuperación.

#### Scenario: Segmento o manifiesto falla con sesión activa
- **WHEN** el directo deja de avanzar tras un error temporal mientras la sesión sigue válida
- **THEN** se intenta recuperar el borde de directo y vuelve a avanzar al restaurarse el flujo
- **AND** no rebobina deliberadamente a contenido ya reproducido ni queda esperando indefinidamente

#### Scenario: Pausa o stream defectuoso persistente
- **WHEN** la persona pausa voluntariamente o persiste un fallo de decodificación
- **THEN** la pausa no dispara recuperación y un fallo persistente termina con reintento y salida disponibles
- **AND** no se identifica un códec por un código genérico de decodificación ni se promete compatibilidad universal

### Requirement: Latido y reanudación sin bloqueo
Los heartbeats SHALL tener tiempo y concurrencia acotados. Volver de una suspensión o recuperar la red SHALL reconciliar el playback activo y permitir su recuperación si la sesión y fuente siguen autorizadas. Logout, eliminación de fuente, salida y denegación definitiva SHALL impedir reabrir medios.

#### Scenario: Red interrumpida más que el lease
- **WHEN** se restablece la red tras una interrupción que hizo vencer el playback y la selección sigue activa y autorizada
- **THEN** se cierra o confirma ausente el playback anterior antes de abrir uno nuevo y la UI informa que está recuperando
- **AND** un heartbeat que no responde no bloquea todos los siguientes

#### Scenario: Revocación durante una recuperación
- **WHEN** se sale del reproductor o deja de ser válida la sesión o fuente mientras hay recuperación pendiente
- **THEN** se cancelan las operaciones y ninguna respuesta tardía abre otro stream

### Requirement: Un solo medio durante recuperación y cambio
La recuperación y el cambio de canal SHALL detener las peticiones anteriores y confirmar su cierre antes de solicitar otro playback. SHALL respetar el límite de conexiones de la cuenta y mantener la navegación de salida utilizable cuando el cierre remoto no se confirma.

#### Scenario: Cambios rápidos o cierre lento
- **WHEN** se realizan diez cambios de canal o la API no confirma el cierre
- **THEN** nunca se abren dos medios por esta interfaz y se comunica el cierre pendiente antes de otro intento
- **AND** salir detiene inmediatamente el vídeo, audio y nuevas solicitudes del cliente
