/* Datos de ejemplo para los mockups de Eventos. Canales y calidades son ficticios;
   los nombres de competiciones/equipos se inspiran en la cartelera pública. */
window.WALAC_EVENTS = {
  now: '18:42',
  today: '2026-12-26',
  days: [
    {
      date: '2026-12-26', relative: 'Hoy', weekday: 'sábado', dateShort: '26 dic', month: 'diciembre', year: '2026',
      events: [
        {
          id: 'e1', time: '10:30', sport: 'Fútbol', competition: 'LaLiga Futures', stage: 'Fase de grupos',
          teams: 'Sevilla FC Academy vs Las Palmas Academy',
          channels: [
            { id: 'm-laliga', name: 'M+ LALIGA', available: true, variants: [
              { id: 'v1', quality: '4K', title: 'M+ LALIGA TV 4K UHD', note: 'Principal' },
              { id: 'v2', quality: 'FHD', title: 'M+ LALIGA TV FHD', note: 'Español' },
              { id: 'v3', quality: 'HD', title: 'M. LALIGA 1 HD', note: 'Respaldo' },
              { id: 'v4', quality: 'FHD', title: 'M. LALIGA 1 FHD', note: 'Segunda señal' }
            ]},
            { id: 'hypermotion', name: 'LALIGA TV HYPERMOTION', available: true, variants: [
              { id: 'v5', quality: 'FHD', title: 'LALIGA TV HYPERMOTION FHD', note: 'Principal' },
              { id: 'v6', quality: 'HD', title: 'LALIGA TV HYPERMOTION HD', note: 'Respaldo' },
              { id: 'v7', quality: 'SD', title: 'LALIGA TV HYPERMOTION SD', note: 'Ahorro de datos' }
            ]},
            { id: 'laliga-bar', name: 'LALIGA TV BAR', available: false, variants: [] }
          ]
        },
        {
          id: 'e2', time: '13:30', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Fulham vs Brighton',
          channels: [
            { id: 'dazn1', name: 'DAZN 1', available: true, variants: [
              { id: 'v8', quality: '4K', title: 'DAZN 1 4K UHD', note: 'Principal' },
              { id: 'v9', quality: 'FHD', title: 'DAZN 1 FHD', note: 'Español' },
              { id: 'v10', quality: 'HD', title: 'DAZN 1 HD', note: 'Respaldo' },
              { id: 'v11', quality: 'FHD', title: 'DAZN 1 FHD · Opción 2', note: 'Señal duplicada' }
            ]},
            { id: 'dazn1bar', name: 'DAZN 1 BAR', available: true, variants: [
              { id: 'v12', quality: 'FHD', title: 'DAZN 1 Bar FHD', note: 'Bar' },
              { id: 'v13', quality: 'HD', title: 'DAZN 1 Bar HD', note: 'Bar' }
            ]}
          ]
        },
        {
          id: 'e3', time: '16:00', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Tottenham vs Bournemouth',
          channels: [
            { id: 'dazn2', name: 'DAZN 2', available: true, variants: [
              { id: 'v14', quality: 'FHD', title: 'DAZN 2 FHD', note: 'Principal' },
              { id: 'v15', quality: 'HD', title: 'DAZN 2 HD', note: 'Respaldo' },
              { id: 'v16', quality: 'SD', title: 'DAZN 2 SD', note: 'Ahorro de datos' }
            ]},
            { id: 'dazn2bar', name: 'DAZN 2 BAR', available: true, variants: [
              { id: 'v17', quality: 'FHD', title: 'DAZN 2 Bar FHD', note: 'Bar' }
            ]}
          ]
        },
        {
          id: 'e4', time: '16:00', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Everton vs Sunderland',
          channels: [
            { id: 'dazn4', name: 'DAZN 4', available: true, variants: [
              { id: 'v18', quality: 'FHD', title: 'DAZN 4 FHD', note: 'Principal' },
              { id: 'v19', quality: 'SD', title: 'DAZN 4 SD', note: 'Ahorro de datos' }
            ]}
          ]
        },
        {
          id: 'e5', time: '18:30', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Hull City vs Liverpool',
          channels: [
            { id: 'dazn1b', name: 'DAZN 1', available: true, variants: [
              { id: 'v20', quality: 'FHD', title: 'DAZN 1 FHD', note: 'Español' },
              { id: 'v21', quality: 'HD', title: 'DAZN 1 HD', note: 'Respaldo' }
            ]},
            { id: 'mchampions', name: 'M+ LIGA DE CAMPEONES', available: true, variants: [
              { id: 'v22', quality: '4K', title: 'M+ LIGA DE CAMPEONES 4K UHD', note: 'Principal' },
              { id: 'v23', quality: 'FHD', title: 'M+ LIGA DE CAMPEONES FHD', note: 'Español' },
              { id: 'v24', quality: 'HD', title: 'M. LIGA DE CAMPEONES 1 HD', note: 'Respaldo' },
              { id: 'v25', quality: 'FHD', title: 'M+ LIGA DE CAMPEONES FHD · Opción 2', note: 'Señal duplicada' }
            ]}
          ]
        },
        {
          id: 'e6', time: '21:00', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Newcastle vs Manchester City',
          channels: [
            { id: 'mchampions2', name: 'M+ LIGA DE CAMPEONES', available: true, variants: [
              { id: 'v26', quality: '4K', title: 'M+ LIGA DE CAMPEONES 4K UHD', note: 'Principal' },
              { id: 'v27', quality: 'FHD', title: 'M+ LIGA DE CAMPEONES FHD', note: 'Español' },
              { id: 'v28', quality: 'HD', title: 'M+ LIGA DE CAMPEONES HD', note: 'Respaldo' },
              { id: 'v29', quality: 'SD', title: 'M+ LIGA DE CAMPEONES SD', note: 'Ahorro de datos' }
            ]},
            { id: 'mplus', name: 'M+ PLUS', available: true, variants: [
              { id: 'v30', quality: 'FHD', title: 'M+ PLUS FHD', note: 'Principal' },
              { id: 'v31', quality: 'HD', title: 'M+ PLUS HD', note: 'Respaldo' },
              { id: 'v32', quality: 'HD', title: 'M+ PLUS HD · Opción 2', note: 'Señal duplicada' }
            ]},
            { id: 'mplus-vamos', name: 'M+ VAMOS', available: false, variants: [] }
          ]
        },
        {
          id: 'e7', time: '02:00', sport: 'Baloncesto', competition: 'NBA', stage: 'Liga Regular',
          teams: 'Minnesota Timberwolves vs Oklahoma C. Thunder',
          channels: [
            { id: 'mvamos', name: 'M+ VAMOS', available: true, variants: [
              { id: 'v33', quality: 'FHD', title: 'M+ VAMOS FHD', note: 'Principal' },
              { id: 'v34', quality: 'HD', title: 'M+ VAMOS HD', note: 'Respaldo' },
              { id: 'v35', quality: 'SD', title: 'M+ VAMOS SD', note: 'Ahorro de datos' }
            ]}
          ]
        },
        {
          id: 'e8', time: '15:00', sport: 'Ciclismo', competition: 'Copa del Mundo Ciclocross', stage: 'Carrera femenina',
          teams: 'Gavere · Carrera femenina',
          channels: [
            { id: 'mgolf', name: 'M+ GOLF', available: true, variants: [
              { id: 'v36', quality: 'FHD', title: 'M+ GOLF FHD', note: 'Principal' },
              { id: 'v37', quality: 'HD', title: 'M+ GOLF HD', note: 'Respaldo' }
            ]},
            { id: 'eurosport', name: 'EUROSPORT 1', available: false, variants: [] }
          ]
        },
        {
          id: 'e9', time: '21:00', sport: 'Artes marciales', competition: 'UFC 300', stage: 'Prelims',
          teams: 'Peleador Uno vs Peleador Dos',
          channels: [
            { id: 'tnt', name: 'TNT SPORTS', available: true, variants: [
              { id: 'v38', quality: 'FHD', title: 'TNT SPORTS 1 FHD', note: 'Principal' },
              { id: 'v39', quality: 'HD', title: 'TNT SPORTS 1 HD', note: 'Respaldo' }
            ]},
            { id: 'paramount-es', name: 'PARAMOUNT PRELIMS ES', available: true, variants: [
              { id: 'v40', quality: 'FHD', title: 'Paramount+ UFC Prelims ES FHD', note: 'Español' },
              { id: 'v41', quality: 'HD', title: 'Paramount+ UFC Prelims ES HD', note: 'Respaldo' }
            ]},
            { id: 'paramount-en', name: 'PARAMOUNT PRELIMS EN', available: true, variants: [
              { id: 'v42', quality: 'FHD', title: 'Paramount+ UFC Prelims EN FHD', note: 'Inglés' }
            ]}
          ]
        }
      ]
    },
    {
      date: '2026-12-27', relative: 'Mañana', weekday: 'domingo', dateShort: '27 dic', month: 'diciembre', year: '2026',
      events: [
        {
          id: 'e10', time: '10:30', sport: 'Fútbol', competition: 'LaLiga Futures', stage: 'Fase de grupos',
          teams: 'FC Barcelona Academy vs Elche Academy',
          channels: [
            { id: 'm-laliga-b', name: 'M+ LALIGA', available: true, variants: [
              { id: 'v43', quality: '4K', title: 'M+ LALIGA TV 4K UHD', note: 'Principal' },
              { id: 'v44', quality: 'FHD', title: 'M+ LALIGA TV FHD', note: 'Español' }
            ]},
            { id: 'hypermotion-b', name: 'LALIGA TV HYPERMOTION', available: true, variants: [
              { id: 'v45', quality: 'FHD', title: 'LALIGA TV HYPERMOTION FHD', note: 'Principal' },
              { id: 'v46', quality: 'HD', title: 'LALIGA TV HYPERMOTION HD', note: 'Respaldo' }
            ]}
          ]
        },
        {
          id: 'e11', time: '12:00', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Aston Villa vs Leeds Utd',
          channels: [
            { id: 'dazn1-c', name: 'DAZN 1', available: true, variants: [
              { id: 'v47', quality: 'FHD', title: 'DAZN 1 FHD', note: 'Español' },
              { id: 'v48', quality: 'HD', title: 'DAZN 1 HD', note: 'Respaldo' },
              { id: 'v49', quality: 'SD', title: 'DAZN 1 SD', note: 'Ahorro de datos' }
            ]},
            { id: 'dazn1bar-c', name: 'DAZN 1 BAR', available: true, variants: [
              { id: 'v50', quality: 'FHD', title: 'DAZN 1 Bar FHD', note: 'Bar' }
            ]}
          ]
        },
        {
          id: 'e12', time: '16:00', sport: 'Fútbol', competition: 'LaLiga', stage: 'Jornada 17',
          teams: 'Real Madrid vs Sevilla',
          channels: [
            { id: 'm-laliga-c', name: 'M+ LALIGA', available: true, variants: [
              { id: 'v51', quality: '4K', title: 'M+ LALIGA TV 4K UHD', note: 'Principal' },
              { id: 'v52', quality: 'FHD', title: 'M+ LALIGA TV FHD', note: 'Español' },
              { id: 'v53', quality: 'HD', title: 'M+ LALIGA TV HD', note: 'Respaldo' }
            ]},
            { id: 'dazn-laliga', name: 'DAZN LALIGA', available: true, variants: [
              { id: 'v54', quality: 'FHD', title: 'DAZN LALIGA FHD', note: 'Principal' },
              { id: 'v55', quality: 'HD', title: 'DAZN LALIGA HD', note: 'Respaldo' }
            ]}
          ]
        },
        {
          id: 'e13', time: '18:30', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Chelsea vs Arsenal',
          channels: [
            { id: 'dazn1-d', name: 'DAZN 1', available: true, variants: [
              { id: 'v56', quality: 'FHD', title: 'DAZN 1 FHD', note: 'Español' },
              { id: 'v57', quality: 'HD', title: 'DAZN 1 HD', note: 'Respaldo' }
            ]},
            { id: 'mchampions-c', name: 'M+ LIGA DE CAMPEONES', available: true, variants: [
              { id: 'v58', quality: '4K', title: 'M+ LIGA DE CAMPEONES 4K UHD', note: 'Principal' },
              { id: 'v59', quality: 'FHD', title: 'M+ LIGA DE CAMPEONES FHD', note: 'Español' }
            ]}
          ]
        },
        {
          id: 'e14', time: '21:00', sport: 'Baloncesto', competition: 'NBA', stage: 'Liga Regular',
          teams: 'Golden State Warriors vs Denver Nuggets',
          channels: [
            { id: 'mvamos-b', name: 'M+ VAMOS', available: true, variants: [
              { id: 'v60', quality: 'FHD', title: 'M+ VAMOS FHD', note: 'Principal' },
              { id: 'v61', quality: 'HD', title: 'M+ VAMOS HD', note: 'Respaldo' }
            ]}
          ]
        }
      ]
    },
    {
      date: '2026-12-28', relative: 'Lunes', weekday: 'lunes', dateShort: '28 dic', month: 'diciembre', year: '2026',
      events: [
        {
          id: 'e15', time: '02:20', sport: 'Fútbol Americano', competition: 'NFL', stage: 'Liga Regular',
          teams: 'Dallas Cowboys vs Jacksonville Jaguars',
          channels: [
            { id: 'dazn2-d', name: 'DAZN 2', available: true, variants: [
              { id: 'v62', quality: 'FHD', title: 'DAZN 2 FHD', note: 'Principal' },
              { id: 'v63', quality: 'HD', title: 'DAZN 2 HD', note: 'Respaldo' }
            ]}
          ]
        },
        {
          id: 'e16', time: '10:30', sport: 'Fútbol', competition: 'LaLiga Futures', stage: 'Fase de grupos',
          teams: 'Villarreal Academy vs Getafe Academy',
          channels: [
            { id: 'm-laliga-d', name: 'M+ LALIGA', available: true, variants: [
              { id: 'v64', quality: '4K', title: 'M+ LALIGA TV 4K UHD', note: 'Principal' },
              { id: 'v65', quality: 'FHD', title: 'M+ LALIGA TV FHD', note: 'Español' }
            ]},
            { id: 'hypermotion-d', name: 'LALIGA TV HYPERMOTION', available: true, variants: [
              { id: 'v66', quality: 'FHD', title: 'LALIGA TV HYPERMOTION FHD', note: 'Principal' },
              { id: 'v67', quality: 'SD', title: 'LALIGA TV HYPERMOTION SD', note: 'Ahorro de datos' }
            ]}
          ]
        },
        {
          id: 'e17', time: '12:00', sport: 'Fútbol', competition: 'LaLiga Futures', stage: 'Fase de grupos',
          teams: 'Real Madrid Academy vs Atlético Academy',
          channels: [
            { id: 'dazn-laliga-b', name: 'DAZN LALIGA', available: true, variants: [
              { id: 'v68', quality: 'FHD', title: 'DAZN LALIGA FHD', note: 'Principal' },
              { id: 'v69', quality: 'HD', title: 'DAZN LALIGA HD', note: 'Respaldo' }
            ]},
            { id: 'm-laliga-e', name: 'M+ LALIGA', available: true, variants: [
              { id: 'v70', quality: 'FHD', title: 'M+ LALIGA TV FHD', note: 'Español' }
            ]}
          ]
        },
        {
          id: 'e18', time: '21:00', sport: 'Fútbol', competition: 'Premier League', stage: 'Jornada 18',
          teams: 'Ipswich Town vs Brentford',
          channels: [
            { id: 'dazn3-d', name: 'DAZN 3', available: true, variants: [
              { id: 'v71', quality: 'FHD', title: 'DAZN 3 FHD', note: 'Principal' },
              { id: 'v72', quality: 'HD', title: 'DAZN 3 HD', note: 'Respaldo' }
            ]}
          ]
        }
      ]
    }
  ]
};
