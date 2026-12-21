# Spec Delta

## Purpose

Permite que cada persona conecte su cuenta Trakt y use el progreso de películas y episodios como fuente canónica para consultar, reanudar y actualizar desde WalacTV.

## ADDED Requirements

### Requirement: Conexión Trakt por usuario
El sistema SHALL permitir a cada usuario vincular y desvincular su propia cuenta Trakt mediante una autorización segura, y mostrará si la integración está configurada y conectada.

#### Scenario: Autorización confirmada
- **WHEN** el usuario autoriza WalacTV en Trakt y completa el flujo de conexión
- **THEN** su cuenta aparece conectada sin revelar tokens a la interfaz

#### Scenario: Usuario desconecta Trakt
- **WHEN** el usuario desconecta su cuenta desde WalacTV
- **THEN** WalacTV elimina los tokens y detiene futuros envíos a esa cuenta

### Requirement: Scrobble de contenido identificado
El sistema SHALL enviar a Trakt eventos de reproducción de películas y episodios vinculados a IDs externos verificados, incluyendo temporada y episodio para series.

#### Scenario: Película identificada
- **WHEN** empieza, se pausa o termina una película con ID IMDb o TMDB válido y Trakt conectado
- **THEN** WalacTV informa a Trakt del evento con la identidad de esa película

#### Scenario: Episodio identificado
- **WHEN** empieza, se pausa o termina un episodio con serie y coordenadas de temporada y episodio válidas
- **THEN** WalacTV informa a Trakt del episodio correcto

#### Scenario: Identidad no disponible
- **WHEN** el contenido no tiene identidad externa verificada
- **THEN** WalacTV conserva el progreso local y no crea una coincidencia Trakt por título aproximado

### Requirement: Trakt como fuente de progreso mientras esté conectado
Cuando la cuenta Trakt del usuario esté conectada, el sistema SHALL mostrar y reanudar el progreso de `/sync/playback` y enviar a Trakt las pausas y finalizaciones. SHALL relacionar los elementos con el catálogo IPTV usando únicamente identidades externas verificadas y conservar el contrato de progreso de WalacTV.

#### Scenario: Película con progreso remoto
- **WHEN** Trakt devuelve progreso de una película cuya identidad IMDb o TMDB verificada existe en el catálogo activo del usuario
- **THEN** Inicio muestra una sola entrada con el progreso de Trakt y el reproductor reanuda desde ese porcentaje, incluso si se elige otra versión de idioma o calidad de la misma obra

#### Scenario: Episodio con progreso remoto
- **WHEN** Trakt devuelve el progreso de un episodio cuya serie está verificada y existe el capítulo IPTV de esa temporada y número
- **THEN** Inicio muestra el episodio y el reproductor recupera la misma posición desde Trakt

#### Scenario: Cuenta desconectada
- **WHEN** el usuario no tiene una cuenta Trakt conectada
- **THEN** WalacTV lee y guarda el progreso en su tabla local como antes

#### Scenario: Trakt no disponible
- **WHEN** existe una cuenta conectada pero la consulta remota falla
- **THEN** la API devuelve un error que la interfaz presenta como problema de sincronización, sin mostrar el progreso local como sustituto
- **AND** la reproducción puede empezar desde el inicio sin bloquearse

#### Scenario: Contenido sin relación exacta
- **WHEN** Trakt devuelve progreso para un título sin identidad verificada o sin versión en el catálogo activo
- **THEN** WalacTV lo muestra en «Seguir viendo» con su identidad y título de Trakt, sin enlazarlo por nombre aproximado
- **AND** el usuario puede buscarlo por título en el catálogo IPTV
- **AND** la reproducción solo reanuda el progreso si hay una coincidencia exacta disponible

### Requirement: Protección de credenciales Trakt
El sistema SHALL cifrar los tokens y códigos temporales de autorización de Trakt en reposo y limitar su acceso al usuario propietario.

#### Scenario: Token almacenado
- **WHEN** una autorización Trakt se guarda en la base de datos
- **THEN** el token no queda legible como texto plano y no se expone en logs ni respuestas de API
