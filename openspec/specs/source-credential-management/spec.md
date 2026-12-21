# Source Credential Management Specification

## Purpose

Permitir conocer el estado de la fuente privada y renovar las credenciales de la misma cuenta IPTV conservando su identidad y catálogo publicado.

## Requirements

### Requirement: Estado útil de la fuente
Cuenta SHALL mostrar la última sincronización correcta, la próxima prevista cuando exista y el estado actual de la fuente, con errores saneados y acciones recuperables. SHALL distinguir una fecha desconocida de una sincronización correcta y conservar la última información confirmada ante un fallo temporal.

#### Scenario: Sincronización fallida con catálogo anterior
- **WHEN** falla la actualización de una fuente que tiene catálogo publicado
- **THEN** se muestra el error y reintento junto a la última sincronización correcta y se conserva la navegación del catálogo

### Requirement: Renovación de credenciales de la misma cuenta
El propietario SHALL poder validar y actualizar las credenciales de su misma cuenta IPTV sin borrar fuente, catálogo ni referencias privadas. Una cuenta diferente SHALL requerir sustitución explícita y no heredará silenciosamente el catálogo anterior.

#### Scenario: Contraseña renovada y validada
- **WHEN** se confirman credenciales válidas para el mismo proveedor y usuario de la fuente
- **THEN** se conservan el identificador y el catálogo publicado y se inicia una actualización protegida
- **AND** el secreto anterior deja de usarse y los streams activos se revocan antes de permitir nuevas reproducciones

#### Scenario: Datos rechazados o cuenta distinta
- **WHEN** la validación falla o cambia la identidad de cuenta
- **THEN** la fuente y su secreto anterior permanecen intactos
- **AND** se ofrece recuperación o sustitución explícita sin mostrar credenciales
