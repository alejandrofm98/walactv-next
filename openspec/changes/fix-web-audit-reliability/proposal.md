# Proposal

## Why

La auditoría del 9 de noviembre reprodujo cortes de directo sin recuperación, filtros inaccesibles y una biblioteca que cambia de alcance o desaparece cuando falla Cinemeta. El desfase del runtime local y la dependencia de Trakt impiden además distinguir una regresión del producto de una instalación antigua.

## What Changes

- Recuperación acotada del directo ante transporte, bloqueo de avance y suspensión de red, con diagnóstico del último fallo que sobreviva a solicitudes correctas posteriores. Los fallos de decodificación conservan una explicación veraz y permiten reintento o elección explícita de otra variante disponible.
- Biblioteca local como destino VOD predeterminado y Explorar como modo explícito Cinemeta. Búsqueda, filtros y retorno conservan su alcance; una caída externa mantiene acceso directo al catálogo local.
- Normalización de búsqueda y orden por relevancia, agrupación únicamente por identidad confirmada y etiquetas que distingan versiones públicamente iguales.
- Progreso local disponible cuando Trakt falla, indicando origen y sincronización degradada.
- Compatibilidad observable entre web/API, actualización coherente del stack local conservando su PostgreSQL, y errores de acceso traducidos por código.
- Catálogo y fichas compactos en móvil, directo con acceso a favoritos/recientes y cambio seguro de canal, y Cuenta organizada por preferencias, integraciones, fuente y administración. Ace Stream deja de presentarse como un catálogo de ejemplo.
- Corregir selectores y retirar los overrides causantes de los fallos revisados, con un helper acotado para la recuperación live. La división estructural general queda para una fase separada.

## Capabilities

### New Capabilities

- `live-playback-resilience`: diagnóstico, avance, recuperación y cierre seguro de reproducción en directo.

### Modified Capabilities

- `catalog-navigation`: alcance Biblioteca/Explorar, búsqueda estable, relevancia y navegación de canales.
- `content-version-presentation`: alternativas diferenciables sin inventar atributos.
- `local-web-runtime`: contrato de capacidades/versiones y runtime local coherente.
- `trakt-progress-sync`: lectura local degradada y estado remoto explícito.
- `private-session-library`: errores de acceso localizados por código.
- `whole-web-visual-polish`: filtros accesibles en todos los tamaños, jerarquía móvil y organización de utilidades.

## Impact

Afecta al proxy y diagnóstico de medios Go, consultas de catálogo/progreso, contrato de runtime y componentes Angular de biblioteca, reproductor y acceso. Reutiliza las migraciones y capacidades ya implementadas; no prevé otra migración ni activar conversión de directo, ampliar límites de cuentas o cambiar las defensas de transporte. La actualización local aplicará las migraciones aditivas 016/017 pendientes antes de iniciar la API mediante el job existente. La base y clave locales se conservan; rollback de imagen conserva el esquema. No incluye push, publicación, migraciones ni cambios en Dokploy.

Los cambios activos `unify-vod-catalog`, `refine-navigation-series-player` y `redesign-immersive-web` mantienen sus artefactos y propiedad: este cambio cierra las incidencias verificadas sobre su implementación presente y documentará cualquier requisito sustituido. No vuelve a implementar sus contratos de identidad, pistas o progreso.
