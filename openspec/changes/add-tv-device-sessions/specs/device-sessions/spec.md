## ADDED Requirements

### Requirement: Inicio de sesión de dispositivo de larga duración
La API SHALL ofrecer `POST /api/v1/auth/device` para clientes Android TV con `username`, `password` y `deviceName`, aplicando la validación de origen, la comparación bcrypt y la limitación de intentos del login existente. La sesión SHALL ser de tipo `device` con inactividad de 30 días y caducidad absoluta de 180 días, y SHALL usar la cookie `walactv_session` con las mismas garantías que la web y un `csrfToken` válido para mutaciones.

#### Scenario: Login correcto desde TV
- **WHEN** un cliente envía credenciales válidas y un nombre de dispositivo válido con el `Origin` permitido
- **THEN** recibe 200 con usuario, `csrfToken` y datos saneados de la sesión de dispositivo
- **AND** la cookie de sesión es HttpOnly, SameSite=Strict, Path=/, Secure bajo HTTPS y caduca a los 180 días

#### Scenario: Nombre o credenciales inválidas
- **WHEN** el nombre está vacío, supera 80 caracteres o contiene caracteres de control, o las credenciales no son correctas
- **THEN** la API responde 400 o 401 según corresponda sin crear sesión ni revelar si la cuenta existe
- **AND** los intentos repetidos comparten el límite de login con respuesta 429 y Retry-After

#### Scenario: Login web sin cambios
- **WHEN** la web usa `POST /api/v1/auth/login`
- **THEN** la sesión creada es de tipo `web` con inactividad de 30 minutos y caducidad absoluta de 12 horas

### Requirement: Listado de sesiones propias
La API SHALL exponer `GET /api/v1/account/sessions` para una sesión autenticada con las sesiones activas propias, sin tokens ni secretos, indicando cuál es la actual.

#### Scenario: Listado con dispositivos y navegadores
- **WHEN** el usuario consulta sus sesiones desde Cuenta o desde TV
- **THEN** recibe solo sesiones propias no vencidas con id, tipo, nombre de dispositivo cuando aplica, creación, caducidad y marca de sesión actual
- **AND** la respuesta no incluye `token_hash`, cookie, contraseña ni CSRF

### Requirement: Revocación inmediata y acotada
La API SHALL permitir revocar una sesión propia mediante `DELETE /api/v1/account/sessions/{id}` con cookie y CSRF. La revocación SHALL invalidar la sesión de inmediato y cancelar playbacks, streams y trabajo en memoria asociados a ese token, sin afectar a otras sesiones, fuentes ni catálogo del usuario.

#### Scenario: Revocar otro dispositivo
- **WHEN** el usuario revoca desde Cuenta la sesión de su Android TV
- **THEN** la API responde 204 y la siguiente petición de esa TV recibe 401
- **AND** sus playbacks activos se cancelan y la sesión web que revocó sigue funcionando

#### Scenario: Revocar la sesión actual
- **WHEN** el usuario revoca la sesión con la que está autenticado
- **THEN** la API borra la sesión y la cookie, y la siguiente petición requiere login

#### Scenario: Sesión ajena o inexistente
- **WHEN** se intenta revocar un identificador de otro usuario o inexistente
- **THEN** la API responde 404 sin revelar su existencia y no modifica ninguna sesión

#### Scenario: Cambio de contraseña administrado
- **WHEN** un administrador restablece la contraseña de una cuenta
- **THEN** todas las sesiones de esa cuenta, incluidas las de dispositivo, dejan de ser válidas

### Requirement: Compatibilidad de esquema y capacidad anunciada
La migración de sesiones de dispositivo SHALL ser aditiva y compatible con sesiones existentes y con la imagen anterior. La API SHALL anunciar la capacidad `device-sessions` en `GET /api/v1/version` y documentar el flujo para clientes nativos.

#### Scenario: Imagen anterior durante rollback
- **WHEN** una versión anterior inserta una sesión después de aplicar la migración
- **THEN** la inserción funciona con los valores por defecto y la sesión se comporta como web

#### Scenario: Cliente descubre capacidades
- **WHEN** la app Android TV consulta `GET /api/v1/version`
- **THEN** la respuesta incluye `device-sessions` junto a las capacidades existentes
