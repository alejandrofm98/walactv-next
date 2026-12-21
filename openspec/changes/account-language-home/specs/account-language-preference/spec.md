# Spec Delta

## Purpose

Permite que cada usuario elija el idioma de Inicio y de las recomendaciones, conservando esa preferencia en su cuenta y separándola de los idiomas disponibles en su catálogo IPTV.

## ADDED Requirements

### Requirement: Preferencia de idioma por cuenta
The system SHALL persist a supported interface locale per account and apply it independently to each user's Home experience.

#### Scenario: Valor inicial compatible
- **WHEN** una cuenta existente no tiene una preferencia de idioma guardada
- **THEN** Inicio usa Español (España) sin requerir una acción del usuario

#### Scenario: Preferencia guardada
- **WHEN** el usuario selecciona un idioma admitido en Cuenta
- **THEN** el sistema guarda la selección para su cuenta y la conserva al iniciar otra sesión

#### Scenario: Aislamiento entre cuentas
- **WHEN** dos cuentas guardan idiomas distintos
- **THEN** cada una recibe y modifica solo su propia preferencia

### Requirement: Inicio y recomendaciones localizados
The system SHALL render only Inicio and its recommendation metadata using the account locale, while general catalog screens and detail copy retain their existing language.

#### Scenario: Cambiar el idioma de Inicio
- **WHEN** el usuario guarda otro idioma admitido
- **THEN** Inicio actualiza sus textos y vuelve a cargar las recomendaciones y su título destacado en ese idioma

#### Scenario: Traducción de metadata ausente
- **WHEN** la fuente de metadata no proporciona una traducción para un título
- **THEN** Inicio conserva la recomendación y muestra un título disponible en vez de ocultarla

### Requirement: Idioma de cuenta separado del idioma IPTV
The system SHALL keep the account locale separate from the language filter used to select IPTV catalog entries.

#### Scenario: Cambiar idioma de cuenta
- **WHEN** el usuario cambia el idioma de Inicio
- **THEN** el catálogo IPTV conserva los filtros y la clasificación de idiomas que ya tenía

### Requirement: Idiomas admitidos
The system SHALL accept only the configured locale choices and reject unsupported values without changing the stored preference.

#### Scenario: Locale no admitido
- **WHEN** un cliente envía un locale que no está disponible
- **THEN** la API rechaza el cambio y conserva la preferencia anterior
