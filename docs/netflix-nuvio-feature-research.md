# Investigación: funcionalidades de Netflix y Nuvio que WalacTV no tiene

Fecha: 2026-12-26. Investigación de producto, sin cambios de código ni de OpenSpec.

## Resumen ejecutivo

WalacTV ya cubre lo más difícil de una experiencia IPTV privada: catálogo propio, directo con EPG y Multivista, VOD con metadatos TMDB bajo demanda, versiones, pistas de audio/subtítulos, progreso local y Trakt, biblioteca, búsqueda con historial, filtros por idioma/categoría/género, enlaces profundos y reproducción con respaldo de conversión. Frente a Nuvio, no tiene sentido copiar su núcleo (addons de Stremio, plugins, torrents, debrid, Usenet, P2P): choca con la naturaleza de fuente IPTV privada y con las reglas de seguridad del proyecto.

Las carencias reales frente a Netflix y Nuvio están en **hábitos de uso alrededor del vídeo**, no en el reproductor en sí:

1. **Preferencias de reproducción persistentes y accesibilidad**: elegir y recordar idioma de audio/subtítulos, subtítulos forzados, estilo de subtítulos, velocidad de reproducción y ajustes de accesibilidad. Netflix y Nuvio lo dan por sentado; WalacTV obliga a elegir pista en cada reproducción.
2. **Maratón de series configurable**: WalacTV ya ofrece el siguiente episodio al entrar en créditos o al terminar, pero siempre con acción explícita. Faltan preferencias de autoplay, auto-skip de intro/resumen, aviso de «¿Sigues viendo?» y continuidad de versión/idioma entre episodios.
3. **Biblioteca madura**: «Mi lista» es una cuadrícula de favoritos y series seguidas, sin filtros, orden, búsqueda interna ni historial de visionado consultable. Netflix y Nuvio convierten la biblioteca en una superficie de gestión.
4. **Control parental y modo infantil**: no hay PIN, perfiles infantiles, límites de madurez ni bloqueo de categorías/canales/títulos. En un hogar con IPTV privada es una función de seguridad, no un adorno.
5. **Descubrimiento con intención y memoria**: Inicio muestra filas útiles pero genéricas (Cinemeta, categorías del proveedor). Faltan señales explícitas («Me gusta», «No me interesa», «Ya la vi»), reordenar/ocultar filas y recomendaciones basadas en lo que la persona ya ve.
6. **Avisos y recordatorios**: no existen notificaciones de nuevos episodios de series seguidas, recordatorios de eventos deportivos ni estrenos próximos. Netflix tiene «Remind Me»; Nuvio tiene notificaciones push de episodios.
7. **Ficha más completa**: ya hay sinopsis, reparto, miniaturas de episodios y segmentos. Faltan tráiler, «Más como esto» y fecha del próximo episodio/estreno.
8. **Plataforma de salón y móvil**: no hay PWA instalable, controles de sesión de medios ni casting. Nuvio y Netflix son nativos en TV/móvil; WalacTV es web responsive.

### Recomendación priorizada

| Prioridad | Oportunidad | Origen principal | Impacto | Esfuerzo |
|---|---|---|---|---|
| 1 | Preferencias de audio/subtítulos, estilo de subtítulos y velocidad | Netflix + Nuvio | Alto | Medio |
| 2 | Maratón configurable: auto-skip, autoplay siguiente, «¿Sigues viendo?» | Netflix + Nuvio | Alto | Medio |
| 3 | Mi lista con filtros/orden/búsqueda + Historial de visionado | Netflix + Nuvio | Alto | Bajo-Medio |
| 4 | Control parental, PIN y modo infantil | Netflix + Nuvio | Alto | Medio-Alto |
| 5 | Inicio personalizable + feedback («No me interesa», «Ya la vi», «Me gusta») | Netflix + Nuvio | Medio-Alto | Bajo-Medio |
| 6 | Ficha enriquecida: tráiler, «Más como esto», próximo episodio | Netflix + Nuvio | Medio-Alto | Medio |
| 7 | Recordatorios y notificaciones (series seguidas, eventos, estrenos) | Netflix + Nuvio | Medio-Alto | Medio-Alto |
| 8 | Listas/colecciones personalizadas | Nuvio | Medio | Medio |
| 9 | PWA instalable + Media Session (y casting como fase posterior) | Netflix + Nuvio | Medio | Bajo-Medio |
| 10 | Descargas offline y perfiles de hogar completos | Netflix + Nuvio | Alto solo en nicho | Alto-Largo |

---

## Metodología y alcance

- **Netflix**: Help Center oficial y documentación pública de planes/funciones, cobertura de prensa y reseñas verificadas en 2026 (perfiles, descargas, «My Netflix», «Remind Me», valoraciones, controles parentales, reproducción, accesibilidad, juegos, eventos en directo y pruebas de IA). Netflix varía funciones por país, plan y dispositivo; esta investigación recoge las capacidades documentadas, no una matriz cerrada de disponibilidad.
- **Nuvio**: wiki comunitaria de Nuvio (Features, Settings, Player Settings, UI & Customization, Profiles, Collections, Integrations) actualizada en diciembre de 2026, y comparativas públicas Nuvio/Stremio. Nuvio es una app nativa Android/TV/Windows (iOS por sideload); no hay versión web oficial. El wiki es mantenido por la comunidad, así que se contrastó lo esencial entre varias páginas.
- **WalacTV**: código actual (`apps/api`, `apps/web`), especificaciones OpenSpec vigentes, `DESIGN.md`, `PRODUCT.md`, `README.md` y cambios en curso. Se consideró el estado sin asumir implementadas las propuestas abiertas.
- **Criterio**: solo se recomiendan funciones compatibles con el producto (fuente IPTV privada, seguridad en Go, sin exponer URLs/credenciales, tema oscuro, español, sin copiar marcas/recursos de Nuvio o Netflix).

---

## Matriz comparativa

Leyenda: ✅ existe, ◐ parcial o con límites, ❌ no existe.

