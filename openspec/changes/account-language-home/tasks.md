# Tasks

## 1. Preferencia de cuenta y API

- [x] 1.1 Añadir la migración aditiva 015 con locale predeterminado `es-ES` y valores restringidos; verificar que el migrador enumera y aplica archivos SQL ordenados.
- [x] 1.2 Añadir GET/PUT autenticados para preferencias de cuenta y validación de locale; verificar `go build ./...` y el contrato documentado.
- [x] 1.3 Propagar el locale validado a metadata TMDB y aislar las entradas de caché por idioma; verificar `go build ./...` y que la metadata sigue usando `es-ES` como fallback.

## 2. Cuenta e Inicio

- [x] 2.1 Añadir el selector de idioma en Cuenta, cargar la preferencia guardada y mostrar errores de guardado sin cambiar el estado; verificar `npm run build`.
- [x] 2.2 Localizar textos de Inicio y usar el idioma de cuenta para categorías/recomendaciones IPTV y metadata destacada; verificar que el filtro manual de Películas/Series no cambia.
- [x] 2.3 Al cambiar de idioma, cancelar las peticiones anteriores y recargar Inicio sin perder progreso de Trakt ni contexto de catálogo; verificar `npm run build`.

## 3. Documentación y revisión integrada

- [x] 3.1 Documentar los endpoints, locales soportados, migración y rollback compatible en `docs/api-contract.md` y `docs/deployment.md`.
- [x] 3.2 Ejecutar `go build ./...`, `npm run build`, `openspec validate account-language-home` y `git diff --check`; confirmar que no se consultó producción ni se hizo push.
