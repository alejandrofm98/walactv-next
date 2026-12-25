/* WalacTV · ilustraciones SVG generadas para los mockups (sin imágenes externas). */
(function () {
  let uid = 0;
  const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;');
  const hash = (s) => { let h = 2166136261; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619); } return h >>> 0; };
  const rng = (seed) => { let s = seed || 1; return () => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return s / 4294967296; }; };
  const stars = (r, w, h, n, color = '#fff', maxY = 0.8) => {
    let out = '';
    for (let i = 0; i < n; i++) out += `<circle cx="${(r() * w).toFixed(1)}" cy="${(r() * h * maxY).toFixed(1)}" r="${(0.4 + r() * (w > 800 ? 1.6 : 1)).toFixed(2)}" fill="${color}" opacity="${(0.2 + r() * 0.6).toFixed(2)}"/>`;
    return out;
  };
  const lg = (id, x1, y1, x2, y2, stops) => `<linearGradient id="${id}" x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}">${stops.map(([o, c, a]) => `<stop offset="${o}" stop-color="${c}"${a !== undefined ? ` stop-opacity="${a}"` : ''}/>`).join('')}</linearGradient>`;
  const rg = (id, cx, cy, r, stops, fx, fy) => `<radialGradient id="${id}" cx="${cx}" cy="${cy}" r="${r}"${fx !== undefined ? ` fx="${fx}" fy="${fy}"` : ''}>${stops.map(([o, c, a]) => `<stop offset="${o}" stop-color="${c}"${a !== undefined ? ` stop-opacity="${a}"` : ''}/>`).join('')}</radialGradient>`;

  const SCENES = {
    space: {
      bg: ['#040913', '#0F2039'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.73 : w * 0.57, cy = wide ? h * 1.16 : h * 0.72, rad = wide ? h * 1.04 : w * 0.95;
        return `<defs>${rg(p + 'pl', '0.34', '0.22', '0.9', [[0, '#F6C58E'], [0.22, '#A26658'], [0.55, '#27415F'], [1, '#0A1424']])}${rg(p + 'neb', '0.5', '0.5', '0.5', [[0, '#D98B63', 0.5], [1, '#D98B63', 0]])}</defs>
          ${stars(r, w, h, wide ? 110 : 70)}
          <ellipse cx="${w * 0.82}" cy="${h * 0.28}" rx="${w * 0.24}" ry="${h * 0.3}" fill="url(#${p}neb)" opacity=".55"/>
          <circle cx="${cx}" cy="${cy}" r="${rad}" fill="url(#${p}pl)"/>
          <ellipse cx="${cx}" cy="${cy}" rx="${rad * 1.28}" ry="${rad * 0.3}" fill="none" stroke="#F2C694" stroke-opacity=".42" stroke-width="${wide ? 2.5 : 1.4}" transform="rotate(-16 ${cx} ${cy})"/>
          <path d="M ${wide ? w * 0.2 : w * 0.12} ${wide ? h * 0.42 : h * 0.19} q ${wide ? 90 : 34} -${wide ? 22 : 9} ${wide ? 140 : 52} ${wide ? 28 : 11}" fill="none" stroke="#F7E6D2" stroke-width="1.6" opacity=".85"/>
          <circle cx="${wide ? w * 0.2 + 140 : w * 0.12 + 52}" cy="${wide ? h * 0.42 + 28 : h * 0.19 + 11}" r="${wide ? 3 : 1.8}" fill="#FFF4E4"/>`;
      },
    },
    fog: {
      bg: ['#0B191D', '#21464B'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.69 : w * 0.54, cy = wide ? h * 0.44 : h * 0.38;
        const rx = wide ? h * 0.17 : w * 0.24, ry = wide ? h * 0.38 : w * 0.42;
        return `<defs>${rg(p + 'fog', '0.68', '0.42', '0.62', [[0, '#BFE0DA', 0.22], [1, '#BFE0DA', 0]])}${lg(p + 'ground', 0, 0, 0, 1, [[0, '#08161A', 0], [1, '#061114', 0.9]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}fog)"/>
          ${[0.3, 0.5, 0.63, 0.76, 0.9].map((y, i) => `<ellipse cx="${w * (0.38 + i * 0.1)}" cy="${h * y}" rx="${w * (0.5 - i * 0.04)}" ry="${h * 0.035}" fill="#D8EFEA" opacity="${0.05 + (i % 2) * 0.03}"/>`).join('')}
          <ellipse cx="${cx}" cy="${cy}" rx="${rx}" ry="${ry}" fill="#0A2024" stroke="#CFE7E2" stroke-opacity=".5" stroke-width="${wide ? 2.5 : 1.3}"/>
          <ellipse cx="${cx}" cy="${cy}" rx="${rx * 0.78}" ry="${ry * 0.82}" fill="none" stroke="#AFD6D1" stroke-opacity=".25" stroke-width="1"/>
          <ellipse cx="${cx}" cy="${cy + ry * 0.25}" rx="${rx * 0.5}" ry="${ry * 0.42}" fill="#132F34" opacity=".8"/>
          <path d="M0 ${h * 0.8} H${w} V${h} H0Z" fill="url(#${p}ground)"/>
          <circle cx="${wide ? w * 0.52 : w * 0.78}" cy="${h * 0.8}" r="${wide ? 7 : 4}" fill="#DCEFEC"/>
          <path d="M ${wide ? w * 0.52 - 8 : w * 0.78 - 5} ${h * 0.8} l ${wide ? 8 : 5} -${wide ? 28 : 16} l ${wide ? 10 : 6} ${wide ? 28 : 16}z" fill="#08161A"/>`;
      },
    },
    warm: {
      bg: ['#2A0D13', '#C25B46'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.68 : w * 0.56, cy = wide ? h * 0.46 : h * 0.36, rad = wide ? h * 0.44 : w * 0.49;
        return `<defs>${rg(p + 'sun', '0.4', '0.35', '0.75', [[0, '#FFD2AA'], [0.5, '#EE8E6E'], [1, '#B3473A', 0]])}</defs>
          ${stars(r, w, h, wide ? 36 : 22, '#FFE3C9', 0.45)}
          <circle cx="${cx}" cy="${cy}" r="${rad}" fill="url(#${p}sun)"/>
          <circle cx="${cx}" cy="${cy}" r="${rad * 0.72}" fill="none" stroke="#FFE0C4" stroke-opacity=".35" stroke-width="1.4"/>
          <path d="M0 ${h * 0.66} Q ${w * 0.35} ${h * 0.58} ${w} ${h * 0.72}" fill="none" stroke="#F8C4A5" stroke-opacity=".4" stroke-width="1.2"/>
          <path d="M0 ${h * 0.78} Q ${w * 0.5} ${h * 0.7} ${w} ${h * 0.82}" fill="none" stroke="#F8C4A5" stroke-opacity=".22" stroke-width="1.2"/>
          <path d="M0 ${h * 0.9} Q ${w * 0.4} ${h * 0.84} ${w} ${h * 0.92}" fill="none" stroke="#F8C4A5" stroke-opacity=".15" stroke-width="1.2"/>
          <g opacity=".55" fill="#2A0B10"><rect x="${w * 0.08}" y="${h * 0.62}" width="${w * 0.07}" height="${h * 0.3}"/><rect x="${w * 0.18}" y="${h * 0.68}" width="${w * 0.05}" height="${h * 0.24}"/></g>`;
      },
    },
    stairs: {
      bg: ['#0A1711', '#254834'],
      draw(w, h, wide, r, p) {
        const steps = wide ? 9 : 7;
        let stair = `M0 ${h}`;
        for (let i = 0; i < steps; i++) {
          const x1 = (i / steps) * w * 0.78, x2 = ((i + 1) / steps) * w * 0.78, y1 = h * (0.9 - i * 0.085), y2 = h * (0.9 - (i + 1) * 0.085);
          if (i === 0) stair += ` L${x1} ${y1}`;
          stair += ` L${x2} ${y1} L${x2} ${y2}`;
        }
        stair += ` L${w} ${h * 0.9 - steps * 0.085 * h} L${w} ${h} Z`;
        let windows = '';
        for (let i = 0; i < steps; i++) {
          const y = h * (0.82 - i * 0.085);
          windows += `<rect x="${(i / steps) * w * 0.78 + w * 0.035}" y="${y}" width="${w * 0.035}" height="${h * 0.035}" fill="#D8D2B2" opacity="${i < 4 ? 0.55 : 0.15}"/>`;
        }
        return `<defs>${rg(p + 'glow', '0.75', '0.2', '0.55', [[0, '#E3DDBA', 0.35], [1, '#E3DDBA', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}glow)"/>
          <circle cx="${wide ? w * 0.8 : w * 0.74}" cy="${h * 0.2}" r="${wide ? h * 0.14 : w * 0.2}" fill="#E2DDBF" opacity=".82"/>
          <path d="${stair}" fill="#0B1A13" opacity=".94"/>
          ${windows}
          <path d="M0 ${h * 0.62} H${w * 0.46}" stroke="#D8D2B2" stroke-opacity=".2"/>
          <g fill="#0D1E16"><rect x="${w * 0.06}" y="${h * 0.56}" width="${w * 0.03}" height="${h * 0.1}"/><circle cx="${w * 0.075}" cy="${h * 0.56}" r="${w * 0.018}"/></g>`;
      },
    },
    moon: {
      bg: ['#070B24', '#283879'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.72 : w * 0.63, cy = wide ? h * 0.36 : h * 0.29, rad = wide ? h * 0.27 : w * 0.29;
        let waves = '';
        for (let i = 0; i < 5; i++) {
          const y = h * (0.7 + i * 0.055);
          waves += `<path d="M0 ${y} Q ${w * 0.25} ${y - h * 0.03} ${w * 0.5} ${y} T ${w} ${y}" fill="none" stroke="#A9BFEF" stroke-opacity="${0.32 - i * 0.045}" stroke-width="1.3"/>`;
        }
        return `<defs>${rg(p + 'moon', '0.4', '0.35', '0.7', [[0, '#F7EFE2'], [0.7, '#D7D9E6'], [1, '#93A7D9']])}</defs>
          ${stars(r, w, h, wide ? 60 : 40, '#DDE5FF', 0.6)}
          <circle cx="${cx}" cy="${cy}" r="${rad}" fill="url(#${p}moon)" opacity=".95"/>
          <circle cx="${cx - rad * 0.25}" cy="${cy - rad * 0.15}" r="${rad * 0.11}" fill="#BFC6D8" opacity=".35"/>
          <circle cx="${cx + rad * 0.22}" cy="${cy + rad * 0.2}" r="${rad * 0.08}" fill="#BFC6D8" opacity=".3"/>
          ${waves}
          <g fill="#050917"><rect x="${wide ? w * 0.44 : w * 0.34}" y="${h * 0.82}" width="${wide ? 26 : 16}" height="${h * 0.12}" rx="${wide ? 12 : 8}"/><circle cx="${wide ? w * 0.44 + 13 : w * 0.34 + 8}" cy="${h * 0.8}" r="${wide ? 10 : 6}"/></g>`;
      },
    },
    dunes: {
      bg: ['#2A1306', '#C9783A'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.7 : w * 0.6, cy = wide ? h * 0.4 : h * 0.33, rad = wide ? h * 0.3 : w * 0.34;
        return `<defs>${rg(p + 'sun', '0.5', '0.45', '0.55', [[0, '#FBE0AE'], [0.7, '#F0B169'], [1, '#D98B4B', 0]])}</defs>
          <circle cx="${cx}" cy="${cy}" r="${rad * 1.8}" fill="url(#${p}sun)" opacity=".55"/>
          <circle cx="${cx}" cy="${cy}" r="${rad}" fill="#F6D6A2" opacity=".92"/>
          <path d="M0 ${h * 0.66} Q ${w * 0.3} ${h * 0.56} ${w * 0.62} ${h * 0.68} T ${w} ${h * 0.64} V${h} H0Z" fill="#6B3418"/>
          <path d="M0 ${h * 0.78} Q ${w * 0.35} ${h * 0.67} ${w * 0.7} ${h * 0.8} T ${w} ${h * 0.76} V${h} H0Z" fill="#3D1D0C"/>
          <path d="M0 ${h * 0.9} Q ${w * 0.4} ${h * 0.82} ${w} ${h * 0.92} V${h} H0Z" fill="#1F0E06"/>
          <g fill="#160A04"><circle cx="${wide ? w * 0.5 : w * 0.24}" cy="${h * 0.84}" r="${wide ? 9 : 6}"/><path d="M ${wide ? w * 0.5 - 10 : w * 0.24 - 6} ${h * 0.846} h ${wide ? 20 : 12} l ${wide ? 6 : 4} ${h * 0.09} h -${wide ? 32 : 20}z"/></g>`;
      },
    },
    neon: {
      bg: ['#061316', '#B96B3B'],
      draw(w, h, wide, r, p) {
        const blocks = [[0.04, 0.58, 0.09, 0.42], [0.14, 0.48, 0.07, 0.52], [0.22, 0.64, 0.1, 0.36], [0.33, 0.52, 0.06, 0.48], [0.4, 0.66, 0.11, 0.34], [0.52, 0.46, 0.08, 0.54], [0.61, 0.6, 0.12, 0.4], [0.74, 0.5, 0.07, 0.5], [0.82, 0.64, 0.1, 0.36], [0.92, 0.54, 0.06, 0.46]];
        let city = '';
        for (const [x, y, bw, bh] of blocks) city += `<rect x="${x * w}" y="${y * h}" width="${bw * w}" height="${bh * h}" fill="#08181B"/>`;
        let lights = '';
        for (let i = 0; i < (wide ? 46 : 24); i++) lights += `<rect x="${(0.06 + r() * 0.86) * w}" y="${(0.55 + r() * 0.38) * h}" width="${wide ? 5 : 3}" height="${wide ? 3 : 2}" fill="#F2B27B" opacity="${0.3 + r() * 0.55}"/>`;
        return `<defs>${rg(p + 'sky', '0.7', '0.35', '0.6', [[0, '#F6C495', 0.85], [0.45, '#D9895C', 0.45], [1, '#8B4B2F', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}sky)"/>
          <circle cx="${w * 0.72}" cy="${h * 0.34}" r="${wide ? h * 0.2 : w * 0.26}" fill="#F4C99B" opacity=".55"/>
          <circle cx="${w * 0.72}" cy="${h * 0.34}" r="${wide ? h * 0.14 : w * 0.18}" fill="#FAD7B0" opacity=".7"/>
          ${city}${lights}
          <path d="M0 ${h * 0.6} Q ${w * 0.5} ${h * 0.55} ${w} ${h * 0.6}" fill="none" stroke="#F2C195" stroke-opacity=".35" stroke-width="12" stroke-linecap="round" opacity=".4"/>
          <g transform="translate(${w * 0.17} ${h * 0.34}) rotate(-28)"><path d="M0 0 L${wide ? 84 : 44} 0 L${wide ? 74 : 38} ${wide ? 16 : 9} L${wide ? 80 : 40} ${wide ? 30 : 16} L0 ${wide ? 10 : 6}Z" fill="#0D2528" opacity=".85"/></g>`;
      },
    },
    cinema: {
      bg: ['#141024', '#392C54'],
      draw(w, h, wide, r, p) {
        const sx = wide ? w * 0.33 : w * 0.16, sy = h * 0.1, sw = wide ? w * 0.34 : w * 0.68, sh = wide ? h * 0.34 : h * 0.26;
        let seats = '';
        for (let row = 0; row < 3; row++) {
          const y = h * (0.66 + row * 0.1);
          for (let i = 0; i < (wide ? 14 : 8); i++) {
            const x = (i + 0.5) * (w / (wide ? 14 : 8));
            seats += `<path d="M ${x - w * 0.028} ${y + h * 0.08} v -${h * 0.055} a ${w * 0.028} ${h * 0.035} 0 0 1 ${w * 0.056} 0 v ${h * 0.055}z" fill="#0D0A18" opacity="${0.82 + row * 0.05}"/>`;
          }
        }
        return `<defs>${rg(p + 'scr', '0.5', '0.5', '0.6', [[0, '#F7F1E2'], [0.6, '#B9C4E8'], [1, '#7E8DC4']])}${lg(p + 'glow', 0, 0, 0, 1, [[0, '#FFF4DA', 0.32], [1, '#FFF4DA', 0]])}</defs>
          <rect x="${sx}" y="${sy}" width="${sw}" height="${sh}" rx="${wide ? 10 : 6}" fill="url(#${p}scr)"/>
          <rect x="${sx}" y="${sy}" width="${sw}" height="${sh}" rx="${wide ? 10 : 6}" fill="none" stroke="#F8EDD8" stroke-opacity=".4" stroke-width="1.4"/>
          <path d="M ${sx + sw * 0.5} ${sy + sh} L ${sy + h * 0.9} ${sy + sh} L ${w * 0.92} ${h * 0.78} L ${w * 0.08} ${h * 0.78} L ${w * 0.98} ${sy + sh}Z" fill="url(#${p}glow)" opacity=".6"/>
          <path d="M ${sx + sw * 0.5} ${sy + sh} L ${sx + sw * 0.5 - w * 0.25} ${h} H ${sx + sw * 0.5 + w * 0.25}Z" fill="url(#${p}glow)" opacity=".45"/>
          ${seats}`;
      },
    },
    drums: {
      bg: ['#150C0B', '#5C1815'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.68 : w * 0.5, cy = wide ? h * 0.48 : h * 0.42;
        return `<defs>${rg(p + 'spot', '0.5', '0.4', '0.65', [[0, '#F6C170', 0.45], [0.5, '#C65E32', 0.16], [1, '#000', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}spot)"/>
          <g transform="translate(${cx} ${cy})">
            <ellipse rx="${wide ? h * 0.32 : w * 0.36}" ry="${wide ? h * 0.16 : w * 0.22}" fill="#E7B25F" opacity=".85"/>
            <ellipse rx="${wide ? h * 0.28 : w * 0.31}" ry="${wide ? h * 0.13 : w * 0.18}" fill="none" stroke="#3B140E" stroke-width="2" opacity=".6"/>
            <ellipse cy="${h * 0.015}" rx="${wide ? h * 0.12 : w * 0.13}" ry="${wide ? h * 0.05 : w * 0.07}" fill="#F4D08E"/>
            <line x1="${-wide ? 0 : 0}" y1="0" x2="${wide ? -w * 0.16 : -w * 0.26}" y2="${-h * 0.26}" stroke="#F7E3BC" stroke-width="${wide ? 6 : 3}" stroke-linecap="round"/>
            <line x1="0" y1="0" x2="${wide ? w * 0.15 : w * 0.25}" y2="${-h * 0.25}" stroke="#F7E3BC" stroke-width="${wide ? 6 : 3}" stroke-linecap="round"/>
          </g>
          <path d="M0 ${h * 0.84} H${w}" stroke="#F6C170" stroke-opacity=".3" stroke-width="1.4"/>
          <g fill="#0A0605"><rect x="${w * 0.12}" y="${h * 0.72}" width="${w * 0.1}" height="${h * 0.2}" rx="3"/><rect x="${w * 0.25}" y="${h * 0.79}" width="${w * 0.07}" height="${h * 0.13}" rx="3"/></g>`;
      },
    },
    window: {
      bg: ['#172922', '#7DA893'],
      draw(w, h, wide, r, p) {
        const wx = wide ? w * 0.58 : w * 0.16, wy = h * 0.12, ww = wide ? w * 0.26 : w * 0.68, wh = wide ? h * 0.52 : h * 0.38;
        const cw = ww / 3, ch = wh / 2;
        return `<defs>${rg(p + 'sky', '0.55', '0.35', '0.5', [[0, '#F5F0D8'], [0.6, '#BED5C2'], [1, '#6E9A85']])}</defs>
          <rect x="${wx}" y="${wy}" width="${ww}" height="${wh}" fill="url(#${p}sky)" stroke="#1A2D26" stroke-width="${wide ? 10 : 7}"/>
          ${[1, 2].map(i => `<line x1="${wx + cw * i}" y1="${wy}" x2="${wx + cw * i}" y2="${wy + wh}" stroke="#1A2D26" stroke-width="${wide ? 7 : 5}"/>`).join('')}
          <line x1="${wx}" y1="${wy + ch}" x2="${wx + ww}" y2="${wy + ch}" stroke="#1A2D26" stroke-width="${wide ? 7 : 5}"/>
          <circle cx="${wx + cw * 2.2}" cy="${wy + ch * 0.55}" r="${wide ? h * 0.07 : w * 0.08}" fill="#F6E8B0" opacity=".8"/>
          <path d="M ${w * 0.2} ${h * 0.88} q ${w * 0.02} -${h * 0.22} ${w * 0.12} -${h * 0.26}" fill="none" stroke="#10231C" stroke-width="${wide ? 6 : 3}"/>
          <path d="M ${w * 0.32} ${h * 0.62} q ${w * 0.08} -${h * 0.1} ${w * 0.16} 0" fill="none" stroke="#10231C" stroke-width="${wide ? 5 : 3}"/>
          <g fill="#10231C" opacity=".85"><path d="M ${w * 0.1} ${h * 0.87} q ${w * 0.05} -${h * 0.14} ${w * 0.16} -${h * 0.16} q -${w * 0.02} ${h * 0.1} -${w * 0.06} ${h * 0.16}z"/></g>
          <path d="M0 ${h * 0.88} H${w}" stroke="#0E1F19" stroke-width="${wide ? 4 : 2}"/>`;
      },
    },
    twilight: {
      bg: ['#171437', '#765594'],
      draw(w, h, wide, r, p) {
        const cy = h * 0.44, cx = wide ? w * 0.68 : w * 0.5;
        return `<defs>${lg(p + 'haze', 0, 0, 0, 1, [[0, '#F0A27B', 0], [0.62, '#F0A27B', 0.6], [1, '#F0A27B', 0.1]])}</defs>
          ${stars(r, w, h, wide ? 40 : 24, '#F4E6FF', 0.4)}
          <rect y="${h * 0.42}" width="${w}" height="${h * 0.3}" fill="url(#${p}haze)"/>
          <circle cx="${cx}" cy="${cy}" r="${wide ? h * 0.17 : w * 0.24}" fill="#F7DFAA" opacity=".92"/>
          <path d="M0 ${h * 0.7} Q ${w * 0.5} ${h * 0.62} ${w} ${h * 0.72} V${h} H0Z" fill="#1B1436"/>
          <path d="M ${w * 0.42} ${h * 0.92} Q ${w * 0.46} ${h * 0.7} ${w * 0.2} ${h * 0.68}" fill="none" stroke="#F2C9A2" stroke-opacity=".35" stroke-width="${wide ? 5 : 2}"/>
          <g fill="#0E0A22"><circle cx="${w * 0.54}" cy="${h * 0.63}" r="${wide ? 9 : 5}"/><path d="M ${w * 0.54 - 8} ${h * 0.64} q -${w * 0.02} ${h * 0.15} ${w * 0.03} ${h * 0.17} q ${w * 0.04} 0 ${w * 0.02} -${h * 0.11} l ${w * 0.03} ${h * 0.12} h ${w * 0.015} l -${w * 0.02} -${h * 0.18} q ${w * 0.02} -${h * 0.08} -${w * 0.035} -${h * 0.09}z"/></g>
          <g stroke="#0E0A22" stroke-width="${wide ? 7 : 4}" stroke-linecap="round"><line x1="${w * 0.72}" y1="${h * 0.84}" x2="${w * 0.7}" y2="${h * 0.68}"/><line x1="${w * 0.7}" y1="${h * 0.68}" x2="${w * 0.65}" y2="${h * 0.62}"/><line x1="${w * 0.7}" y1="${h * 0.68}" x2="${w * 0.74}" y2="${h * 0.6}"/></g>`;
      },
    },
    shadow: {
      bg: ['#0C0807', '#4A2E1B'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.68 : w * 0.5, cy = h * 0.4;
        return `<defs>${rg(p + 'back', '0.5', '0.45', '0.55', [[0, '#E8B06A', 0.55], [0.55, '#8F5027', 0.25], [1, '#000', 0]])}</defs>
          <ellipse cx="${cx}" cy="${cy}" rx="${wide ? h * 0.55 : w * 0.62}" ry="${wide ? h * 0.55 : w * 0.7}" fill="url(#${p}back)"/>
          <g transform="translate(${cx} ${h * 0.92}) scale(${wide ? 1.5 : 1})">
            <path d="M -110 0 Q -108 -110 -58 -150 Q -40 -165 -34 -190 L 34 -190 Q 40 -165 58 -150 Q 108 -110 110 0Z" fill="#080605"/>
            <ellipse cx="0" cy="-228" rx="34" ry="42" fill="#080605"/>
            <path d="M -58 -266 Q 0 -288 58 -266 Q 42 -252 0 -252 Q -42 -252 -58 -266Z" fill="#080605"/>
            <rect x="-34" y="-292" width="68" height="34" rx="6" fill="#080605"/>
            <path d="M -54 -258 Q 0 -270 54 -258" fill="none" stroke="#F0BC7C" stroke-opacity=".35" stroke-width="2"/>
          </g>
          <path d="M0 ${h * 0.56} H${w * (wide ? 0.4 : 0.8)}" stroke="#F0BC7C" stroke-opacity=".2"/>`;
      },
    },
    office: {
      darkText: true,
      bg: ['#E6EEE7', '#93AAA0'],
      draw(w, h, wide, r, p) {
        const vx = w * 0.5, vy = h * 0.42;
        let lines = '';
        for (const [x, y] of [[0, 0], [w, 0], [0, h], [w, h]]) lines += `<line x1="${x}" y1="${y}" x2="${vx}" y2="${vy}" stroke="#69857C" stroke-opacity=".45" stroke-width="1.2"/>`;
        let lights = '';
        for (let i = 0; i < 4; i++) {
          const t = (i + 1) / 5, x = vx + (0 - vx) * t * 1.1, y = h * 0.1 + (vy - h * 0.1) * t;
          lights += `<rect x="${x + w * 0.02}" y="${y + h * 0.03}" width="${w * 0.05}" height="${h * 0.012}" rx="2" fill="#FFFDF3" opacity="${0.9 - i * 0.15}"/>`;
        }
        return `<defs>${rg(p + 'v', '0.5', '0.5', '0.5', [[0, '#F4FAF3', 0.7], [1, '#F4FAF3', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}v)"/>
          <path d="M ${vx - w * 0.16} ${vy - h * 0.1} H ${vx + w * 0.16} V ${vy + h * 0.12} H ${vx - w * 0.16}Z" fill="#D5E1D9" stroke="#8FA79D"/>
          <rect x="${vx - w * 0.02}" y="${vy - h * 0.03}" width="${w * 0.04}" height="${w * 0.04}" fill="#C94A45"/>
          ${lines}${lights}
          <path d="M ${vx - w * 0.2} ${vy + h * 0.12} H ${vx + w * 0.2} L ${vx + w * 0.4} ${h} H ${vx - w * 0.4}Z" fill="#B9CBC1" opacity=".65"/>
          <circle cx="${vx}" cy="${vy + h * 0.02}" r="${wide ? 5 : 3}" fill="#D34F48"/>`;
      },
    },
    kitchen: {
      bg: ['#0B141A', '#2B404C'],
      draw(w, h, wide, r, p) {
        let tiles = '';
        for (let i = 1; i < 8; i++) tiles += `<line x1="${w * i / 8}" y1="0" x2="${w * i / 8}" y2="${h * 0.68}" stroke="#8CA6B4" stroke-opacity=".12"/>`;
        for (let i = 1; i < 5; i++) tiles += `<line x1="0" y1="${h * 0.68 * i / 5}" x2="${w}" y2="${h * 0.68 * i / 5}" stroke="#8CA6B4" stroke-opacity=".12"/>`;
        return `<defs>${rg(p + 'fire', '0.5', '0.78', '0.42', [[0, '#FF9B4A', 0.85], [0.45, '#D85B22', 0.35], [1, '#D85B22', 0]])}${lg(p + 'steel', 0, 0, 1, 1, [[0, '#39525F', 0.8], [1, '#16262F', 0.8]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}steel)" opacity=".35"/>
          ${tiles}
          <rect x="${w * 0.08}" y="${h * 0.1}" width="${w * 0.84}" height="${h * 0.1}" rx="4" fill="#15242D" stroke="#7E9AA8" stroke-opacity=".3"/>
          <rect x="${wide ? w * 0.36 : w * 0.18}" y="${h * 0.72}" width="${wide ? w * 0.28 : w * 0.64}" height="${h * 0.04}" rx="3" fill="#0A1014"/>
          <ellipse cx="${w * 0.5}" cy="${h * 0.78}" rx="${wide ? w * 0.2 : w * 0.36}" ry="${h * 0.22}" fill="url(#${p}fire)"/>
          <path d="M ${w * 0.44} ${h * 0.78} q ${w * 0.02} -${h * 0.2} ${w * 0.06} -${h * 0.24} q ${w * 0.02} ${h * 0.12} ${w * 0.05} ${h * 0.24} q ${w * 0.02} ${h * 0.06} -${w * 0.05} ${h * 0.06} q -${w * 0.06} 0 -${w * 0.06} -${h * 0.06}z" fill="#F7B061" opacity=".75"/>
          <circle cx="${wide ? w * 0.68 : w * 0.76}" cy="${h * 0.58}" r="${wide ? 46 : 28}" fill="none" stroke="#A9C1CD" stroke-opacity=".35" stroke-width="5"/>
          <circle cx="${wide ? w * 0.68 : w * 0.76}" cy="${h * 0.58}" r="${wide ? 24 : 15}" fill="none" stroke="#A9C1CD" stroke-opacity=".35" stroke-width="4"/>`;
      },
    },
    forest: {
      bg: ['#081310', '#22382B'],
      draw(w, h, wide, r, p) {
        let trunks = '';
        const n = wide ? 16 : 9;
        for (let i = 0; i < n; i++) {
          const x = (i + 0.4 + r() * 0.3) * (w / n), tw = (wide ? 10 : 5) + r() * (wide ? 16 : 8);
          trunks += `<rect x="${x}" y="0" width="${tw}" height="${h}" fill="#0A1612" opacity="${0.55 + r() * 0.35}"/>`;
          trunks += `<path d="M ${x + tw / 2} ${h * 0.2} q -${tw * 2.4} -${h * 0.06} -${tw * 3.6} ${h * 0.03} M ${x + tw / 2} ${h * 0.3} q ${tw * 2.2} -${h * 0.08} ${tw * 3.4} -${h * 0.01}" fill="none" stroke="#0A1612" stroke-width="${wide ? 5 : 2.5}" opacity=".7"/>`;
        }
        return `<defs>${rg(p + 'mist', '0.5', '0.5', '0.6', [[0, '#B8D3C3', 0.2], [1, '#B8D3C3', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}mist)"/>
          <ellipse cx="${w * 0.5}" cy="${h * 0.55}" rx="${w * 0.6}" ry="${h * 0.14}" fill="#C8DDD0" opacity=".08"/>
          ${trunks}
          <g fill="#E6C565"><circle cx="${w * 0.5}" cy="${h * 0.72}" r="${wide ? 11 : 7}"/><path d="M ${w * 0.5 - (wide ? 11 : 7)} ${h * 0.73} h ${wide ? 22 : 14} l ${wide ? 5 : 3} ${h * 0.13} h -${wide ? 32 : 20}z"/></g>
          <ellipse cx="${w * 0.5}" cy="${h * 0.89}" rx="${w * 0.2}" ry="${h * 0.04}" fill="#091410" opacity=".8"/>`;
      },
    },
    arch: {
      bg: ['#26090E', '#7C1D2A'],
      draw(w, h, wide, r, p) {
        const ax = wide ? w * 0.62 : w * 0.5, aw = wide ? w * 0.17 : w * 0.44, top = h * 0.14, bottom = h * 0.84;
        return `<defs>${lg(p + 'cream', 0, 0, 0, 1, [[0, '#F3E6D2'], [1, '#D9BFA5']])}</defs>
          <path d="M ${ax - aw / 2} ${bottom} V ${h * 0.42} A ${aw / 2} ${h * 0.28} 0 0 1 ${ax + aw / 2} ${h * 0.42} V ${bottom}Z" fill="none" stroke="url(#${p}cream)" stroke-width="${wide ? 16 : 9}"/>
          <circle cx="${ax}" cy="${h * 0.56}" r="${wide ? h * 0.06 : w * 0.1}" fill="#B32A2F"/>
          <circle cx="${ax}" cy="${h * 0.56}" r="${wide ? h * 0.06 + 8 : w * 0.1 + 6}" fill="none" stroke="#F4DAC3" stroke-opacity=".3" stroke-width="2"/>
          <path d="M0 ${bottom} H${w}" stroke="#F1D9C3" stroke-opacity=".35" stroke-width="1.4"/>
          <path d="M ${w * 0.12} ${h * 0.88} q ${w * 0.08} -${h * 0.12} ${w * 0.22} -${h * 0.08}" fill="none" stroke="#F1D9C3" stroke-opacity=".18" stroke-width="1.4"/>`;
      },
    },
    sunset: {
      bg: ['#2A1424', '#E3956F'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.7 : w * 0.5, cy = h * 0.56, rad = wide ? h * 0.34 : w * 0.4;
        return `<defs>${rg(p + 'glow', '0.5', '0.5', '0.55', [[0, '#FFE5C1'], [0.55, '#F2A173', 0.65], [1, '#B85F58', 0]])}</defs>
          <circle cx="${cx}" cy="${cy}" r="${rad * 1.5}" fill="url(#${p}glow)" opacity=".8"/>
          <circle cx="${cx}" cy="${cy}" r="${rad}" fill="#FBDDB5" opacity=".95"/>
          <rect y="${h * 0.64}" width="${w}" height="${h * 0.36}" fill="#1D0F1A" opacity=".82"/>
          <path d="M0 ${h * 0.64} H${w}" stroke="#FBDDB5" stroke-opacity=".35"/>
          <g stroke="#150B13" stroke-linecap="round" fill="none">
            <path d="M ${wide ? w * 0.82 : w * 0.78} ${h} q ${wide ? 10 : 5} -${h * 0.28} ${wide ? -6 : 4} -${h * 0.44}" stroke-width="${wide ? 10 : 6}"/>
            ${[0, 1, 2, 3, 4].map(i => `<path d="M ${wide ? w * 0.82 - 6 : w * 0.78 + 4} ${h * 0.56} q ${(i - 2) * w * 0.05} -${h * 0.08} ${(i - 2) * w * 0.11} -${h * 0.02}" stroke-width="${wide ? 5 : 3}"/>`).join('')}
          </g>
          <path d="M0 ${h * 0.83} Q ${w * 0.4} ${h * 0.8} ${w} ${h * 0.86}" fill="none" stroke="#F2A77C" stroke-opacity=".22"/>`;
      },
    },
    reactor: {
      bg: ['#13110F', '#4B4136'],
      draw(w, h, wide, r, p) {
        const glow = `<defs>${rg(p + 'dust', '0.7', '0.32', '0.55', [[0, '#F2B069', 0.42], [1, '#F2B069', 0]])}</defs><rect width="${w}" height="${h}" fill="url(#${p}dust)"/>`;
        return `${glow}
          <circle cx="${w * 0.72}" cy="${h * 0.3}" r="${wide ? h * 0.13 : w * 0.17}" fill="#C99A63" opacity=".35"/>
          <path d="M0 ${h * 0.68} H${w} V${h} H0Z" fill="#161310"/>
          <path d="M ${w * 0.12} ${h * 0.68} L ${w * 0.16} ${h * 0.38} Q ${w * 0.2} ${h * 0.32} ${w * 0.25} ${h * 0.38} L ${w * 0.29} ${h * 0.68}Z" fill="#1F1B17"/>
          <path d="M ${w * 0.28} ${h * 0.68} L ${w * 0.31} ${h * 0.46} Q ${w * 0.34} ${h * 0.41} ${w * 0.37} ${h * 0.46} L ${w * 0.4} ${h * 0.68}Z" fill="#25201B"/>
          <rect x="${w * 0.55}" y="${h * 0.46}" width="${wide ? w * 0.2 : w * 0.34}" height="${h * 0.22}" fill="#211C17"/>
          <rect x="${w * 0.58}" y="${h * 0.42}" width="${wide ? w * 0.08 : w * 0.12}" height="${h * 0.05}" fill="#2A241E"/>
          <path d="M ${w * 0.58} ${h * 0.34} q ${w * 0.06} -${h * 0.12} ${w * 0.18} -${h * 0.1}" fill="none" stroke="#D9B58A" stroke-opacity=".3" stroke-width="${wide ? 16 : 8}" stroke-linecap="round"/>
          <circle cx="${w * 0.65}" cy="${h * 0.4}" r="${wide ? 4 : 2.5}" fill="#F2B069"/>`;
      },
    },
    terminal: {
      bg: ['#030B08', '#0D281B'],
      draw(w, h, wide, r, p) {
        let scan = '';
        for (let y = 0; y < h; y += wide ? 18 : 10) scan += `<line x1="0" y1="${y}" x2="${w}" y2="${y}" stroke="#5FB58A" stroke-opacity=".07"/>`;
        const cx = wide ? w * 0.68 : w * 0.5;
        let code = '';
        for (let i = 0; i < (wide ? 10 : 6); i++) code += `<rect x="${w * 0.08}" y="${h * (0.16 + i * 0.045)}" width="${w * (0.08 + r() * 0.16)}" height="${wide ? 5 : 3}" fill="#63D69C" opacity="${0.14 + r() * 0.25}"/>`;
        return `<defs>${rg(p + 'g', '0.5', '0.5', '0.5', [[0, '#4FE0A0', 0.28], [1, '#4FE0A0', 0]])}</defs>
          ${scan}${code}
          <ellipse cx="${cx}" cy="${h * 0.48}" rx="${wide ? h * 0.4 : w * 0.55}" ry="${wide ? h * 0.45 : w * 0.6}" fill="url(#${p}g)"/>
          <g transform="translate(${cx} ${h * 0.86}) scale(${wide ? 1.4 : 1})">
            <path d="M -92 0 Q -80 -145 -34 -175 Q 0 -192 34 -175 Q 80 -145 92 0Z" fill="#030806"/>
            <ellipse cx="0" cy="-198" rx="30" ry="37" fill="#030806"/>
            <path d="M -28 -214 Q 0 -224 28 -214" stroke="#7BE0B0" stroke-opacity=".4" fill="none" stroke-width="2"/>
          </g>
          <circle cx="${cx}" cy="${h * 0.48}" r="${wide ? 3 : 2}" fill="#FF5A63" opacity=".8"/>`;
      },
    },
    tower: {
      bg: ['#081120', '#254468'],
      draw(w, h, wide, r, p) {
        let wins = '';
        for (let row = 0; row < 22; row++) for (let col = 0; col < 5; col++) if (r() > 0.58) wins += `<rect x="${w * (0.46 + col * 0.017)}" y="${h * (0.2 + row * 0.026)}" width="${wide ? 5 : 3}" height="${wide ? 3 : 2}" fill="#F3D7A1" opacity="${0.3 + r() * 0.5}"/>`;
        return `<defs>${lg(p + 'sky', 0, 0, 0, 1, [[0, '#0B1930'], [0.55, '#315F8C'], [1, '#D49A6B', 0.7]] )}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}sky)" opacity=".6"/>
          <rect x="${w * 0.45}" y="${h * 0.16}" width="${w * 0.1}" height="${h * 0.84}" fill="#0B192B"/>
          <rect x="${w * 0.456}" y="${h * 0.13}" width="${w * 0.088}" height="${h * 0.04}" fill="#132A45"/>
          <rect x="${w * 0.27}" y="${h * 0.48}" width="${w * 0.14}" height="${h * 0.52}" fill="#0A1627"/>
          <rect x="${w * 0.62}" y="${h * 0.56}" width="${w * 0.15}" height="${h * 0.44}" fill="#0A1627"/>
          ${wins}
          <path d="M ${w * 0.5} ${h * 0.13} L ${w * 0.5} 0" stroke="#F3D7A1" stroke-opacity=".35" stroke-width="2"/>
          <circle cx="${w * 0.5}" cy="${h * 0.13}" r="${wide ? 5 : 3}" fill="#FFD89A"/>`;
      },
    },
    suburb: {
      darkText: true,
      bg: ['#B7C1C4', '#4E5C65'],
      draw(w, h, wide, r, p) {
        let houses = '';
        const n = wide ? 9 : 5;
        for (let i = 0; i < n; i++) {
          const bw = w / n * 0.7, x = (i + 0.15) * (w / n), bh = h * (0.16 + r() * 0.07), y = h * 0.86 - bh;
          houses += `<rect x="${x}" y="${y}" width="${bw}" height="${bh + 4}" fill="#35434B"/><path d="M ${x - w * 0.02} ${y} L ${x + bw / 2} ${y - h * 0.06} L ${x + bw + w * 0.02} ${y}Z" fill="#2A363D"/>`;
          if (r() > 0.4) houses += `<rect x="${x + bw * 0.2}" y="${y + bh * 0.3}" width="${bw * 0.18}" height="${bh * 0.25}" fill="#E8CA97" opacity=".55"/>`;
        }
        return `<defs>${rg(p + 'sun', '0.35', '0.35', '0.6', [[0, '#F6EAD0', 0.55], [1, '#F6EAD0', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}sun)"/>
          <path d="M ${w * 0.58} ${h * 0.56} q -${w * 0.05} -${h * 0.18} ${w * 0.04} -${h * 0.34} q ${w * 0.03} ${h * 0.1} ${w * 0.07} ${h * 0.2} q ${w * 0.04} ${h * 0.08} ${w * 0.02} ${h * 0.14}" fill="none" stroke="#D9DEDE" stroke-opacity=".65" stroke-width="${wide ? 34 : 18}" stroke-linecap="round"/>
          <rect y="${h * 0.86}" width="${w}" height="${h * 0.14}" fill="#2B373E"/>
          ${houses}`;
      },
    },
    snow: {
      darkText: true,
      bg: ['#E3EAEC', '#8798A0'],
      draw(w, h, wide, r, p) {
        let trees = '';
        for (let i = 0; i < (wide ? 20 : 10); i++) {
          const x = r() * w, tw = (wide ? 16 : 8) + r() * (wide ? 24 : 12), th = h * (0.12 + r() * 0.12), y = h * 0.56 + r() * h * 0.12;
          trees += `<path d="M ${x} ${y} L ${x - tw / 2} ${y + th} H ${x + tw / 2}Z" fill="#314148" opacity="${0.3 + r() * 0.4}"/>`;
        }
        let flakes = '';
        for (let i = 0; i < (wide ? 70 : 36); i++) flakes += `<circle cx="${(r() * w).toFixed(1)}" cy="${(r() * h * 0.8).toFixed(1)}" r="${(0.6 + r() * 1.8).toFixed(2)}" fill="#fff" opacity="${(0.4 + r() * 0.5).toFixed(2)}"/>`;
        return `<rect y="${h * 0.68}" width="${w}" height="${h * 0.32}" fill="#EDF2F2"/>
          ${trees}
          <path d="M0 ${h * 0.68} Q ${w * 0.3} ${h * 0.62} ${w * 0.6} ${h * 0.7} T ${w} ${h * 0.66} V${h} H0Z" fill="#F4F7F6"/>
          <g transform="translate(${w * 0.36} ${h * 0.73})"><rect width="${wide ? 64 : 34}" height="${wide ? 20 : 11}" rx="4" fill="#B53636"/><circle cx="${wide ? 18 : 9}" cy="${wide ? 21 : 11}" r="${wide ? 9 : 5}" fill="#1A2226"/><circle cx="${wide ? 46 : 24}" cy="${wide ? 21 : 11}" r="${wide ? 9 : 5}" fill="#1A2226"/></g>
          ${flakes}
          <rect y="${h * 0.86}" width="${w}" height="${h * 0.14}" fill="#D6E1E3"/>`;
      },
    },
    strip: {
      bg: ['#1A0F08', '#BD7428'],
      draw(w, h, wide, r, p) {
        const cx = wide ? w * 0.72 : w * 0.56;
        return `<defs>${rg(p + 'lamp', '0.5', '0.5', '0.5', [[0, '#FFD27A', 0.75], [0.5, '#E88B2E', 0.35], [1, '#E88B2E', 0]])}</defs>
          <rect x="0" y="${h * 0.28}" width="${w}" height="${h * 0.1}" fill="#F2C066" opacity=".8"/>
          <rect x="0" y="${h * 0.3}" width="${w}" height="${h * 0.03}" fill="#FFF1C9" opacity=".8"/>
          <path d="M0 ${h * 0.5} Q ${w * 0.5} ${h * 0.42} ${w} ${h * 0.52} V${h} H0Z" fill="#160E08"/>
          <g transform="translate(${cx} ${h * 0.9}) scale(${wide ? 1.4 : 1})">
            <path d="M -70 0 Q -62 -120 -30 -150 L 30 -150 Q 62 -120 70 0Z" fill="#0A0705"/>
            <ellipse cx="0" cy="-180" rx="28" ry="34" fill="#0A0705"/>
            <path d="M -28 -190 Q 0 -206 28 -190" stroke="#FFD27A" stroke-opacity=".45" fill="none" stroke-width="2"/>
            <path d="M 30 -148 L 78 -84" stroke="#0A0705" stroke-width="26" stroke-linecap="round"/>
          </g>
          <circle cx="${cx - (wide ? w * 0.1 : w * 0.12)}" cy="${h * 0.36}" r="${wide ? h * 0.24 : w * 0.36}" fill="url(#${p}lamp)" opacity=".6"/>`;
      },
    },
    ruins: {
      bg: ['#15231A', '#6E8F63'],
      draw(w, h, wide, r, p) {
        let blds = '';
        for (let i = 0; i < (wide ? 8 : 5); i++) {
          const bw = w * (0.1 + r() * 0.07), bh = h * (0.2 + r() * 0.26), x = i * (w / (wide ? 8 : 5)) - w * 0.02, y = h * 0.74 - bh;
          blds += `<rect x="${x}" y="${y}" width="${bw}" height="${bh + h * 0.26}" fill="#1B2E22"/><rect x="${x + bw * 0.2}" y="${y - h * 0.04}" width="${bw * 0.25}" height="${h * 0.04}" fill="#1B2E22"/>`;
        }
        let vines = '';
        for (let i = 0; i < 8; i++) { const x = r() * w; vines += `<path d="M ${x} 0 q ${(r() - 0.5) * w * 0.15} ${h * 0.35} ${(r() - 0.5) * w * 0.1} ${h * (0.55 + r() * 0.3)}" fill="none" stroke="#3D6B46" stroke-opacity=".45" stroke-width="${wide ? 4 : 2}"/>`; }
        return `<defs>${rg(p + 'sun', '0.6', '0.5', '0.5', [[0, '#F5D6A4', 0.55], [1, '#F5D6A4', 0]])}</defs>
          <rect width="${w}" height="${h}" fill="url(#${p}sun)"/>
          <circle cx="${w * 0.6}" cy="${h * 0.52}" r="${wide ? h * 0.16 : w * 0.2}" fill="#F2D7AC" opacity=".55"/>
          ${blds}${vines}
          <path d="M0 ${h * 0.78} Q ${w * 0.4} ${h * 0.72} ${w} ${h * 0.8} V${h} H0Z" fill="#122017"/>`;
      },
    },
  };

  function titleOverlay(item, w, h, dark) {
    const lines = item.artTitle || [item.title];
    const fs = lines.length > 1 ? 32 : 35;
    const baseY = h - 32 - (lines.length - 1) * 37;
    const fill = dark ? '#0E171B' : '#FFF7EE';
    return `<g fill="${fill}" font-size="${fs}" font-weight="600" letter-spacing="${dark ? '-0.8' : '-0.6'}">${lines.map((line, i) => `<text x="26" y="${baseY + i * 37}">${esc(line)}</text>`).join('')}</g>`;
  }

  function posterArt(item) {
    const scene = SCENES[item.art] || SCENES.space;
    const p = 'a' + (++uid) + '-';
    const w = 400, h = 600, r = rng(hash(item.id));
    const shade = scene.darkText
      ? `<defs>${lg(p + 'lt', 0, 0, 0, 1, [[0, '#FFFFFF', 0], [1, '#FFFFFF', 0.45]])}</defs><rect y="360" width="400" height="240" fill="url(#${p}lt)"/>`
      : `<defs>${lg(p + 'dk', 0, 0, 0, 1, [[0, '#04060A', 0], [0.55, '#04060A', 0.55], [1, '#04060A', 0.92]])}</defs><rect y="300" width="400" height="300" fill="url(#${p}dk)"/>`;
    return `<svg class="art-svg" viewBox="0 0 400 600" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <defs>${lg(p + 'bg', 0.15, 0, 0.85, 1, [[0, scene.bg[0]], [1, scene.bg[1]]])}</defs>
      <rect width="400" height="600" fill="url(#${p}bg)"/>
      ${scene.draw(w, h, false, r, p)}
      ${shade}
      ${titleOverlay(item, w, h, scene.darkText)}
    </svg>`;
  }

  function wideArt(item) {
    const scene = SCENES[item.art] || SCENES.space;
    const p = 'w' + (++uid) + '-';
    const w = 1600, h = 900, r = rng(hash(item.id) ^ 0x9e3779b9);
    return `<svg class="art-svg" viewBox="0 0 1600 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <defs>${lg(p + 'bg', 0.1, 0, 0.9, 1, [[0, scene.bg[0]], [1, scene.bg[1]]])}</defs>
      <rect width="1600" height="900" fill="url(#${p}bg)"/>
      ${scene.draw(w, h, true, r, p)}
    </svg>`;
  }

  function liveArt(channel) {
    const p = 'l' + (++uid) + '-';
    const logo = channel.logo;
    const w = 1600, h = 900, r = rng(hash(channel.id));
    let panels = '';
    for (let i = 0; i < 6; i++) panels += `<rect x="${80 + i * 250}" y="${110 + (i % 2) * 40}" width="190" height="300" rx="10" fill="${logo.accent}" opacity="${0.07 + (i % 3) * 0.035}"/>`;
    return `<svg class="art-svg" viewBox="0 0 1600 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <defs>
        ${lg(p + 'bg', 0, 0, 1, 1, [[0, '#050D10'], [1, '#112128']])}
        ${rg(p + 'glow', '0.72', '0.38', '0.6', [[0, logo.accent, 0.34], [0.6, logo.bg, 0.16], [1, '#000', 0]])}
        ${lg(p + 'floor', 0, 0, 0, 1, [[0, '#051014', 0], [1, '#020708', 0.95]])}
      </defs>
      <rect width="1600" height="900" fill="url(#${p}bg)"/>
      <rect width="1600" height="900" fill="url(#${p}glow)"/>
      ${panels}
      <g fill="none" stroke="${logo.accent}" opacity=".22">
        <circle cx="1180" cy="380" r="210" stroke-width="2"/>
        <circle cx="1180" cy="380" r="300" stroke-width="1.5"/>
        <circle cx="1180" cy="380" r="410" stroke-width="1" stroke-dasharray="5 12"/>
      </g>
      <text x="1120" y="520" text-anchor="middle" font-size="280" font-weight="700" fill="${logo.fg}" opacity=".1">${esc(logo.mark)}</text>
      <path d="M0 690 Q 520 620 1040 676 T 1600 650 V900 H0Z" fill="#081418" opacity=".85"/>
      <path d="M0 690 Q 520 620 1040 676 T 1600 650" fill="none" stroke="${logo.accent}" stroke-opacity=".28" stroke-width="2"/>
      <rect y="760" width="1600" height="140" fill="url(#${p}floor)"/>
      <rect x="96" y="606" width="420" height="34" rx="6" fill="${logo.bg}" opacity=".85"/>
      <rect x="96" y="606" width="140" height="34" rx="6" fill="${logo.accent}" opacity=".9"/>
      <circle cx="780" cy="720" r="${5 + r() * 2}" fill="#FF5F6D" opacity=".9"/>
      <g opacity=".35" stroke="${logo.accent}" stroke-width="1.5">${Array.from({ length: 12 }, (_, i) => `<line x1="${100 + i * 120}" y1="820" x2="${130 + i * 120}" y2="820" stroke-linecap="round"/>`).join('')}</g>
    </svg>`;
  }

  window.WTV_ART = { posterArt, wideArt, liveArt };
})();