### A. Cuenta, hogar y control parental

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Cuentas separadas con biblioteca y progreso propios | ✅ hasta 5 perfiles por cuenta | ✅ hasta 6 perfiles por cuenta | ✅ usuarios/administración | WalacTV ya resuelve aislamiento por cuenta; no hacen falta subperfiles para uso individual |
| Perfiles con historial, lista y recomendaciones independientes | ✅ | ✅ | ◐ cada usuario ya es, de facto, un perfil | Los perfiles de hogar solo tendrían sentido si varias personas comparten una misma fuente IPTV |
| PIN por perfil | ✅ | ✅ | ❌ | Útil para evitar que un menor entre al perfil adulto o cambie ajustes |
| Perfil infantil / modo niños con UI simplificada | ✅ | ❌ (hay perfiles con PIN, no modo infantil específico) | ❌ | Función de hogar; alto valor si hay niños |
| Clasificación por madurez | ✅ por perfil | ❌ | ❌ | Depende de TMDB/inferencia; en IPTV conviene combinar metadatos + categorías + bloqueo manual |
| Bloqueo de series/categorías/franquicias | ✅ (bloqueo de franquicia añadido en diciembre de 2026) | ◐ colecciones ocultas | ❌ | El bloqueo por categoría/grupo es más fiable en IPTV que por franquicia |
| Proteger ajustes/cierre con PIN | ✅ | ✅ | ❌ | Parte del mismo paquete de control parental |
| Perfil recordado al abrir / cambiar perfil | ✅ | ✅ | ❌ (hay sesión única) | Solo relevante con perfiles de hogar |
| Clonar configuración entre perfiles | ❌ | ✅ | ❌ | Muy específico de Nuvio; poco valor aquí |
| Exportar/importar configuración y biblioteca | ❌ | ✅ backup de configuración | ❌ | Podría ser un export/import de biblioteca (favoritos, seguidos, progreso); valor medio, con privacidad cuidada |

### B. Inicio, descubrimiento y recomendaciones

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Portada editorial con un título destacado | ✅ | ✅ hero con arte | ✅ | Ya cubierto |
| «Continuar viendo» agrupado por serie | ✅ | ✅ | ✅ | Ya cubierto |
| Recomendaciones personalizadas por gusto | ✅ motor propio | ✅ Trakt/MDBList/addons | ◐ filas populares/tendencias/categorías del proveedor | Gran oportunidad; requiere señales de gusto e identidad TMDB |
| Valoración explícita (me gusta / no me gusta / me encanta) | ✅ pulgar arriba/abajo/doble pulgar | ◐ vía MDBList/Trakt | ❌ | Empezar simple: «Me gusta / No me interesa / Ya la vi» local, sin prometer algoritmo |
| «No me interesa» / afinar recomendaciones | ✅ (AI Discover permite descartar y recordar) | ◐ ocultar colecciones | ❌ | Bajo coste, alto efecto percibido |
| Reordenar, ocultar o fijar filas de Inicio | ◐ filas curadas por Netflix | ✅ control total por catálogo/colección | ❌ | Muy útil para limpiar categorías del proveedor |
| Ocultar contenido no estrenado | ❌ | ✅ | ❌ | Depende de fechas TMDB; evitar inventar disponibilidad |
| Filas «Top 10» / tendencias con ranking | ✅ | ◐ catálogos | ◐ fila Tendencias si existe categoría | Añadir números de ranking es cosmético y barato si hay datos |
| Descubrimiento por estado de ánimo / tema (AI Discover) | ✅ prueba limitada EE. UU., TV, inglés (nov 2026) | ❌ | ❌ | Se puede experimentar sin IA: filtros por género, duración, ánimo curado |
| Búsqueda global con historial | ✅ | ✅ | ✅ | Ya cubierto |
| Búsqueda por reparto/director o lenguaje natural | ◐ búsqueda; IA en pruebas | ◐ metadata | ❌ | Posible fase posterior; primero metadatos de reparto ya existentes |
| Tráilers/previews automáticos en Inicio | ✅ (desactivables) | ✅ (autoplay configurable) | ❌ | No recomendado en Inicio por datos/ruido; sí tráiler bajo demanda en ficha |
| Categorías por código numérico (Netflix) | ✅ | ❌ | ❌ | No aplica a IPTV; los grupos del proveedor ya cumplen esa función |
| «Play Something» aleatorio | ❌ retirado por poco uso | ❌ | ❌ | No merece la pena copiarlo |

### C. Biblioteca e historial

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Mi lista | ✅ hasta 2000 títulos | ✅ biblioteca/watchlist vía Trakt/local | ✅ favoritos + series seguidas | Ya cubierto en lo esencial |
| Filtros de Mi lista (películas/series/iniciadas/sin iniciar) | ✅ móvil | ◐ catálogos | ❌ | Bajo esfuerzo, valor claro |
| Orden de Mi lista (añadido, A-Z, estreno, sugerido) | ✅ | ✅ | ❌ | Bajo esfuerzo |
| Búsqueda dentro de Mi lista | ✅ | ✅ | ❌ | Bajo esfuerzo |
| Historial de visionado consultable | ✅ (ver, descargar, eliminar) | ✅ historial/Trakt | ◐ estados por título; no hay pantalla de historial | Dato ya persistido en gran parte; falta superficie |
| Seguir series completas | ◐ seguimiento por serie | ✅ | ✅ | Ya cubierto |
| Continuar viendo con acciones (visto, ocultar, reiniciar) | ◐ quitar de la fila | ✅ | ✅ | WalacTV ya es más fino que Netflix aquí |
| «Próximamente» en la biblioteca | ✅ Remind Me / Coming Soon | ✅ próximos episodios | ❌ | Ver bloque de recordatorios |
| Ocultar/spoiler de episodios no vistos | ❌ | ✅ difuminar miniaturas | ❌ | Barato y útil para series |
| Próximo episodio desde el más lejano vs. más reciente | ❌ | ✅ preferencia | ❌ | útil en revisionados; valor medio |
| Listas personalizadas con nombre | ❌ (solo Mi lista) | ✅ colecciones con carpetas y layouts | ❌ | Diferencial interesante frente a Mi lista única |

