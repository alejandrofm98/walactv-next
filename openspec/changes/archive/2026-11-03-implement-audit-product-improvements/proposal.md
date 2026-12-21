# Proposal

## Why

La auditoría identificó recorridos incompletos entre descubrir, continuar y organizar contenido, además de estados poco claros de fuente e integraciones. El usuario ha pedido implementar las diez propuestas funcionales para que la biblioteca privada resulte útil durante el uso diario.

## What Changes

- Abrir desde Seguir viendo la película, versión o episodio exactos cuando la fuente vigente permita resolverlos; conservar recuperación explícita ante ambigüedad o ausencia.
- Gestionar visto/no visto, ocultación de Seguir viendo y reinicio con persistencia local y sincronización veraz con Trakt cuando haya una identidad exacta; quitar de Seguir viendo y reiniciar borran solo el avance remoto, mientras visto/no visto añaden o quitan historial remoto.
- Seguir series completas y mostrar su disponibilidad y siguiente episodio conocido; ofrecer el siguiente episodio al finalizar mediante una acción confirmada.
- Presentar idioma, resolución declarada y formato de cada versión sin inventar atributos ni confundirlos con pistas internas del archivo.
- Añadir guía de directo opcional con programa actual/siguiente solo cuando el proveedor entregue datos válidos.
- Dar URLs a secciones y filtros, recuperables tras recarga y login, conservando la privacidad y las rutas de contenido existentes.
- Mostrar última sincronización, próxima prevista y errores de la fuente; actualizar credenciales de la misma cuenta sin borrar fuente ni catálogo.
- Añadir mostrar/ocultar contraseña, aviso Bloq Mayús y gestión de restablecimiento de contraseñas por un administrador desde Cuenta; no ofrecer recuperación autónoma ni por correo.
- Exponer estados de Trakt basados en hechos observados, con carga/error/reintento y autorización caducada diferenciados.

## Capabilities

### New Capabilities

- `personal-viewing-library`: continuidad exacta, controles de visionado y seguimiento privado de series.
- `content-version-presentation`: atributos comprensibles y honestos de versiones IPTV.
- `live-program-guide`: consulta privada y acotada de programación real disponible en el proveedor.
- `source-credential-management`: estado operativo y actualización segura de la cuenta IPTV conservada.
- `integration-health`: estados verificables de autorización y sincronización Trakt.

### Modified Capabilities

- `catalog-navigation`: URLs recuperables para secciones y filtros.
- `vod-player-experience`: oferta confirmada de siguiente episodio al terminar.
- `private-session-library`: controles accesibles de visibilidad de contraseña y aviso Bloq Mayús.

## Impact

API Go, contratos, modelos Angular, biblioteca, acceso, reproductor, rutas y estilos. Añade una migración aditiva para controles de visionado, seguimiento de series y acciones Trakt pendientes; la salud Trakt deriva de operaciones observadas y tiene caducidad explícita. La gestión de contraseñas reutiliza usuarios y sesiones existentes y no guarda texto claro ni requiere email. El migrador existente ejecutará la migración antes de la API. La imagen anterior ignora las tablas nuevas y conserva compatibilidad de datos; recuperar imagen no revierte el esquema. No requiere servicio, puerto, dependencia de email, Compose ni variables nuevas.

Este cambio se apoya en las rutas de `add-content-deep-links`, el catálogo de `unify-vod-catalog`, la composición de `redesign-immersive-web` y el motor de `enhance-vod-player-tracks`; no duplica sus tareas ni declara completados esos cambios. Quedan fuera la recuperación autónoma o por email, XMLTV completo, EPG ficticia, reproducción automática del siguiente episodio y publicación/despliegue.
