# Proposal

## Why

Inicio no se puede personalizar ni recibe feedback explícito; la ficha carece de tráiler, próximo episodio y sugerencias, y el descubrimiento no ofrece un modo por ánimo.

## What Changes

- Persistir orden/visibilidad de filas de Inicio (`030_home_personalization_feedback.sql`) y feedback de contenido (`liked/disliked/seen/dismissed`).
- Añadir personalización de Inicio, menú de tarjeta y diálogo «¿Qué te apetece?» con títulos disponibles.
- Ampliar metadata TMDB bajo demanda con tráiler, próximo episodio y sugerencias; enlazar tráiler fuera y buscar sugerencias en el catálogo.
- Añadir reacciones Me gusta/No me interesa en la ficha.

## Impact

API Go, migración 030, Angular (Inicio, ficha), contrato API. Las sugerencias TMDB abren búsqueda en catálogo, no prometen disponibilidad.