### D. Reproducción, accesibilidad y maratón

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Selector de pistas de audio y subtítulos | ✅ | ✅ | ✅ (nativo/HLS/probe) | Ya cubierto |
| Idioma preferido de audio/subtítulos recordado y preseleccionado | ✅ | ✅ (principal y secundario) | ❌ | Alta fricción diaria; gran prioridad |
| Subtítulos forzados / solo idiomas preferidos | ✅ vía preferencias | ✅ | ❌ | Parte de las preferencias de pistas |
| Estilo de subtítulos (tamaño, color, fondo, contorno, negrita, posición) | ✅ | ✅ | ❌ | `::cue` permite una primera versión sin tocar el vídeo |
| Subtítulos externos descargados (OpenSubtitles) | ◐ propio catálogo | ✅ addons | ❌ | Depende de servicio externo/API key; fase posterior |
| Renderizado avanzado ASS/SSA (libass) | — | ✅ | ❌ | Solo si hay anime/fansubs; muy específico |
| Velocidad de reproducción | ✅ móvil | ✅ gesto mantener para acelerar | ❌ | Barato en HTML5 y valorado en móvil/estudio |
| Auto-skip de intro/resumen | ✅ Skip Intro / Skip Recap | ✅ configurable y automático | ◐ aviso manual con IntroDB | WalacTV ya detecta segmentos; falta preferencia |
| Siguiente episodio al entrar en créditos/outro | ✅ | ✅ | ✅ oferta manual en créditos/fin | Ya cubierto; falta autoplay opcional |
| Autoplay de siguiente episodio | ✅ (desactivable) | ✅ | ❌ (siempre explícito) | Cambio de producto: requiere opt-in y respetar lease/cierre |
| «¿Sigues viendo?» tras varios episodios | ✅ | ✅ | ❌ | Evita reproducciones olvidadas y consumo de conexiones |
| Recordar grupo/versión/idioma entre episodios | ✅ mismo título | ✅ binge group y enlace | ◐ conserva versión al resolver episodio equivalente | Reforzar continuidad de audio/subtítulos entre episodios |
| Gestos táctiles (doble toque, deslizar para buscar/volumen/brillo) | ◐ | ✅ | ◐ botones ±10 s y barra | Mejora móvil de coste bajo-medio |
| Controles en pantalla de bloqueo / sesión de medios | ✅ nativo | ✅ nativo | ❌ | Media Session API es barato en navegadores compatibles |
| Picture-in-Picture | ✅ móvil | ✅ nativo | ✅ | Ya cubierto |
| Pantalla completa, auto-ocultar controles, atajos | ✅ | ✅ | ✅ (±10 s, espacio, flechas) | Ya cubierto |
| Elección de motor/decodificador, aceleración, fallback de códec | ✅ multi-dispositivo | ✅ ExoPlayer/libmpv/AVFoundation, DV, HDR, etc. | ◐ HTML5 + conversión H.264/AAC | Web no permite elegir motor; ya hay fallback útil. Solo añadir estadísticas si se necesita diagnóstico |
| Buffer/red/P2P/descarga paralela, cache en disco | — | ✅ Android TV | ❌ | Específico de P2P/TV nativa; en web no aplica igual |
| Reproducir en reproductor externo (VLC, MX Player) | ❌ | ✅ | ❌ | Riesgo de exponer URL del proxy; no recomendado en web |
| Ajustes avanzados de audio (downmix 5.1→2.0, canales, retardo, saltar silencios) | ◐ | ✅ | ❌ | Nicho; downmix podría ir por la conversión FFmpeg existente si se pide |
| Bloqueo de pantalla táctil durante reproducción | ✅ | — | ❌ | Bajo coste en móvil; evita toques accidentales en niños |
| «Saltar silencios» / delay de audio por dispositivo | — | ✅ | ❌ | Muy nicho; no prioritario |

### E. Metadatos, tráileres y avisos

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Sinopsis y arte localizado | ✅ | ✅ TMDB | ✅ TMDB bajo demanda | Ya cubierto |
| Reparto | ✅ | ✅ | ✅ | Ya cubierto |
| Miniaturas de episodios | ✅ | ✅ | ✅ TMDB | Ya cubierto |
| Tráiler | ✅ | ✅ (Streailer/addons, en ficha/inicio) | ❌ | Buen añadido con carga explícita |
| «Más como esto» | ✅ | ✅ Trakt/MDBList | ❌ | Debe filtrarse contra catálogo disponible para no llevar a callejones sin salida |
| Puntuaciones agregadas (IMDb, RT, Metacritic, Letterboxd…) | ✅ | ✅ MDBList | ◐ TMDB | Opcional con API key de MDBList; no bloqueante |
| Próximo episodio / fecha de estreno / cuenta atrás | ✅ Coming Soon | ✅ próximos episodios | ❌ | Depende de identidad TMDB; degradar con elegancia |
| Recordatorio de estreno («Remind Me») | ✅ | ✅ notificaciones móviles | ❌ | Combinar con calendario/notificaciones |
| Aviso de nuevo episodio de serie seguida | ◐ notificaciones app | ✅ push móvil | ❌ | Alto valor para series seguidas |
| Calendario de eventos deportivos con recordatorio | ❌ | ❌ | ◐ cartelera y canales | Fácil de potenciar: es una ventaja propia de WalacTV |
| Advertencias de contenido | ✅ clasificación por madurez | ✅ avisos parentales personalizados | ❌ | Unir a control parental |

