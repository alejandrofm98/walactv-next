# Live Program Guide Specification

## Purpose

Proporcionar contexto del programa actual y siguiente de un canal de directo cuando la fuente IPTV autorizada entregue programación utilizable.

## Requirements

### Requirement: Guía privada basada en datos reales
Directo SHALL ofrecer programa actual y siguiente del canal consultado solo a partir de programación válida de su proveedor autorizado. SHALL mostrar título y horarios disponibles y permitir encontrar canales con la búsqueda del catálogo sin fabricar programación.

#### Scenario: Proveedor con guía válida
- **WHEN** se abre un canal cuyo proveedor devuelve programas vigentes con horarios válidos
- **THEN** se muestran programa actual y siguiente ordenados con sus horas en la zona local del usuario
- **AND** el acceso no expone credenciales ni URLs privadas del proveedor

#### Scenario: Sin guía o fallo temporal
- **WHEN** el proveedor no soporta guía, no entrega programas o falla la consulta
- **THEN** se distingue guía no disponible, sin programación y fallo recuperable
- **AND** el canal sigue siendo reproducible sin una programación simulada

### Requirement: Consulta de guía acotada
La guía SHALL limitar tiempo, respuesta, entradas, frecuencia y caché por fuente y canal. Cambiar canal o fuente SHALL invalidar resultados anteriores y ninguna consulta de guía SHALL duplicar una reproducción ni consumir conexiones de medios adicionales.

#### Scenario: Cambio rápido y respuesta malformada
- **WHEN** se cambia de canal antes de terminar una consulta o llegan datos excesivos o inválidos
- **THEN** no se aplica programación al canal nuevo y la consulta termina dentro de sus límites

### Requirement: Guía XMLTV externa opcional
Cuando el operador configure `IPTV_EPG_URLS`, la API MAY descargar y sincronizar feeds XMLTV públicos para los canales `live` de fuentes Xtream que tengan `epg_channel_id`, sirviendo la guía desde PostgreSQL antes de consultar al proveedor y conservando el fallback limitado actual para canales sin programación externa.

#### Scenario: Canal español cubierto por el feed externo
- **WHEN** el canal activo tiene `epg_channel_id` y el feed configurado contiene programas vigentes o futuros para esa clave normalizada o aliasada
- **THEN** la guía individual y el lote devuelven estado `ready` con los mismos límites de programa, sin consumir la cuota ni abrir conexiones del proveedor
- **AND** una actualización fallida del feed conserva la última programación válida y registra solo un código de error acotado sin la URL

#### Scenario: Canal sin cobertura externa
- **WHEN** el feed no está configurado, no tiene mapeo para el canal o no contiene programas vigentes/futuros
- **THEN** la consulta mantiene el comportamiento anterior de `get_short_epg`/`get_simple_data_table` y sus estados `empty`, `unsupported` o `unavailable`
- **AND** las fuentes M3U siguen respondiendo `unsupported`
