# Proposal

## Why

Mi lista carece de filtros, orden, búsqueda e historial; no existen listas con nombre para organizar títulos.

## What Changes

- Añadir pestañas Mi lista / Historial / Listas, filtros por tipo/estado, orden y búsqueda.
- Exponer historial a partir del progreso existente y ocultar entradas con la acción `hidden` sin borrar Trakt en silencio.
- Crear tablas de listas privadas (`029_named_lists.sql`) y API CRUD de listas/items con límites, propiedad y resolución exacta contra el catálogo activo.
- Añadir «Añadir a lista» en la ficha y diálogos de crear/editar lista y añadir títulos.

## Impact

API Go, migración 029, Angular (biblioteca, ficha), documentación. Sin migración de datos legacy.