### F. Directo, TV y plataforma

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Televisión en directo con guía EPG | ❌ | ❌ | ✅ proveedor + XMLTV externa | WalacTV ya es superior aquí |
| Multivista | ❌ | ❌ | ✅ 2×2 | Ya cubierto |
| Zapping ordenado, favoritos y recientes en directo | ❌ | ❌ | ✅ | Ya cubierto |
| Eventos deportivos mapeados a canales | ◐ eventos en directo propios | ❌ | ✅ | Ya cubierto; añadir recordatorios/ICS |
| Guía en rejilla con «Ahora» y carga progresiva | ❌ | ❌ | ✅ | Ya cubierto |
| Catch-up / TV a la carta del proveedor | ❌ | ❌ | ❌ | Solo si el proveedor lo permite de forma verificable; no asumir |
| Descargas offline | ✅ móvil/tablet/Windows, Smart Downloads, Downloads for You | ✅ móvil | ❌ | Web/PWA complejo y sensible a límites del proveedor |
| Apps nativas/TV | ✅ amplia | ✅ Android/TV/Windows | ❌ (web) | PWA instalable es el paso natural; luego casting |
| Chromecast / AirPlay | ✅ | ◐ vía apps/dispositivo | ❌ | Media Session/PWA primero; Cast requiere HTTPS y SDK |
| Televisión por Internet con mando (D-pad) | ✅ | ✅ | ◐ web responsive/foco | Modo TV con navegación espacial sería un salto |
| Sincronización entre dispositivos de progreso/biblioteca | ✅ | ✅ | ✅ PostgreSQL por cuenta | Ya cubierto (y Trakt como puente) |
| Control de dispositivos/sesiones activas | ✅ | ✅ | ◐ sesión única + playbacks con lease | Podría exponerse «dispositivos/sesiones activas» con cierre remoto |
| Juegos móviles / contenido interactivo | ✅ | ❌ | ❌ | Fuera de alcance |
| Eventos deportivos en directo propios | ✅ WWE/NFL/boxeo | ❌ | ✅ (canales IPTV) | Ya cubierto |

### G. Integraciones y ecosistema

| Capacidad | Netflix | Nuvio | WalacTV | Lectura |
|---|---|---|---|---|
| Trakt | ❌ | ✅ | ✅ | Ya cubierto |
| Simkl | ❌ | ✅ | ❌ | Alternativa secundaria; solo si se pide |
| MDBList (listas, estado, notas) | ❌ | ✅ | ❌ | Opcional avanzado |
| TMDB enriquecido (arte, reparto, tráileres, localización) | — | ✅ | ✅ bajo demanda | Ampliar campos usados (vídeos, recomendaciones, fechas) |
| Addons Stremio / plugins de scraping | ❌ | ✅ | ❌ | Descartado: no encaja con IPTV privada ni con el modelo de seguridad |
| Torrents, Debrid, Usenet, P2P | ❌ | ✅ | ❌ | Descartado |
| Cuenta web para gestionar perfiles/colecciones | ✅ | ✅ | — | Solo aplicaría si se añaden perfiles/colecciones |
| Copia de seguridad de configuración | ❌ | ✅ | ❌ | Ver export/import de biblioteca |

---

## Oportunidades recomendadas en detalle

Las estimaciones de esfuerzo son orientativas (Bajo: días; Medio: 1–3 semanas; Alto: más de 3 semanas de trabajo completo con pruebas y migraciones).

### 1. Preferencias de reproducción persistentes y subtítulos legibles (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix guarda idioma de audio/subtítulos, subtítulos forzados y apariencia de subtítulos (tamaño, estilo, color, fondo, opacidad, sombra), además de velocidad de reproducción en móvil.
- Nuvio permite idioma principal y secundario de audio y subtítulos, forzar subtítulos, filtrar pistas a idiomas preferidos, estilizar subtítulos (tamaño, negrita, color, contorno, fondo, desplazamiento vertical), recordar retardo de audio por dispositivo y velocidad con gesto.

**Situación de WalacTV**
- El reproductor muestra las pistas disponibles y permite elegirlas, pero la elección no persiste entre reproducciones ni entre episodios.
- Los subtítulos de texto pueden extraerse en conversión; el estilo depende del renderizado por defecto del navegador.

**Propuesta**
- Ampliar preferencias de cuenta (`/account/preferences` o equivalente) con: idioma de audio preferido, idioma de subtítulos preferido, subtítulos forzados sí/no, velocidad por defecto y estilo de subtítulos. Guardar con migración aditiva.
- Preselección automática de pistas al abrir un VOD: buscar coincidencia por idioma normalizado (`es`, `es-ES`, `spa`…), con fallback a pista por defecto; si no hay coincidencia, no forzar.
- Estilo de subtítulos con CSS `::cue` en una primera fase (tamaño, color, fondo, contorno, posición básica); una fase posterior puede usar WebVTT con estilos o renderizado propio si hace falta.
- Velocidad de reproducción discreta en el menú (0,75×, 1×, 1,25×, 1,5×) solo VOD; no afecta al cálculo de progreso porque `currentTime` sigue siendo tiempo de medio.
- Mantener selección de audio/subtítulos entre episodios de la misma serie cuando exista la misma pista.

**Límites**
- No todos los streams HLS/MKV exponen pistas en el navegador; ya hay panel de pistas y conversión con selección de audio/subtítulos, así que la preferencia debe aplicarse a ambas vías.
- No prometer subtítulos externos todavía: eso requiere integración con OpenSubtitles u otro proveedor y gestión de API keys.

**Impacto**: alto en VOD de idiomas mezclados (muy común en listas IPTV). **Esfuerzo**: medio.

### 2. Maratón configurable (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix: autoplay del siguiente episodio (desactivable), saltar intro/resumen, siguiente episodio desde créditos, «¿Sigues viendo?».
- Nuvio: auto-skip de intro/outro/resumen con IntroDB/AniSkip/Anime Skip, filtros y segmentos personalizados, autoplay de siguiente episodio con umbral, preferencia de grupo de binge y reutilización de enlace, «Are You Still Watching?» tras N episodios.

**Situación de WalacTV**
- Ya consulta segmentos IntroDB (intro, resumen, créditos) y muestra avisos manuales para saltarlos; al entrar en créditos ofrece el siguiente episodio con acción explícita, y al terminar también.
- No hay autoplay, no hay auto-skip configurable, no hay aviso de inactividad.

**Propuesta**
- Preferencia por cuenta: «Saltar intro automáticamente» y «Saltar resumen automáticamente» (por defecto apagado). Aplicar solo si el segmento es válido y el vídeo no está en pausa/error.
- Preferencia «Reproducir siguiente episodio automáticamente» (por defecto apagado, por coherencia con la spec actual de elección explícita). Si se activa, al llegar al segmento de créditos o al umbral de fin, cerrar la reproducción anterior y crear el nuevo playback/lease como ya hace el salto manual.
- «¿Sigues viendo?» opcional tras N episodios o X minutos sin interacción: pausar y pedir confirmación antes de continuar; esto además evita consumir conexiones del proveedor.
- Para autoplay, decidir umbral: inicio de créditos (si hay segmento `outro`) o fin del vídeo si no lo hay. Mantener siempre opción de cancelar y no encadenar si falla la carga.
- Mantener el resolvedor actual de episodio equivalente por versión/idioma; documentar si se conserva la pista preferida.

