/* WalacTV · ilustraciones SVG procedurales para los reproductores (sin imágenes externas) */
(function () {
  let uid = 0;
  const rng = (seed) => {
    let s = seed >>> 0 || 1;
    return () => {
      s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
      return s / 4294967296;
    };
  };
  const lg = (id, x1, y1, x2, y2, stops) => `<linearGradient id="${id}" x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}">${stops.map(([o, c, a]) => `<stop offset="${o}" stop-color="${c}"${a !== undefined ? ` stop-opacity="${a}"` : ''}/>`).join('')}</linearGradient>`;
  const rg = (id, cx, cy, r, stops, fx, fy) => `<radialGradient id="${id}" cx="${cx}" cy="${cy}" r="${r}"${fx !== undefined ? ` fx="${fx}" fy="${fy}"` : ''}>${stops.map(([o, c, a]) => `<stop offset="${o}" stop-color="${c}"${a !== undefined ? ` stop-opacity="${a}"` : ''}/>`).join('')}</radialGradient>`;
  const grain = (id) => `<filter id="${id}" x="0" y="0" width="100%" height="100%"><feTurbulence type="fractalNoise" baseFrequency="0.82" numOctaves="2" seed="11" stitchTiles="stitch"/><feColorMatrix type="saturate" values="0"/></filter>`;
  const vignette = (id) => `<radialGradient id="${id}" cx="0.5" cy="0.46" r="0.74"><stop offset="0.52" stop-color="#000" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity="0.68"/></radialGradient>`;

  function corridor(p, w, h) {
    const vx = 1015;
    const back = { x0: 820, x1: 1210, y0: 255, y1: 605 };
    const stars = [];
    // Paneles en perspectiva de las paredes laterales
    for (let i = 0; i < 5; i++) {
      const t0 = 0.12 + i * 0.165, t1 = t0 + 0.145;
      const lt = (t, topY, bottomY, x0, x1) => [x0 + (x1 - x0) * t, topY + (bottomY - topY) * t];
      const [ax, ay] = lt(t0, 0, 900, 0, 820);
      const [bx, by] = lt(t1, 0, 900, 0, 820);
      const [cx, cy] = lt(t1, 255, 605, 820, 820);
      const [dx, dy] = lt(t0, 255, 605, 820, 820);
      stars.push(`<path d="M ${ax} ${ay} L${bx} ${by} L${cx} ${cy} L${dx} ${dy}Z" fill="${i % 2 ? '#1a3731' : '#17322d'}" opacity=".55" stroke="#8dc3b4" stroke-opacity=".11" stroke-width="1.2"/>`);
      const [ex, ey] = [1600 - ax, ay], [fx, fy] = [1600 - bx, by], [gx, gy] = [1600 - cx, cy], [hx, hy] = [1600 - dx, dy];
      stars.push(`<path d="M ${ex} ${ey} L${fx} ${fy} L${gx} ${gy} L${hx} ${hy}Z" fill="${i % 2 ? '#0a1716' : '#0c1b19'}" opacity=".82" stroke="#7aa99d" stroke-opacity=".09" stroke-width="1.2"/>`);
    }
    // Líneas de fuga
    const fuga = [
      `M 0 300 L 820 330`, `M 0 600 L 820 555`,
      `M 1600 300 L 1210 330`, `M 1600 600 L 1210 555`,
      `M 0 0 L 820 255`, `M 1600 0 L 1210 255`,
      `M 0 900 L 820 605`, `M 1600 900 L 1210 605`,
    ].map((d) => `<path d="${d}" stroke="#a6d1c4" stroke-opacity=".13" stroke-width="1.4" fill="none"/>`).join('');

    // Techo y luminarias
    const panel = (x0, x1, yTop, yBottom) => `<path d="M ${x0} ${yTop} L ${x1} ${yTop} L ${x1 + 26} ${yBottom} L ${x0 - 26} ${yBottom}Z" fill="#f2f7ec" opacity=".82"/>`;
    const ceilLight = panel(980, 1050, 214, 230) + panel(900, 1130, 146, 170) + panel(770, 1260, 67, 101) + panel(590, 1430, 0, 34);

    return `<defs>
        ${lg(p + 'bg', 0, 0, 0, 1, [[0, '#091512'], [0.55, '#10241f'], [1, '#0a1715']])}
        ${rg(p + 'glow', '0.64', '0.5', '0.52', [[0, '#e7f3e5', 0.55], [0.38, '#9cc7b8', 0.2], [1, '#0b1a17', 0]])}
        ${lg(p + 'floor', 0, 0, 0, 1, [[0, '#213a34'], [0.5, '#10211e'], [1, '#07100f']])}
        ${lg(p + 'left', 0, 0, 1, 1, [[0, '#1e3b35'], [1, '#122722']])}
        ${lg(p + 'right', 0, 0, 1, 1, [[0, '#0d1c1a'], [1, '#081311']])}
        ${lg(p + 'door', 0, 0, 1, 0, [[0, '#4f746b'], [0.5, '#a7c8bd'], [0.52, '#5a7d73'], [1, '#37534d']])}
        ${lg(p + 'rim', 0, 0, 1, 0, [[0, '#dfeee8', 0], [0.65, '#c3e0d6', 0.15], [1, '#effaf5', 0.55]])}
        ${rg(p + 'lamp', '0.5', '0.5', '0.5', [[0, '#fff6e2', 0.8], [1, '#fff6e2', 0]])}
        ${vignette(p + 'vig')}
        ${grain(p + 'grain')}
      </defs>
      <rect width="${w}" height="${h}" fill="url(#${p}bg)"/>
      <path d="M0 0 H${w} L1210 255 H820Z" fill="#0a1715"/>
      <path d="M0 0 L820 255 V605 L0 900Z" fill="url(#${p}left)"/>
      <path d="M${w} 0 L1210 255 V605 L${w} 900Z" fill="url(#${p}right)"/>
      <rect x="820" y="255" width="390" height="350" fill="#17302b"/>
      ${stars.join('')}
      <path d="M0 0 H${w} L1210 255 H820Z" fill="#0b1917"/>
      ${ceilLight}
      <ellipse cx="1010" cy="130" rx="380" ry="95" fill="url(#${p}lamp)" opacity=".34"/>
      <!-- Puerta del fondo -->
      <rect x="920" y="298" width="190" height="307" fill="#0e1e1b" stroke="#84b3a5" stroke-opacity=".25" stroke-width="2"/>
      <rect x="934" y="314" width="78" height="291" fill="url(#${p}door)"/>
      <rect x="1018" y="314" width="78" height="291" fill="url(#${p}door)" opacity=".9"/>
      <line x1="1015" y1="314" x2="1015" y2="605" stroke="#132521" stroke-width="3"/>
      <rect x="934" y="314" width="162" height="291" fill="none" stroke="#d7e9e2" stroke-opacity=".2"/>
      <circle cx="1015" cy="284" r="5.5" fill="#ff6f7d"/>
      <circle cx="1015" cy="284" r="14" fill="none" stroke="#ff6f7d" stroke-opacity=".28" stroke-width="2"/>
      <path d="M966 284 h24 M1040 284 h24" stroke="#e5b7a8" stroke-opacity=".28" stroke-width="2"/>
      <!-- Suelo -->
      <path d="M0 900 L820 605 H1210 L${w} 900Z" fill="url(#${p}floor)"/>
      ${fuga}
      <ellipse cx="1015" cy="640" rx="250" ry="80" fill="url(#${p}glow)" opacity=".7"/>
      <rect x="935" y="605" width="160" height="295" fill="#c9e4da" opacity=".06"/>
      <rect x="975" y="605" width="18" height="295" fill="#e3f2eb" opacity=".1"/>
      <rect x="1052" y="605" width="18" height="295" fill="#e3f2eb" opacity=".07"/>
      <path d="M 0 808 Q 420 742 820 690 T 1600 840" fill="none" stroke="#bbd8ce" stroke-opacity=".08" stroke-width="2"/>
      <!-- Figura de espaldas -->
      <ellipse cx="648" cy="760" rx="104" ry="18" fill="#030807" opacity=".58"/>
      <g>
        <path d="M 606 624 L 600 734 Q 596 750 608 754 L 634 754 Q 642 752 640 740 L 648 654 L 646 624Z" fill="#050c0c"/>
        <path d="M 650 624 L 660 740 Q 662 752 674 754 L 696 752 Q 708 748 702 734 L 688 624Z" fill="#040a0a"/>
        <path d="M 586 578 Q 560 592 556 640 Q 554 664 564 680 Q 576 688 582 672 L 590 632 L 590 582Z" fill="#050c0c"/>
        <path d="M 706 580 Q 732 592 738 638 Q 742 662 732 678 Q 720 686 712 670 L 704 630 L 702 584Z" fill="#040a0a"/>
        <path d="M 588 576 Q 594 552 624 546 L 668 546 Q 698 552 706 578 L 702 632 Q 652 648 594 634Z" fill="#071010"/>
        <path d="M 634 538 L 660 538 L 658 554 L 636 554Z" fill="#060d0d"/>
        <ellipse cx="646" cy="512" rx="27" ry="33" fill="#060d0d"/>
        <path d="M 620 506 Q 624 482 646 478 Q 670 476 675 504 Q 662 490 644 490 Q 630 492 620 506Z" fill="#0a1413"/>
        <path d="M 677 488 Q 692 512 686 546" fill="none" stroke="url(#${p}rim)" stroke-width="2.6" stroke-linecap="round"/>
        <path d="M 702 576 Q 714 586 720 604" fill="none" stroke="#d8ece4" stroke-opacity=".2" stroke-width="2.4" stroke-linecap="round"/>
      </g>
      <rect x="714" y="646" width="44" height="36" rx="4" fill="#0b1615" stroke="#84b2a5" stroke-opacity=".18"/>
      <path d="M 714 660 H 758" stroke="#84b2a5" stroke-opacity=".14" stroke-width="1.5"/>
      <path d="M 0 900 L${w} 900 V760 Q 800 838 0 790Z" fill="#020605" opacity=".42"/>
      <rect width="${w}" height="${h}" fill="url(#${p}vig)"/>
      <rect width="${w}" height="${h}" filter="url(#${p}grain)" opacity=".075"/>`;
  }

  function snowNight(p, w, h) {
    const r = rng(0x5e2a91);
    let stars = '';
    for (let i = 0; i < 90; i++) {
      stars += `<circle cx="${(r() * w).toFixed(1)}" cy="${(r() * h * 0.52).toFixed(1)}" r="${(0.5 + r() * 1.4).toFixed(2)}" fill="#eef3ff" opacity="${(0.25 + r() * 0.65).toFixed(2)}"/>`;
    }
    let pines = '';
    const tree = (x, base, hgt, color, op) => {
      const half = hgt * 0.26;
      pines += `<path d="M ${x} ${base - hgt} L ${x - half * 0.55} ${base - hgt * 0.62} L ${x - half * 0.22} ${base - hgt * 0.62} L ${x - half} ${base - hgt * 0.2} L ${x - half * 0.35} ${base - hgt * 0.2} L ${x - half * 1.25} ${base} H ${x + half * 1.25} L ${x + half * 0.35} ${base - hgt * 0.2} L ${x + half} ${base - hgt * 0.2} L ${x + half * 0.22} ${base - hgt * 0.62} L ${x + half * 0.55} ${base - hgt * 0.62}Z" fill="${color}" opacity="${op}"/>`;
    };
    for (let i = 0; i < 13; i++) {
      const x = 40 + i * 128 + (r() - 0.5) * 60;
      tree(x, 605 + r() * 40, 170 + r() * 120, '#0b1730', 0.72);
    }
    for (let i = 0; i < 7; i++) {
      const x = 100 + i * 230 + (r() - 0.5) * 90;
      tree(x, 700 + r() * 30, 250 + r() * 120, '#070f22', 0.92);
    }
    let flakes = '';
    for (let i = 0; i < 95; i++) {
      flakes += `<circle cx="${(r() * w).toFixed(1)}" cy="${(r() * h).toFixed(1)}" r="${(0.8 + r() * 2.2).toFixed(2)}" fill="#fff" opacity="${(0.25 + r() * 0.55).toFixed(2)}"/>`;
    }
    let boxes = '';
    for (let i = 0; i < 4; i++) boxes += `<rect x="${240 + i * 58}" y="514" width="49" height="40" rx="3" fill="${i % 2 ? '#f8d18f' : '#ffdfad'}" opacity=".86"/>`;

    return `<defs>
        ${lg(p + 'sky', 0, 0, 0, 1, [[0, '#050a19'], [0.45, '#1a2a55'], [0.74, '#4e3d63'], [0.9, '#8b5b60']])}
        ${rg(p + 'moon', '0.42', '0.36', '0.72', [[0, '#fff9eb'], [0.62, '#f2e3c8'], [1, '#c9b8b0']])}
        ${rg(p + 'halo', '0.5', '0.5', '0.5', [[0, '#f6e3c8', 0.34], [1, '#f6e3c8', 0]])}
        ${lg(p + 'snow1', 0, 0, 0, 1, [[0, '#8296bb'], [1, '#3c4e76']])}
        ${lg(p + 'snow2', 0, 0, 0, 1, [[0, '#b8c7df'], [1, '#6d7fa8']])}
        ${lg(p + 'snow3', 0, 0, 0, 1, [[0, '#d6e0ee'], [1, '#8e9dbf']])}
        ${rg(p + 'warm', '0.5', '0.5', '0.5', [[0, '#ffce8a', 0.66], [0.55, '#ffb56b', 0.22], [1, '#ffb56b', 0]])}
        ${vignette(p + 'vig')}
        ${grain(p + 'grain')}
      </defs>
      <rect width="${w}" height="${h}" fill="url(#${p}sky)"/>
      ${stars}
      <circle cx="1160" cy="215" r="230" fill="url(#${p}halo)"/>
      <circle cx="1160" cy="215" r="78" fill="url(#${p}moon)"/>
      <circle cx="1132" cy="196" r="14" fill="#c9b8a8" opacity=".28"/>
      <circle cx="1186" cy="242" r="21" fill="#c9b8a8" opacity=".22"/>
      <circle cx="1198" cy="188" r="8" fill="#c9b8a8" opacity=".2"/>
      <path d="M0 520 L160 438 L310 490 L480 396 L650 486 L820 430 L1010 500 L1180 452 L1370 505 L1600 444 V650 H0Z" fill="#172445" opacity=".8"/>
      <path d="M0 566 L220 500 L420 548 L620 498 L840 560 L1080 514 L1300 562 L1600 520 V680 H0Z" fill="#101c38" opacity=".9"/>
      ${pines}
      <!-- Casa con ventanas cálidas -->
      <ellipse cx="390" cy="612" rx="310" ry="120" fill="url(#${p}warm)" opacity=".55"/>
      <g>
        <rect x="236" y="472" width="300" height="146" fill="#0b1426"/>
        <path d="M 208 476 L 386 380 L 566 476Z" fill="#070f1f"/>
        <rect x="466" y="388" width="30" height="66" fill="#0d1730"/>
        <rect x="236" y="488" width="300" height="8" fill="#3f4f72" opacity=".5"/>
        <rect x="258" y="498" width="70" height="64" rx="2" fill="#ffd293" opacity=".92"/>
        <line x1="293" y1="498" x2="293" y2="562" stroke="#141d32" stroke-width="4"/>
        <line x1="258" y1="530" x2="328" y2="530" stroke="#141d32" stroke-width="4"/>
        <rect x="358" y="500" width="62" height="110" fill="#111b31" stroke="#4b5e86" stroke-opacity=".4" stroke-width="2"/>
        <circle cx="408" cy="560" r="3" fill="#ffcf8b"/>
        <rect x="446" y="510" width="62" height="52" rx="2" fill="#ffd79e" opacity=".85"/>
        <line x1="477" y1="510" x2="477" y2="562" stroke="#141d32" stroke-width="3"/>
      </g>
      <!-- Carretera y nieve -->
      <path d="M0 650 Q 360 588 760 640 T 1600 610 V900 H0Z" fill="url(#${p}snow1)"/>
      <path d="M0 740 Q 420 690 820 730 T 1600 690 V900 H0Z" fill="url(#${p}snow2)"/>
      <path d="M0 820 Q 520 770 920 812 T 1600 780 V900 H0Z" fill="url(#${p}snow3)"/>
      <ellipse cx="410" cy="672" rx="250" ry="46" fill="#ffce8a" opacity=".16"/>
      <!-- Silueta frente a la casa -->
      <ellipse cx="848" cy="716" rx="72" ry="13" fill="#050a17" opacity=".6"/>
      <g transform="translate(848 714)">
        <path d="M -24 0 Q -28 -96 -12 -134 Q 0 -150 12 -134 Q 28 -96 24 0Z" fill="#060b17"/>
        <ellipse cy="-160" rx="19" ry="22" fill="#060b17"/>
        <path d="M 6 -178 Q 24 -164 20 -138" fill="none" stroke="#ffd79e" stroke-opacity=".5" stroke-width="2.2"/>
      </g>
      <!-- Coche rojo aparcado -->
      <g transform="translate(980 682)">
        <ellipse cx="72" cy="48" rx="118" ry="15" fill="#071023" opacity=".55"/>
        <path d="M 0 24 Q 8 0 38 0 L 102 0 Q 138 2 156 28 L 166 42 Q 168 52 154 52 H 8 Q -8 52 -8 40 Q -8 30 0 24Z" fill="#7e2328"/>
        <path d="M 36 6 L 96 6 Q 120 8 136 26 L 24 26 Q 24 12 36 6Z" fill="#a9c0d8" opacity=".42"/>
        <circle cx="34" cy="52" r="15" fill="#070c17"/><circle cx="34" cy="52" r="7" fill="#2b3a5b"/>
        <circle cx="134" cy="52" r="15" fill="#070c17"/><circle cx="134" cy="52" r="7" fill="#2b3a5b"/>
        <rect x="164" y="30" width="8" height="8" rx="2" fill="#ffe1a3"/>
        <rect x="-8" y="30" width="7" height="8" rx="2" fill="#ff6f6f"/>
      </g>
      ${boxes}
      ${flakes}
      <rect width="${w}" height="${h}" fill="url(#${p}vig)"/>
      <rect width="${w}" height="${h}" filter="url(#${p}grain)" opacity=".07"/>`;
  }

  function redArchive(p, w, h) {
    const r = rng(0x91c3);
    let shelves = '';
    for (let side = 0; side < 2; side++) {
      const bx = side === 0 ? 60 : 1040;
      shelves += `<rect x="${bx}" y="110" width="500" height="690" fill="#15090c"/>`;
      for (let row = 0; row < 6; row++) {
        const y = 150 + row * 108;
        shelves += `<rect x="${bx + 14}" y="${y + 92}" width="472" height="9" fill="#3a1c21"/>`;
        let x = bx + 22;
        while (x < bx + 470) {
          const bw = 18 + r() * 20, bh = 60 + r() * 24;
          shelves += `<rect x="${x.toFixed(1)}" y="${(y + 92 - bh).toFixed(1)}" width="${bw.toFixed(1)}" height="${bh.toFixed(1)}" rx="2" fill="${['#2f1419', '#3c1a20', '#261015', '#442027'][Math.floor(r() * 4)]}" stroke="#6b3139" stroke-opacity=".3"/>`;
          x += bw + 4;
        }
      }
    }
    return `<defs>
        ${lg(p + 'bg', 0, 0, 0, 1, [[0, '#0d0709'], [0.55, '#1f0d12'], [1, '#34141a']])}
        ${rg(p + 'lamp', '0.5', '0.5', '0.5', [[0, '#ffd292', 0.85], [0.5, '#ff9b5c', 0.26], [1, '#ff9b5c', 0]])}
        ${lg(p + 'desk', 0, 0, 0, 1, [[0, '#2a1418'], [1, '#0b0608']])}
        ${vignette(p + 'vig')}
        ${grain(p + 'grain')}
      </defs>
      <rect width="${w}" height="${h}" fill="url(#${p}bg)"/>
      ${shelves}
      <path d="M 500 160 Q 800 220 1100 160 V 760 Q 800 700 500 760Z" fill="#0b0608" opacity=".55"/>
      <rect x="500" y="690" width="600" height="160" fill="url(#${p}desk)"/>
      <ellipse cx="810" cy="610" rx="470" ry="280" fill="url(#${p}lamp)" opacity=".62"/>
      <g transform="translate(806 620)">
        <rect x="-150" y="54" width="300" height="24" rx="4" fill="#170d10"/>
        <rect x="-92" y="-88" width="184" height="128" fill="#f0d6a7" opacity=".92"/>
        <rect x="-72" y="-68" width="144" height="7" fill="#4b2228" opacity=".65"/>
        <rect x="-72" y="-48" width="104" height="7" fill="#4b2228" opacity=".5"/>
        <rect x="-72" y="-28" width="126" height="7" fill="#4b2228" opacity=".5"/>
        <rect x="-72" y="-8" width="84" height="7" fill="#4b2228" opacity=".45"/>
        <path d="M 120 42 L 122 -16 Q 122 -30 136 -30 L 166 -30 Q 180 -30 180 -16 L 182 42Z" fill="#3b1c21"/>
        <path d="M 128 42 L 130 -8 Q 130 -22 146 -22 Q 162 -22 162 -8 L 164 42Z" fill="#ffd79e" opacity=".16"/>
      </g>
      <circle cx="312" cy="264" r="46" fill="#ff6f7d" opacity=".2"/>
      <circle cx="312" cy="264" r="7" fill="#ff6f7d"/>
      <rect width="${w}" height="${h}" fill="url(#${p}vig)"/>
      <rect width="${w}" height="${h}" filter="url(#${p}grain)" opacity=".08"/>`;
  }

  const SCENES = { corridor, snowNight, redArchive };

  function wideArt(key) {
    const draw = SCENES[key];
    if (!draw) return '';
    const p = 's' + (++uid) + '-';
    return `<svg class="art-svg" viewBox="0 0 1600 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true" role="presentation">${draw(p, 1600, 900)}</svg>`;
  }

  window.WTV_PLAYER_ART = { wideArt };
})();
