# Spec Delta

## Purpose

Filtrar la portada por el idioma de Ajustes o por una selección múltiple de idiomas, mejorar la clasificación de idioma del catálogo y mostrar información técnica de calidad, fps y formato en catálogo y reproductor.

## ADDED Requirements

### Requirement: Portada filtrada por idioma
Inicio SHALL mostrar únicamente filas y categorías con películas y series en el idioma configurado en Ajustes o en los idiomas que la persona seleccione, permitiendo uno o varios, y SHALL recordar la selección por usuario en el dispositivo.

#### Scenario: Seguir el idioma de Ajustes
- **WHEN** no hay selección propia en Inicio y Ajustes usa Español (España)
- **THEN** las filas de Inicio solo incluyen contenido en `es-es` o español genérico `es`
- **AND** no aparecen títulos en inglés, francés u otros idiomas

#### Scenario: Varios idiomas en Inicio
- **WHEN** la persona elige Inglés y Francés en el selector de portada
- **THEN** las filas de Inicio muestran solo contenido de esos idiomas, fusionado y sin duplicados
- **AND** la elección se conserva al recargar o volver a iniciar sesión en el mismo navegador

### Requirement: Información técnica visible
El catálogo SHALL mostrar la calidad inferida (8K/4K/FHD/HD/SD) en canales y títulos cuando el nombre la indique, y el reproductor SHALL mostrar calidad, resolución real, fps medidos, códec de vídeo/audio cuando se conozca y contenedor.

#### Scenario: Canal en directo
- **WHEN** se reproduce un canal con calidad indicada en el título
- **THEN** el reproductor muestra la calidad, la resolución real del vídeo, los fps medidos y el formato disponible

#### Scenario: Archivo VOD inspeccionado
- **WHEN** la inspección FFprobe está habilitada y devuelve el resumen de vídeo
- **THEN** el reproductor muestra códec de vídeo, resolución, fps y códec de audio además de la calidad y el contenedor

## MODIFIED Requirements

### Requirement: Inferencia de idioma del catálogo
El catálogo SHALL deducir el idioma de una entrada a partir de prefijos de país/idioma del título o la categoría, etiquetas entre corchetes, variantes regionales del español y nombres completos de idioma en categorías, SHALL ignorar prefijos de calidad/plataforma y palabras normales del título, y SHALL clasificar como `und` solo lo que no ofrezca evidencia.

#### Scenario: Prefijos del proveedor
- **WHEN** el título empieza por `EN  - `, `DE  - `, `4K-AR - `, `4K-FR-HDR - `, `PT/BR - ` o `AF-EN - `
- **THEN** la entrada se clasifica como inglés, alemán, árabe, francés, portugués o inglés respectivamente

#### Scenario: Categoría con idioma
- **WHEN** el título no tiene prefijo pero la categoría es `DE - FILME 1940/2024`, `SVENSKA 2020 & GAMMAL` o `KURDISH MOVIES`
- **THEN** la entrada se clasifica como alemán, sueco o kurdo

#### Scenario: Prefijos que no son idioma
- **WHEN** el prefijo es `4K-AMZ`, `NF` o `TOP`, o el título es `It: Chapter Two`
- **THEN** no se inventa un idioma y la entrada permanece `und` si no hay otra evidencia
