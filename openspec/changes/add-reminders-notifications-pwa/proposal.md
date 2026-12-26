# Proposal

## Why

No hay avisos en la app, recordatorios de eventos/series ni PWA/Media Session; el reproductor no expone controles del sistema.

## What Changes

- Persistir recordatorios y avisos (`031_notifications_reminders.sql`); crear aviso deduplicado al guardar recordatorio.
- Añadir campana con contador y centro de avisos, recordatorio en Eventos y próximo episodio, exportación `.ics` en cliente.
- Publicar manifest, service worker de shell/assets sin cachear API/medios, y registrar solo en HTTPS/localhost.
- Integrar Media Session en el reproductor y limpiar metadatos/handlers al salir.

## Impact

API Go, migración 031, Angular (shell, avisos, eventos, ficha, reproductor), assets públicos. Web Push real y pestañas Ajustes Avisos/Aplicación quedan pendientes como ampliación.
