# Tasks

## 1. Proxy y lease Go

- [x] 1.1 Aplicar lease deslizante de 90 s en creación, heartbeat y proxy de medios con topes de sesión/fuente; comprobar con prueba que una petición de medios renueva el vencimiento.
- [x] 1.2 Reducir reintentos del proxy y añadir timeout de inactividad de cuerpo, cabeceras más acotadas y fallback entre IPs públicas validadas; actualizar y añadir pruebas unitarias.

## 2. Salud de canales y filtro Go

- [x] 2.1 Crear migración aditiva `040_live_channel_health.sql` y tracker de salud pasiva con coalescencia, umbral, cuarentena, recuperación, protección de caída global y persistencia diferida/limpieza.
- [x] 2.2 Registrar fallos confirmados y éxitos de segmento/archivo desde el proxy solo para directo; limpiar estado al borrar fuente e hidratar al abrir playback.
- [x] 2.3 Añadir `health` y `includeHidden` a `/sources/{id}/items`, excluir ocultos en catálogo/guía/vecinos, ordenar variantes sanas y anunciar capacidad `live-channel-health`; pruebas de filtrado y compatibilidad.

## 3. Reproductor y Multivista Angular

- [x] 3.1 Ampliar `LiveRecoveryBudget` (4 intentos/180 s, reset 30 s, intento con backoff) y pruebas unitarias.
- [x] 3.2 Integrar lease 404 sin gastar presupuesto, backoff/jitter, intento único en vuelo, gracia al volver de segundo plano y fallback acotado de variantes en `PlayerComponent`.
- [x] 3.3 Crear configuración HLS compartida y aplicarla en reproductor y Multivista; añadir recuperación acotada por recuadro en Multivista.
- [x] 3.4 Añadir conmutador «Mostrar con problemas», paso de `includeHidden`, marcado «Con problemas» en tarjetas/guía y pruebas Playwright con proveedor simulado.
- [x] 3.5 Optimizar la navegación de canales por clave con índice aditivo `041` y caché acotada del total visible, y cachear páginas de guía agrupada por generación/filtros; añadir selector de Multivista consciente de salud.

## 4. Documentación y verificación

- [x] 4.1 Actualizar `docs/api-contract.md` y `docs/deployment.md` con la migración 040, capacidad, parámetro y comportamiento de salud.
- [x] 4.2 Ejecutar `gofmt`, `go build ./...`, `go vet ./...`, pruebas Go deterministas, `tsc`, `npm run build`, pruebas Playwright afectadas y `git diff --check`; registrar límites sin proveedor real.