**Límites**
- La spec actual `vod-player-experience` exige elección explícita para el siguiente episodio. Cambiarla requiere actualizar la especificación con un escenario de preferencia activada y salvaguardas (sin reproducción automática en primer episodio, respeto de lease, cancelación accesible).
- No copiar el “binge group” de addons de Nuvio: en IPTV equivale a conservar versión/idioma del episodio anterior, que ya está bastante resuelto.

**Impacto**: alto en series. **Esfuerzo**: medio.

### 3. Biblioteca madura: Mi lista filtrable e Historial (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix permite filtrar Mi lista (series/películas, empezadas/sin empezar), ordenar (sugerido, añadido, A-Z, estreno) y buscar dentro; tiene historial de visionado consultable y descargable.
- Nuvio permite ordenar Continuar viendo, ocultar/spoilers, próximos episodios y colecciones.

**Situación de WalacTV**
- «Mi lista» muestra favoritos y «Series que sigues» sin controles. El estado visto/oculto y el progreso ya existen por elemento (`library_item_state`, `progress`).
- No hay pantalla de historial ni de «Vistos».

**Propuesta**
- Añadir a Mi lista: filtros por tipo (Película/Serie/Canal), estado (Sin empezar/En curso/Visto), etiqueta de seguimiento y orden (Añadido recientemente, A-Z, Estreno si TMDB lo aporta). Búsqueda local en la lista.
- Añadir pestaña/sección «Historial»: elementos vistos o con progreso, ordenados por última actividad; acciones ver ficha, volver a ver, marcar visto/no visto, quitar de la lista. Enlazar con Trakt cuando aplique y mostrar estado de sincronización ya existente.
- Mantener «Mis favoritos» y «Series que sigues» como bloques o filtros de la misma biblioteca para no duplicar pantallas.

**Impacto**: alto para uso diario; bajo riesgo técnico. **Esfuerzo**: bajo-medio (lecturas API + UI; posible migración solo si se añaden metadatos de lista).

### 4. Control parental, PIN y modo infantil (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix: perfiles infantiles, clasificación por madurez, PIN de perfil, restricciones por título, bloqueo de franquicias, historial de visionado de menores, ajustes de autoplay al dormir.
- Nuvio: perfiles con PIN y ajustes de contenido/avisos.

**Situación de WalacTV**
- Cada cuenta tiene su propia fuente cifrada; no hay PIN ni restricciones. En un hogar probablemente se comparte una cuenta/fuente o se crean cuentas con ayuda de administración.
- Filtrar solo en cliente no es suficiente: hay que aplicar la restricción en Go sobre catálogo, búsqueda, guía, eventos y metadata.

**Propuesta (por fases)**
1. **Modo restringido por cuenta con PIN**: activar bloqueo infantil; al activarlo se pide PIN para salir, cambiar ajustes o desbloquear contenido. El PIN se guarda con hash (como contraseñas) y nunca en claro.
2. **Reglas de contenido**: bloquear categorías/grupos completos (ej. «Adultos», «XXX»), canales concretos y términos de título; opcionalmente usar clasificación de madurez TMDB cuando exista identidad (TV-MA/18 → bloqueado en infantil), y rating por defecto si falta.
3. **Modo infantil**: Inicio y navegación reducidos a contenido permitido, sin Ajustes peligrosos, sin búsqueda de grupos bloqueados, sin acceso a directo adulto; guía filtrada.
4. **Ocultar/confirmar autoplay** dentro del modo infantil; opcionalmente límite de episodios.

**Límites**
- La cobertura de TMDB no es total en catálogos IPTV enormes; el bloqueo por categoría/grupo y por título/canal debe funcionar sin TMDB. No inferir madurez solo por título de forma agresiva; mejor falso negativo visible que bloquear contenido legítimo, o permitir lista blanca explícita.
- Si se decide compartir una fuente entre varias personas con perfiles independientes, es un cambio arquitectónico grande (propiedad de fuente por usuario/perfil, progreso, Trakt). Recomendación: empezar con «modo infantil/restringido» sobre la cuenta actual y valorar perfiles completos solo si el usuario confirma que comparte una única fuente.

**Impacto**: alto en hogares. **Esfuerzo**: medio-alto.

### 5. Inicio personalizable y feedback explícito (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix entrena recomendaciones con pulgares, «My List», tráilers vistos y permite afinar/descartar en AI Discover; Inicio se adapta al perfil.
- Nuvio deja reordenar, ocultar y fijar filas/colecciones, ocultar contenido no estrenado y elegir el hero.

**Situación de WalacTV**
- Inicio combina «Seguir viendo» con filas de Cinemeta (populares películas/series) y filas de categorías del proveedor (Netflix, HBO/Max, Tendencias, etc.). No hay control del usuario ni señales de gusto.

**Propuesta**
- Empezar por lo barato y reversible:
  - «Ocultar esta fila» / reordenar filas en Inicio (persistido por usuario).
  - En cada tarjeta de recomendación: «No me interesa» y «Ya la vi»; excluir esos títulos de futuras filas durante un tiempo y de recomendaciones.
  - En ficha/reproductor: «Me gusta» / «No me gusta» (opcionalmente sincronizar con Trakt si está conectado; Trakt soporta ratings, validar contrato).
- Después, personalización real: usar favoritos, series seguidas, historial y ratings para construir filas «Porque te gustó X» / «Recomendado para ti» con las recomendaciones de TMDB de unos pocos títulos semilla, **intersección con el catálogo activo** (usar el mapeo de identidades existente) y caché por usuario. Si no hay identidad suficiente, degradar a filas populares/categoría sin bloquear Inicio.
- Una versión sencilla de «AI Discover» sin LLM: un diálogo «¿Qué te apetece?» con géneros, duración (<90 min, 90-120, etc.), estado de ánimo curado («Ligero», «Intenso», «En familia», «Para dormir») que filtra el catálogo local. Evaluar después si merece IA generativa; no es necesaria para validar el valor.

