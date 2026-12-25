# Tasks

## 1. API y validación del proveedor

- [x] 1.1 Añadir lectura y validación de `IPTV_PROVIDER_PORTS` (CSV opcional, puertos 1024–65535) en la configuración del API y aplicarla a la política de control y medios sin alterar el comportamiento por defecto.
- [x] 1.2 Admitir `{serverUrl, username, password}` en `POST /sources` y `PUT /sources/{id}/credentials`, reutilizando la validación de origen Xtream, conservando `IPTV_PROVIDER_URL`/`playlistUrl` como compatibilidad y manteniendo el secreto cifrado y la detección de cambio de cuenta.
- [x] 1.3 Añadir pruebas deterministas de alta con servidor propio, origen inválido, puertos por defecto y configurados, allowlist, SSRF/DNS público, redirecciones de mismo origen, compatibilidad, renovación/cuenta distinta, restauración cifrada y ausencia de secretos en respuestas y catálogo.

## 2. Formulario web y contrato

- [x] 2.1 Añadir el campo obligatorio «Servidor Xtream» al formulario de conexión, actualizar cliente API, textos de privacidad y confirmación de eliminación; limpiar contraseña tras error y no persistir el servidor en almacenamiento local.
- [x] 2.2 Actualizar `docs/api-contract.md`, `docs/deployment.md`, `docs/dokploy-release.md`, `README.md`, `.env.example`, `compose.yml` y `scripts/setup-local.sh` para documentar el servidor por cuenta, `IPTV_PROVIDER_PORTS` opcional y `IPTV_PROVIDER_URL` como compatibilidad opcional.
- [x] 2.3 Ejecutar `go test` de los paquetes afectados con `-race`, `go build ./...`, `npm run build`, validación de Compose con `.env.example` sin valores secretos, `git diff --check` y registrar resultados/límites.

## 3. Reinicio local validado

- [ ] 3.1 Tras autorización y con el código validado, detener el stack local, eliminar solo el volumen PostgreSQL local con `down -v`, ajustar `.env` privado (sin registrar valores), reconstruir con `up --build -d` y verificar `migrate`, `bootstrap-admin`, salud y login admin.
- [ ] 3.2 Conectar la nueva cuenta Xtream desde la web introduciendo la URL privada de forma local, verificar catálogo/búsqueda y una reproducción secuencial; si el proveedor usa puerto personalizado, configurar `IPTV_PROVIDER_PORTS` y reintentar. Registrar evidencia saneada en `docs/deployment.md`.

## 4. Reinicio y publicación de producción

- [ ] 4.1 Antes de cualquier push o borrado, verificar destino real (`origin/main`, `WEB NEXT`, `compose.dokploy.yml`, Auto Deploy y `DB NEXT` externa sin backups), confirmar la irreversibilidad con el usuario y mantener intactos servicios/bases legacy.
- [ ] 4.2 En ventana controlada, detener `WEB NEXT`, vaciar o recrear únicamente `DB NEXT`, actualizar variables privadas (sin `IPTV_PROVIDER_URL` obligatoria; `IPTV_PROVIDER_PORTS` solo si hace falta), desplegar el commit validado y comprobar `migrate`, `bootstrap-admin`, salud y login con la cuenta admin nueva.
- [ ] 4.3 Conectar la nueva cuenta Xtream desde la web en producción sin exponer credenciales, comprobar catálogo y una reproducción secuencial, y registrar commit, versión de esquema, resultados y límites no verificados en `docs/deployment.md`.
