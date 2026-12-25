# Spec Delta

## Purpose

Permite que cada cuenta conecte un proveedor Xtream público con su propio servidor desde la web, conservando el cifrado, la validación de red y la compatibilidad con la configuración existente.

## ADDED Requirements

### Requirement: Servidor Xtream por cuenta
El sistema SHALL permitir a un usuario autenticado dar de alta o renovar una fuente Xtream enviando `{serverUrl, username, password}` y SHALL construir las rutas del proveedor en el servidor sin exponer ni registrar el servidor o las credenciales en respuestas, logs, catálogo o errores. SHALL validar la cuenta contra `player_api.php` antes de guardar y persistir los datos cifrados sin cambios de esquema.

#### Scenario: Alta completa desde la web
- **WHEN** un usuario introduce un origen HTTPS público válido, usuario y contraseña correctos desde el formulario
- **THEN** la API valida la cuenta, guarda la fuente cifrada y responde un `Source` saneado sin servidor ni credenciales
- **AND** la conexión funciona sin configurar `IPTV_PROVIDER_URL`

#### Scenario: Origen inválido o no permitido
- **WHEN** el servidor tiene esquema distinto de HTTP/HTTPS, userinfo, ruta, query, fragmento, puerto no permitido, host excluido por `IPTV_ALLOWED_HOSTS` o resuelve a una IP no pública
- **THEN** la API rechaza el alta con error saneado sin abrir una conexión prohibida ni reflejar la URL o las credenciales

#### Scenario: Compatibilidad de clientes existentes
- **WHEN** un cliente envía `{username,password}` sin `serverUrl` y `IPTV_PROVIDER_URL` está configurada, o envía el contrato legacy `{playlistUrl}`
- **THEN** la API conserva el comportamiento anterior; sin `serverUrl` ni `IPTV_PROVIDER_URL` responde `PROVIDER_NOT_CONFIGURED`

#### Scenario: Renovación y cuenta distinta
- **WHEN** se renueva la contraseña de la misma cuenta con el mismo servidor y usuario
- **THEN** se conservan ID, catálogo y secreto anterior hasta validar el nuevo
- **AND** si cambia el origen o el usuario responde `SOURCE_ACCOUNT_CHANGED` y exige sustitución explícita

### Requirement: Puertos Xtream opcionales
El sistema SHALL conservar por defecto la política actual de puertos (control HTTP:80/HTTPS:443 y puertos de medios existentes) y SHALL permitir habilitar puertos TCP adicionales 1024–65535 mediante `IPTV_PROVIDER_PORTS` para control y medios derivados del proveedor, con la misma validación pública, origen fijo y límites.

#### Scenario: Configuración por defecto
- **WHEN** `IPTV_PROVIDER_PORTS` está ausente o vacía
- **THEN** un servidor Xtream en un puerto no estándar se rechaza y la política de conexión no cambia

#### Scenario: Puerto personalizado habilitado
- **WHEN** el administrador configura el puerto personalizado del proveedor y el usuario conecta un servidor público en ese puerto
- **THEN** el alta, el control y la reproducción raíz pueden usar ese puerto con validación DNS/IP pública y redirecciones limitadas al mismo origen

#### Scenario: Configuración inválida
- **WHEN** `IPTV_PROVIDER_PORTS` contiene un valor no numérico o fuera de 1024–65535
- **THEN** la API no arranca y devuelve un error saneado sin valores secretos

### Requirement: Aislamiento y persistencia de la fuente
El sistema SHALL mantener la fuente cifrada en PostgreSQL, la política de una fuente activa por usuario, la revocación de streams y el borrado de catálogo al eliminar la fuente, sin almacenar URLs privadas en el catálogo público ni exponer el servidor en el navegador después de guardado.

#### Scenario: Reinicio y restauración
- **WHEN** la API se reinicia con la clave de cifrado original y una fuente Xtream guardada con servidor propio
- **THEN** la fuente se restaura únicamente para su propietario sin requerir que el proveedor esté accesible en ese momento

#### Scenario: Eliminación de fuente
- **WHEN** el propietario elimina la fuente
- **THEN** se borran el secreto cifrado y el catálogo asociado, y no reaparecen al volver a iniciar sesión