**Límites**
- La calidad depende del enriquecimiento de identidades TMDB (trabajo ya existente). No mostrar recomendaciones de títulos que no estén en la fuente del usuario.
- Evitar un motor de ML pesado; primero reglas transparentes y feedback local. La personalización debe ser explicable y fácil de resetear.

**Impacto**: medio-alto. **Esfuerzo**: bajo-medio para la fase 1; medio para recomendaciones basadas en semillas.

### 6. Ficha enriquecida: tráiler, «Más como esto» y próximo episodio (Prioridad alta)

**Qué hacen Netflix y Nuvio**
- Netflix tiene tráiler, «Más como esto», «Coming Soon», reparto y episodios con fechas.
- Nuvio enriquece con TMDB (arte, reparto, descripciones localizadas), tráileres y «More Like This» (Trakt), además de episodios con miniaturas.

**Situación de WalacTV**
- La ficha ya consume TMDB bajo demanda: póster, panorama, sinopsis, géneros, reparto, duración, episodios con miniatura y datos técnicos. No usa vídeos, recomendaciones ni fechas de emisión.

**Propuesta**
- **Tráiler bajo demanda** en la ficha: obtener vídeos oficiales de TMDB (`append_to_response=videos` o endpoint equivalente) y mostrarlo solo al pulsar; en web, cargar el reproductor embebido de YouTube solo tras consentimiento explícito (CSP y privacidad; `youtube-nocookie.com`), con enlace alternativo a abrir en pestaña si se prefiere no incrustar. Como mínimo, mostrar el botón solo si hay tráiler localizado.
- **«Más como esto»**: usar recomendaciones/similares de TMDB del título y filtrar contra el catálogo del usuario (por identidad verificada o búsqueda exacta ya existente). Mostrar solo coincidencias disponibles, con su versión/enlace de ficha actual.
- **Próximo episodio/estreno**: en series seguidas, consultar `next_episode_to_air`/fechas de TMDB y mostrar «Próximo episodio: T4E2 · fecha» si la identidad está resuelta; si no, no mostrar nada. No prometer que el proveedor tendrá ese episodio: indicar «en tu fuente cuando esté disponible» o simplemente la fecha de emisión.
- **Puntuación agregada (opcional)**: añadir IMDb/RT vía MDBList solo si el usuario configura su API key, o limitarse a TMDB por ahora.

**Límites**
- TMDB puede no tener correspondencia para algunos títulos IPTV; los campos deben ser aditivos y nunca bloquear la reproducción.
- La CSP actual solo permite `image.tmdb.org` en imágenes; incrustar YouTube exige revisar CSP y decidir si se acepta una carga de terceros solo a petición del usuario. Alternativa: abrir en pestaña nueva sin iframe.

**Impacto**: medio-alto. **Esfuerzo**: medio.

### 7. Recordatorios y notificaciones (Prioridad media-alta)

**Qué hacen Netflix y Nuvio**
- Netflix «Remind Me» para estrenos futuros; aviso cuando llega la fecha y paso a Mi Lista.
- Nuvio notificaciones push en móvil cuando se estrena un episodio de una serie que sigues, con notificación de prueba.
- Trakt/Simkl funcionan como calendario externo.

**Situación de WalacTV**
- «Series que sigues» existe, pero no avisa de nada. «Eventos» muestra la cartelera deportiva y canales, pero no permite recordar un evento. No hay service worker ni push.

**Propuesta**
- **Centro de avisos dentro de la app** (campana/indicador): nuevos episodios detectados para series seguidas, eventos deportivos favoritos en las próximas horas, estrenos de títulos de Mi Lista. Persistido, con estado leído/no leído.
- **Recordatorio de eventos deportivos**: botón «Recordármelo» en `/eventos`, aviso en la app 15/30 min antes; exportar `.ics` (bajo coste, sin infraestructura push) como primera entrega.
- **Aviso de nuevo episodio**: detectar por dos vías: (a) aparición de episodio nuevo en la fuente durante la sincronización del catálogo para series seguidas (señal fiable de disponibilidad real); (b) fecha de emisión TMDB para «próximamente» (sin afirmar disponibilidad). Evitar duplicados y spam.
- **Web Push opcional** (fase posterior): service worker + suscripción push por dispositivo, VAPID privada en entorno, preferencias por tipo de aviso y hora silenciosa. Requiere HTTPS en producción (ya está) y que el usuario lo active explícitamente. En iPhone requiere PWA instalada, así que PWA es prerrequisito.
- Enviar notificaciones sin URLs privadas de proveedor ni títulos que revelen contenido sensible si el usuario bloquea previsualizaciones.

**Límites**
- `API_REPLICAS=1` y trabajos en memoria: los avisos deben ser durables/idempotentes (patrón outbox ya usado por Trakt) o un scheduler con lock persistente; no depender de RAM.
- La detección de episodios nuevos en la fuente depende de que la sincronización del catálogo los vea; TMDB puede dar fechas sin que el proveedor los tenga. Etiquetar claramente «disponible en tu fuente» vs. «fecha de emisión».

**Impacto**: medio-alto, sobre todo para series seguidas. **Esfuerzo**: medio-alto.

### 8. Listas y colecciones personalizadas (Prioridad media)

**Qué hacen Netflix y Nuvio**
- Netflix solo tiene Mi Lista (sin listas con nombre).
- Nuvio permite colecciones con carpetas, fuentes (catálogo, TMDB, Trakt), layouts de pestañas/filas y portada propia.

**Situación de WalacTV**
- Solo hay una lista implícita (favoritos + series seguidas). No hay listas con nombre.

**Propuesta**
- **Listas con nombre** por usuario: crear/renombrar/borrar, añadir desde ficha/menú de tarjeta, orden manual o por añadido, filtros/orden, portada opcional (póster/panorámica de un elemento).
- Mantener Mi Lista como lista predeterminada o «favoritos» separada, para no romper el corazón existente.
- Fase 2: listas inteligentes basadas en filtros guardados (ej. «Películas de acción en español 4K no vistas»), que reutilizan el motor de filtros del catálogo.
- No copiar el formato de colecciones comunitarias de Nuvio ni URLs externas de fuentes.

