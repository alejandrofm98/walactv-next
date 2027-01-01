# Proposal

## Why

Los canales en directo se cortan y quedan detenidos con más frecuencia de la necesaria: el lease de reproducción caduca a los 30 s, la recuperación del reproductor agota su presupuesto con pocas incidencias, HLS usa buffers y latencia por defecto, el proxy multiplica reintentos y no existe una memoria de salud por canal que permita ocultar los que fallan de forma reiterada.

## What Changes

- Renovar el lease de reproducción con la actividad de medios y el heartbeat, con margen de 90 s acotado por sesión y fuente; un 404 de medios por lease vencido reabre la reproducción sin consumir intentos de recuperación.
- Mejorar la recuperación del directo: presupuesto renovable tras 30 s de avance real, backoff con jitter, sin intentos solapados, gracia al volver de segundo plano y fallback acotado entre variantes de un evento.
- Aplicar una configuración HLS orientada a continuidad (más buffer, límite de latencia, calidad limitada al tamaño del reproductor) en reproductor y Multivista, con recuperación también en cada recuadro de Multivista.
- Acotar reintentos y tiempos del proxy de medios: un reintento de transporte, timeout de cabeceras e inactividad de cuerpo, cancelación al cerrar cliente y fallback entre IPs públicas validadas.
- Registrar salud pasiva por fuente y canal a partir de fallos confirmados del proveedor y éxitos de segmentos/medios, con protección frente a caída global, cuarentena temporal y recuperación automática al reproducir bien. Persistirla con migración aditiva `040`.
- Ocultar por defecto los canales en cuarentena del catálogo en directo, guía, lista del reproductor y selector de Multivista; exponer `includeHidden=1` y un conmutador «Mostrar con problemas» que los muestra marcados. Ordenar variantes sanas antes que las degradadas.
- Optimizar el rendimiento del catálogo en directo: navegación vecina por consulta de clave con índice compuesto aditivo `041`, caché acotada del total visible y caché acotada de páginas de guía agrupada por generación/filtros; selector de Multivista consciente de salud con opción de mostrar problemas.
- Documentar capacidades, contrato y migraciones; añadir pruebas Go, de presupuesto de recuperación y de navegador con proveedores simulados.

Fuera de alcance: sondeos masivos de canales, cambios en la conexión del proveedor, transcodificación de directo, cambios en eventos deportivos más allá del fallback de variantes ya disponibles, publicación o despliegue.

## Capabilities

### New Capabilities

- `live-channel-health`: salud pasiva por canal, cuarentena, filtro y marcado de canales con problemas.
- `live-catalog-performance`: navegación de canales por clave con caché acotada, guía agrupada cacheada y selector de Multivista consciente de salud.

### Modified Capabilities

- `live-playback-resilience`: lease deslizante, recuperación más tolerante y configuración HLS estable.

## Impact

Afecta al proxy de medios y ciclo de playback en Go, migración aditiva `040_live_channel_health.sql`, consultas de catálogo en directo y navegación, y componentes Angular de catálogo, guía, reproductor y Multivista. No cambia credenciales, variables de entorno, Compose ni servicios externos. PostgreSQL local requiere aplicar la migración; producción no se toca.
