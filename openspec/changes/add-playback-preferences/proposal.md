# Proposal

## Why

Faltan preferencias persistentes de audio, subtítulos, estilo, velocidad y maratón; el reproductor resetea la elección y el autoplay no es opt-in.

## What Changes

- Persistir preferencias por cuenta (`028_playback_preferences.sql`) y exponer `GET/PUT /api/v1/account/playback-preferences` con validación en Go.
- Reorganizar Ajustes en secciones Reproducción, Maratón y Cuenta y fuente.
- Aplicar selección preferida de pistas, estilo de subtítulos, velocidad, auto-skip de intro/resumen, autoplay opt-in, «¿Sigues viendo?» y difuminado de miniaturas no vistas.
- Actualizar el autoplay para respetar preferencia, trigger créditos/fin y cierre de reproducción anterior antes de abrir la siguiente.

## Impact

API Go, migración 028, Angular (Ajustes, reproductor, detalle) y documentación. No implementa control parental/PIN.