**Impacto**: medio; muy valorado por usuarios organizadores. **Esfuerzo**: medio (migración aditiva de tablas de listas/items; API CRUD; UI de gestión y añadir desde ficha).

### 9. PWA instalable, Media Session y casting (Prioridad media)

**Qué hacen Netflix y Nuvio**
- Apps nativas en móvil/TV con sesión de medios en pantalla de bloqueo, controles de reproducción del sistema y casting.
- Nuvio permite reproducir en reproductores externos y tiene apps para Android TV/Windows.

**Situación de WalacTV**
- Web responsive sin manifiesto PWA ni service worker; sin Media Session; sin casting.

**Propuesta**
- **PWA**: `manifest.webmanifest` (nombre, iconos, colores, `display: standalone`), service worker mínimo con caché de shell/app y pantalla de sin conexión; instalación en Android/escritorio/iOS. No cachear medios ni respuestas API privadas. Es también prerrequisito para Web Push en iOS.
- **Media Session API**: título, artista/episodio, portada y acciones (play/pause/seek) en pantallas de bloqueo/teclados multimedia; coste bajo.
- **Casting**: primero evaluar Chromecast (Google Cast SDK + HTTPS + CSP + receiver) y AirPlay (Safari) como proyectos separados; no mezclar con PWA. Mientras tanto, Media Session + atajos de teclado resuelven el uso en sofá con PC conectado.
- **Navegación D-pad/modo TV**: si se quiere experiencia de sofá real, revisar foco y scroll espacial; es más trabajo que PWA y conviene validar primero.

**Impacto**: medio. **Esfuerzo**: bajo-medio (PWA + Media Session); alto (casting).

### 10. Descargas offline (Prioridad baja / exploratoria)

**Qué hacen Netflix y Nuvio**
- Netflix: descargas en móvil/tablet/Windows, Smart Downloads (borra visto y descarga siguiente en Wi-Fi) y Downloads for You (descarga automática curada).
- Nuvio: descargas en app móvil.

**Situación de WalacTV**
- No hay descargas; el proxy de medios sirve el stream con autorización y lease. El navegador no almacena copias.

**Propuesta**
- Solo explorar si hay necesidad real de viaje/sin conexión. Un enfoque web (PWA) exigiría: descarga de VOD por proxy autenticado a `Cache Storage`/IndexedDB (con cuotas), cifrado o no del contenido local, límites por cuenta/dispositivo, limpieza automática, verificación de lease/expiración, y compatibilidad con códecs del navegador. Además puede chocar con límites del proveedor y con derechos de contenido.
- No es un buen primer proyecto; si se hiciera, empezar por un único archivo VOD compatible y almacenamiento gestionado, sin prometer Smart Downloads.
- Alternativa razonable a corto plazo: botón «Descargar» para guardar el VOD original en el dispositivo (si el navegador lo permite y el proveedor lo admite), con aviso de tamaño y sin offline dentro de la app.

**Impacto**: alto solo para un nicho. **Esfuerzo**: alto. **Riesgo**: alto.

---

## Otras funciones de Netflix/Nuvio evaluadas y no recomendadas (o para más adelante)

| Función | Origen | Decisión |
|---|---|---|
| Addons Stremio, plugins, agregadores de streams | Nuvio | **No copiar.** Modelo de scraping/P2P ajeno a IPTV privada y a las reglas de seguridad del proyecto |
| Torrents, Debrid (TorBox/Premiumize), Usenet, P2P, caché en disco P2P | Nuvio | **No copiar.** Cambia el producto y añade riesgos legales/operativos |
| Reproductor externo (VLC, MX Player, Just Player) | Nuvio | **No en web.** Exponer URLs internas del proxy o credenciales rompe el aislamiento; si se necesita, estudiar protocolo local seguro |
| Juegos móviles, Netflix Playground, Game Night, Watch & Play | Netflix | **Fuera de alcance** |
| «Play Something» / botón aleatorio | Netflix (retirado) | **No**, Netflix lo retiró por poco uso |
| Anuncios, planes, facturación, descargas por plan | Netflix | **No aplica** |
| Perfiles completos con fuente independiente dentro de una cuenta | Netflix/Nuvio | **Evaluar solo si se comparte una fuente.** Con cuentas separadas actuales ya hay aislamiento; un «modo infantil/PIN» cubre el caso de hogar con menos coste |
| Búsqueda por lenguaje natural / chat / IA generativa | Netflix AI Discover (prueba), tendencias | **Fase posterior.** Primero filtros por ánimo/género/duración sin IA ni coste por consulta |
| AniSkip / Anime Skip / matching de IDs de anime / libass para ASS | Nuvio | **Nicho.** Solo si el usuario consume anime fan-sub; IntroDB y subtítulos de texto ya cubren lo común |
| Downmix 5.1→2.0, canales, saltar silencios, retardo de audio | Nuvio | **Nicho.** Downmix podría apoyarse en FFmpeg existente bajo demanda; no prioritario |
| Buffer/red/HTTP2/conexiones paralelas | Nuvio Android TV | **No aplica en web** de la misma forma; el proxy y HLS ya gestionan el transporte |
| Agregación de notas (MDBList, IMDb, RT, Metacritic) | Nuvio/Netflix | **Opcional.** Requiere API key de terceros; posponer |
| Simkl / MDBList como trackers | Nuvio | **Opcional.** Trakt ya cubre el caso principal |
| Backup/export de configuración global | Nuvio | **Bajo valor** salvo export/import de biblioteca; no prioritario |
| Bloqueo de franquicias por título | Netflix (dic 2026) | **Depende de metadatos.** El bloqueo por categoría/canal/título es más fiable en IPTV |
| Traducción automática de títulos/sinopsis | Nuvio (addon Toast Translator) | **No prioritario.** TMDB ya se pide por idioma de cuenta |
| Previews/tráilers automáticos en Inicio | Netflix/Nuvio | **No por defecto.** Consume datos y distrae; tráiler manual en ficha |
| «Pantalla bloqueada» táctil / gestos avanzados | Netflix/Nuvio | **Pequeño extra** dentro de preferencias de reproducción si sobra capacidad |
| Historial descargable | Netflix | **Bajo valor**; el historial consultable sí es prioritario |

