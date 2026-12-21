# Integration Health Specification

## Purpose

Comunicar el estado de autorización y sincronización de Trakt mediante hechos observados y permitir recuperarse de errores sin confundirlos con ausencia de configuración.

## Requirements

### Requirement: Estados de integración verificables
Cuenta SHALL distinguir carga, no configurada, desconectada, autorización en curso, conectada, sincronización pendiente, degradada y requiere autorización según hechos disponibles. SHALL indicar cuándo un estado no pudo comprobarse sin presentar ese fallo como desconexión o falta de configuración.

#### Scenario: Fallo al consultar estado
- **WHEN** falla la consulta del estado Trakt
- **THEN** se muestra estado no disponible con reintento y se conserva la última información confirmada como anterior
- **AND** no aparece una acción que afirme que la integración no estaba configurada

### Requirement: Salud remota basada en observación
La integración SHALL distinguir rechazos definitivos de autorización de fallos temporales o límites remotos. SHALL exponer fecha y causa saneada de la última observación útil sin revelar tokens ni afirmar que un token de acceso vencido implica revocación si aún puede renovarse.

#### Scenario: Autorización rechazada
- **WHEN** una operación o renovación recibe un rechazo definitivo de autorización
- **THEN** Cuenta solicita volver a vincular y mantiene el progreso local durable

#### Scenario: Error temporal y recuperación
- **WHEN** Trakt falla temporalmente y luego una operación correcta confirma recuperación
- **THEN** se comunica degradación o pendiente durante el fallo y se recupera el estado confirmado después
