# Tasks

## 1. Portada por idioma

- [x] 1.1 Añadir señal y persistencia por usuario de selección de idiomas de portada; selección vacía sigue Ajustes (es-ES → `es-es`+`es`; es-MX → `es-419`+`es`; en-US → `en`).
- [x] 1.2 Diálogo modal de selección múltiple con «Usar idioma de Ajustes», carga de idiomas de películas y series, y acción Aplicar/Cancelar.
- [x] 1.3 Consultar descubrimiento, estrenos, categorías y artículos de categoría por cada idioma activo y fusionar/deduplicar resultados; las filas sin contenido en esos idiomas desaparecen.

## 2. Inferencia de idioma

- [x] 2.1 Parsear prefijos de título/categoría con espacios y tokens múltiples (`EN -`, `4K-AR -`, `4K-FR-HDR -`, `PT/BR -`, `AF-EN -`), mapeando códigos de país/idioma a idioma de catálogo.
- [x] 2.2 Ignorar prefijos de calidad/plataforma (`4K-AMZ`, `NF`, `TOP`) y evitar falsos positivos (`It: Chapter Two`, `In - ...`, `No sé...`).
- [x] 2.3 Reconocer nombres de idioma completos en categorías (`SVENSKA`, `KURDISH`, `FRANÇAIS`...) sin afectar títulos normales.
- [x] 2.4 Pruebas unitarias con casos reales del proveedor (`language_inference_test.go`).

## 3. Información técnica

- [x] 3.1 Utilidad `media-info.ts` para inferir calidad y normalizar fps/códecs.
- [x] 3.2 Insignia de calidad en carteles de Directo y VOD, guía TV y ficha.
- [x] 3.3 Chips técnicos en reproductor VOD y directo: calidad, resolución real, fps medidos sobre tiempo de medio, códec de vídeo/audio (HLS o inspección FFprobe) y contenedor.
- [x] 3.4 Exponer `video` opcional en `POST /playbacks/{id}/tracks` con FFprobe acotado y prueba de parseo de frame rate.

## 4. Verificación

- [x] 4.1 `ng build` sin errores ni warnings; pruebas Go de idioma, frame rate y guía.
- [x] 4.2 Navegador simulado: portada por Ajustes solo con español, selección múltiple (Inglés+Francés) filtra filas, chips de calidad en tarjetas y chips técnicos en reproductor con `24 fps` medidos.
- [x] 4.3 Catálogo local real re-sincronizado (`POST /catalog/refresh`): `und` en películas bajó de 159 349 a 22 226; idiomas de películas pasaron de 10 a 32 códigos (`es-es`, `es-419`, `de`, `fr`, `en`, `el`, `fa`, `hi`, `sq`, `nl`, `sv`, `pl`, `ku`, `ro`, `he`, `da`, `ur`, `bg`, `tl`, `bn`, `ja`, `ko`, `zh`, etc.).
- [ ] 4.4 Suite Go completa (`TestVODGatewayTranscodesMatroska...` falla por entorno/transcode ajeno).
