# Tasks

## 1. Automatización

- [x] 1.1 Diseñar migración aditiva para estados persistentes y coordinar generaciones con trabajo largo.
- [x] 1.2 Implementar planificador horario y recuperación de fuentes con credenciales cifradas, cancelación y protección contra solapamientos.
- [x] 1.3 Desacoplar trabajos TMDB de sesión preservando autorización, fencing, límites, checkpoints y reintentos.
- [x] 1.4 Procesar episodios y reutilizar identificaciones vigentes sin repetir solicitudes innecesarias.
- [x] 1.5 Configurar dirección de proveedor compartida y formulario de usuario y contraseña. `IPTV_PROVIDER_URL` está configurada en local; la configuración productiva no se ha verificado.
- [x] 1.6 Actualizar la interfaz y contratos operativos; documentar migración, rollback y despliegue.
- [x] 1.7 Comprobar con proveedores simulados sincronización, reinicio, errores, aislamiento, generaciones, episodios y credenciales; validar builds y OpenSpec. Las pruebas específicas pasan; la batería Go completa conserva un fallo previo de transcodificación FFmpeg.
- [ ] 1.8 Realizar revisión independiente del cambio completo. La herramienta de subagentes no está disponible en esta sesión; se realizó revisión directa y las pruebas aisladas están documentadas.