---

## Lo que WalacTV ya tiene y conviene no volver a «reinventar»

- Biblioteca y progreso persistentes por cuenta en PostgreSQL, con Trakt bidireccional (scrobbles, progreso, cola durable, salud de integración).
- «Seguir viendo», agrupación por serie, acciones de visto/no visto/ocultar/reiniciar, y seguimiento de series completas.
- Búsqueda global con historial, filtros por idioma/categoría/género, orden, URLs profundas recuperables y contexto de navegación.
- TMDB bajo demanda en español con caché persistente; reparto, episodios con miniaturas, pósteres/panorámicas y etiquetas de calidad/idioma.
- Segmentos IntroDB (intro, resumen, créditos), oferta de siguiente episodio al entrar en créditos y al finalizar.
- Reproductor VOD inmersivo con pistas de audio/subtítulos, cambio de versión/idioma, barra con arrastre seguro, conversión FFmpeg H.264/AAC como fallback, diagnóstico de errores, PIP y salida independiente de red.
- Directo con EPG del proveedor y XMLTV externa, guía en rejilla con «Ahora», carga por lotes, zapping ordenado, favoritos/recientes, Multivista 2×2, eventos deportivos mapeados a canales.
- Ajustes de idioma, navegación (vista de canales, sección inicial), progreso y fuente; seguridad de credenciales cifradas y allowlists.

Estas capacidades ya superan a Netflix y Nuvio en el terreno IPTV; el foco debe ponerse en las brechas de experiencia de la tabla de prioridades.

---

## Consideraciones técnicas y de producto para OpenSpec

1. **Preferencias de cuenta**: hoy `users` guarda `preferred_language` y `progress_source` y existe `GET/PUT /api/v1/account/preferences`. Las nuevas preferencias de reproducción pueden extenderse ahí con validación y migración aditiva. No usar `localStorage` como fuente de verdad para decisiones que deban sincronizarse entre dispositivos; sí puede usarse como caché.
2. **Control parental en servidor**: cualquier restricción de contenido debe aplicarse en consultas y respuestas de Go (catálogo, búsqueda, guide, eventos, metadata, playbacks). El cliente puede ocultar, pero no autorizar. El PIN debe almacenarse con hash y las comprobaciones deben tener límite de intentos.
3. **Identidad TMDB**: ya existe mapeo automático y enriquecimiento, pero la cobertura no es universal. Toda función que dependa de TMDB (próximo episodio, tráiler, más como esto, madurez, recomendaciones por semilla) debe ser opcional, degradar con gracia y no bloquear la reproducción ni la ficha base.
4. **Playback y leases**: autoplay, auto-skip y «¿Sigues viendo?» deben respetar el cierre de la reproducción anterior, el lease por cuenta y los límites del proveedor. Cualquier cambio de comportamiento por defecto (hoy el siguiente episodio es explícito) debe reflejarse en la spec `vod-player-experience`.
5. **Cola durable**: los avisos y recordatorios necesitan persistencia idempotente (patrón outbox) y no pueden vivir solo en memoria con `API_REPLICAS=1`; si se añade push, documentar variables/VAPID y el requisito de service worker/HTTPS.
6. **Privacidad y CSP**: tráiler incrustado de YouTube requiere decisión explícita sobre `frame-src`/`connect-src` y carga bajo clic. Las notificaciones no deben incluir URLs del proveedor ni títulos si el usuario activa previsualizaciones discretas. Las descargas offline son el punto de mayor riesgo (contenido, almacenamiento, límites del proveedor).
7. **Hogar**: antes de perfiles completos, confirmar si el caso real es «varias personas comparten una cuenta/fuente». Si no, el modo infantil/PIN y las cuentas actuales cubren el 80% con mucho menos riesgo.
8. **No romper lo existente**: añadir secciones/filtros debe conservar URLs profundas, filtros al volver del reproductor, foco/teclado, 44 px táctiles, `prefers-reduced-motion` y el diseño Coral editorial.

---

## Preguntas para decidir el siguiente paso

- ¿El hogar comparte una única cuenta/fuente IPTV o cada persona tiene la suya? (define si priorizar «modo infantil/PIN» o «perfiles completos».)
- ¿Preferimos empezar por fricción de reproducción (pistas/subtítulos/maratón) o por organización (Mi lista/historial/Inicio)?
- ¿Se acepta Web Push (implica PWA y service worker, con limitaciones en iOS) o preferimos empezar con centro de avisos en la app + calendario `.ics`?
- ¿`TMDB_API_TOKEN` está activo en producción? Sin él, las funciones de tráiler, próximo episodio y «Más como esto» no tendrían datos.
- ¿Se permite incrustar tráiler de YouTube bajo clic o se prefiere abrir en pestaña nueva para no ampliar la CSP?

---

## Fuentes principales

- Netflix Help Center: *Getting started with Netflix* (perfiles, búsqueda, configuración), *How to use My List*, *How to download titles to watch offline*, *Parental controls on Netflix*, *How to see and download viewing history*, *How to change the appearance of subtitles and captions*.
- Cobertura 2026 de Netflix: planes y funciones (perfiles, descargas, reproducción, 4K/HDR/Atmos, eventos en directo, juegos), *My Netflix* (2023, ampliado a TV), *Remind Me / Coming Soon*, valoraciones con pulgares, bloqueo de franquicias (diciembre 2026) y *AI Discover* (prueba limitada, noviembre 2026; temas/estado de ánimo, ajuste de recomendaciones).
- Nuvio Wiki (actualización 16 de diciembre de 2026): *Features*, *Settings Breakdown*, *Nuvio Player Settings*, *Cross-Platform UI and Customization Guide*, *Profiles*, *Collections*, *Integrations Overview*; guía de addons y comparativa Nuvio vs Stremio de ElfHosted (2026).
- Código y documentación de WalacTV: `apps/api/internal/api/`, `apps/web/src/app/`, `openspec/specs/`, `docs/api-contract.md`, `DESIGN.md`, `PRODUCT.md`, `README.md` y propuestas abiertas en `openspec/changes/`.
