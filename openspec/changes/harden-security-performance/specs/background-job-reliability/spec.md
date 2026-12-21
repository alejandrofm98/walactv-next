# Spec Delta

## Purpose

Evitar que trabajo remoto o de mantenimiento bloquee las lecturas del API, aísle el procesamiento entre fuentes y garantice un apagado limpio de workers y recursos temporales.

## ADDED Requirements

### Requirement: Lectura de metadata sin verificación remota bloqueante
Las lecturas GET de metadata SHALL responder con los datos disponibles sin esperar la verificación de IDs externos en TMDB. Cuando corresponda verificar IDs externos, el sistema SHALL programar un trabajo acotado, deduplicado y sometido al límite de tasa compartido; un fallo SHALL aplicar un cooldown antes de reintentar y SHALL NOT provocar una nueva verificación remota en cada GET inmediato. El trabajo SHALL conservar las comprobaciones de propietario, fuente, generación y huella antes de persistir la resolución.

#### Scenario: TMDB lento o fallido
- **WHEN** una lectura de metadata tiene una resolución resuelta pendiente de verificar IDs externos y TMDB está lento o falla
- **THEN** el GET devuelve la metadata disponible sin esperar la verificación externa
- **AND** las lecturas inmediatas posteriores durante el cooldown no repiten la llamada a TMDB

#### Scenario: Verificación válida
- **WHEN** el trabajo de verificación obtiene los IDs externos y el elemento sigue siendo el vigente para esa cuenta/fuente
- **THEN** la resolución privada queda marcada como verificada y reutilizable
- **AND** una respuesta tardía de un elemento o generación ya sustituidos no sobrescribe la resolución actual

### Requirement: Scheduler automático aislado por fuente
El scheduler de catálogos vencidos SHALL procesar cada fuente o operación con un contexto y timeout acotados, respetando la cancelación global. Un fallo o lentitud de una fuente SHALL NOT consumir el presupuesto de las demás fuentes del lote, y el callback de finalización SHALL registrar el resultado únicamente para la fuente correspondiente.

#### Scenario: Fuente bloqueada
- **WHEN** una fuente vencida tarda más que su timeout durante la carga o actualización
- **THEN** esa fuente se marca para reintento sin impedir que las demás fuentes del lote se procesen
- **AND** el apagado del API cancela el lote y no deja trabajos nuevos iniciados

#### Scenario: Finalización aislada
- **WHEN** termina una sincronización automática
- **THEN** se actualizan el último error o éxito de esa fuente
- **AND** no se altera la programación de otras fuentes

### Requirement: Cierre ordenado de trabajadores y limpieza
Los workers y el janitor iniciados por el API SHALL recibir el contexto de apagado, detener sus tickers y no iniciar trabajo nuevo al cancelarse; el apagado SHALL esperar de forma acotada. El janitor o limpiador SHALL poder eliminar generaciones antiguas de catálogo en lotes sin tocar la generación activa ni la de una sincronización en curso.

#### Scenario: Apagado
- **WHEN** el API se apaga mientras están activos el janitor y los workers de fondo
- **THEN** los tickers se detienen y los workers salen dentro del plazo de apagado
- **AND** iniciar y detener repetidamente no deja goroutines ni timers colgados

#### Scenario: Limpieza reintentable
- **WHEN** queda una generación anterior tras publicar una nueva o una limpieza se interrumpe
- **THEN** el saneamiento posterior elimina solo generaciones anteriores a la activa en lotes acotados
- **AND** la generación activa y la nueva en construcción permanecen intactas
