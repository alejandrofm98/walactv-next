# Spec Delta

## ADDED Requirements

### Requirement: Preferencias de reproducción persistentes
El sistema SHALL guardar por usuario idiomas de audio/subtítulos, subtítulos forzados, solo pistas preferidas, estilo de subtítulos, velocidad, memoria de pistas entre episodios, auto-skip, autoplay, «¿Sigues viendo?» y difuminado de miniaturas no vistas. SHALL validar en servidor y conservar defaults ante fallos. El autoplay SHALL estar desactivado por defecto.

#### Scenario: Guardar y aplicar preferencias
- **WHEN** el usuario cambia una preferencia válida y recarga o inicia otra reproducción
- **THEN** la preferencia persiste en su cuenta y se aplica al reproductor sin exponer datos sensibles
- **AND** un valor inválido se rechaza con 400 sin reemplazar lo guardado

#### Scenario: Autoplay y pausa de seguridad
- **WHEN** el autoplay está activo y se alcanza el umbral configurado
- **THEN** se cierra la reproducción anterior antes de abrir la siguiente
- **AND** tras el número configurado de episodios se pide confirmación «¿Sigues viendo?» antes de continuar
