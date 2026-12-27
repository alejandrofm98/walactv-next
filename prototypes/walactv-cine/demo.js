// Datos de muestra. Solo se conserva estado durante la visita.
const paths={
 Inicio:'M3 10 12 3 21 10V21H15V14H9V21H3Z',
 Directo:'M3 5H21V18H3Z M8 21H16 M10 9L15 12 10 15Z',
 Eventos:'M3 6H21V21H3Z M7 3V8 M17 3V8 M3 11H21 M8 16H11',
 Películas:'M3 10H21V21H3Z M3 10 2 5 20 2 21 7Z M7 4 11 8 M14 3 18 7',
 Series:'M3 9H21V21H3Z M5 6H19 M8 3H16 M10 12 15 15 10 18Z',
 'Mi lista':'M6 3H18V21L12 17 6 21Z',
 buscar:'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15 21 21',
 volver:'M20 12H4 M11 5 4 12 11 19',play:'M6 3Q6 2 8 3L21 11Q22 12 21 13L8 21Q6 22 6 21Z',
 sumar:'M4 12H20 M12 4V20',ok:'M4 12 10 18 20 6',salir:'M6 6 18 18 M6 18 18 6',
 menos:'M15 6 9 12 15 18',mas:'M9 6 15 12 9 18',bajar:'M6 9 12 15 18 9',
 puntos:'M5 12h.1 M12 12h.1 M19 12h.1',
 capas:'M2 7 12 2 22 7 12 12Z M2 12 12 17 22 12 M2 17 12 22 22 17',
 estrella:'M12 1 15.3 8 23 9 17.4 14.5 19 22 12 18.3 5 22 6.6 14.5 1 9 8.7 8Z',
 pausa:'M7 5V19 M17 5V19',audio:'M2 9H6L11 5V19L6 15H2Z M15 9Q18 12 15 15 M18 6Q24 12 18 18',
 subtitulos:'M2 5H22V19H2Z M6 12H8 M12 12H18 M6 15H13 M16 15H18',
 pantalla:'M3 9V4H9 M15 4H21V9 M3 15V20H9 M15 20H21V15'
}
const icon=k=>`<svg aria-hidden="true" viewBox="0 0 24 24"><path ${k==='play'?'fill="currentColor" stroke="none"':''} ${['puntos','pausa'].includes(k)?'stroke-width="3.6"':''} d="${paths[k]}"/></svg>`
const $=s=>document.querySelector(s)
const main=$('main'), dialog=$('dialog')
const nav=['Inicio','Directo','Eventos','Películas','Series','Mi lista']
const links=['inicio','directo','eventos','peliculas','series','lista']
const titles=['Separación','Dune: Parte dos','The Last of Us','Interstellar','Dark','Blade Runner 2049','Black Mirror','La llegada','Rick y Morty','Origen']
const series=[0,2,4,6,8], movies=[1,3,5,7,9]
const episodes=['Buenas noticias sobre el infierno','Medio bucle','A perpetuidad','El tú que eres','La barbarie de Óptica y Diseño','El escondite','Jazz desafiante','¿Qué hay para cenar?','Los que somos','Hola, Sra. Cobel','Adiós, Sra. Selvig','¿Quién está vivo?','El valle de la aflicción','El caballo de Troya','Atila','Chikhai Bardo','Dulce vitriolo','Después del trabajo','Cold Harbor']
const lengths=[57,53,56,46,43,40,49,46,40,48,46,53,50,46,48,50,37,44,75]
const versions=['Español de España · 4K','Español latino · Full HD','Inglés · Full HD']
const saved=new Set([2,5]), selections={}, ratings={}
let id=0,season=1,tab=0,episode=2
const route=()=>location.hash.slice(1)||'titulo-0'
const detail=i=>`#titulo-${i}`
const tool=(label,k,action)=>`<button aria-label="${label}" title="${label}" ${action}>${icon(k)}</button>`
$('header [data-panel]').innerHTML=icon('buscar')
function cards(ids,eps=false){
 return `<div class="cards">${ids.map(i=>{
  const tag=eps?'button':'a'
  return `<${tag} class="card" ${eps?`data-episode="${i}"`:`href="${detail(i)}"`}>
   <span class="frame"><img src="media/${eps?i:'a'+i}.webp" alt="">
   ${eps&&i===1?`<b aria-label="Visto">${icon('ok')}</b>`:eps&&i===2?'<em aria-label="45 % visto"></em>':''}</span>
   <span class="caption">${eps?`${i-(season===2?9:0)}. ${episodes[i-1]} <small>${lengths[i-1]} min</small>`:titles[i]}</span></${tag}>`
 }).join('')}</div>`
}
function render(){
 dialog.close()
 const hash=route(),isDetail=/^titulo-\d$/.test(hash)
 if(isDetail)id=Number(hash.at(-1))
 const show=series.includes(id), active=isDetail?show?4:3:Math.max(0,links.indexOf(hash))
 $('nav').innerHTML=nav.map((n,i)=>`<a href="#${links[i]}" ${active===i?'aria-current="page"':''}>${icon(n)}${n}</a>`).join('')
 document.title=(isDetail?titles[id]:nav[active])+' · WalacTV'
 if(!isDetail){
  if(active===1){live();return}
  const ids=[[0,1,2,3,4],[],[],movies,series,[...saved]][active]
  main.innerHTML=`<div class="page"><h1>${nav[active]}</h1>${active===0?'<h2>Seguir viendo</h2>':''}</div>`+
  (ids.length?cards(ids):`<div class="info">${active===2?'<h2>Sin eventos próximos</h2>':'<h2>Tu lista está vacía</h2>'}<p><a class="chosen" href="${active===2?'#directo':'#series'}">${active===2?'Ver canales':'Explorar series'}</a></p></div>`)
  return
 }
 const synopsis=[
 'En Lumon, Mark y su equipo separan quirúrgicamente los recuerdos del trabajo de los de su vida privada.',
 'Paul Atreides se une a Chani y a los fremen en busca de justicia para su familia. En el desierto de Arrakis deberá elegir entre el amor y el destino del universo.'
 ]
 main.innerHTML=`<section class="hero" style="--art:url(media/a${id}.webp)">
 <a class="back" href="#${links[active]}">${icon('volver')}${nav[active]}</a>
 <h1>${titles[id]}</h1>
 <div class="meta">${id<2?`<b>${icon('estrella')}${id?'8,5':'8,7'}</b><i></i>${id?'2024':'2022'}<i></i>${id?'2 h 46 min':'2 temporadas'}<i></i>${id?'Aventura':'Thriller'} `:show?'Serie':'Película'}</div>
 ${synopsis[id]?`<p class="synopsis">${synopsis[id]}</p>`:'<br>'}
 <div class="row"><button class="btn primary" data-episode="${id?0:2}">${icon('play')}${id?'Reproducir':'Continuar T1:E2'}</button>
 <button class="btn secondary" data-save aria-label="Mi lista"></button>
 <button class="circle" aria-label="Más opciones" title="Más opciones" data-panel="Más opciones">${icon('puntos')}</button></div>
 <button class="version" data-panel="Versiones"></button></section><section id="rail"></section>`
 update();rail()
}
function update(){
 const has=saved.has(id)
 $('[data-save]').innerHTML=icon(has?'ok':'sumar')+'Mi lista'
 $('[data-save]').setAttribute('aria-pressed',has)
 $('.version').innerHTML=icon('capas')+versions[selections[id]||0]+icon('bajar')
}
function rail(){
 const tabs=id===0?['Episodios','Similares','Detalles']:['Similares','Detalles']
 const eps=tabs[tab]==='Episodios',info=tabs[tab]==='Detalles'
 const options=eps?`<select aria-label="Temporada"><option value="1">Temporada 1</option><option value="2" ${season===2?'selected':''}>Temporada 2</option></select>`:''
 const list=eps?Array.from({length:season===1?9:10},(_,i)=>i+(season===1?1:10)):(series.includes(id)?series:movies).filter(i=>i!==id)
 $('#rail').innerHTML=`<div class="railbar"><div class="tabs">${tabs.map((t,i)=>`<button data-tab="${i}" aria-pressed="${i===tab}">${t}</button>`).join('')}</div>
 ${info?'':`<div class="tools">${options}${tool('Anteriores','menos','data-scroll="-1"')}${tool('Siguientes','mas','data-scroll="1"')}</div>`}</div>`+
 (info?`<div class="info"><b>Título original:</b> ${['Severance','Dune: Part Two'][id]||titles[id]}<br>${id<2?`<b>Reparto:</b> ${id?'Timothée Chalamet, Zendaya, Rebecca Ferguson':'Adam Scott, Britt Lower, Patricia Arquette'}`:''}</div>`:cards(list,eps))
 if(!info){
  const row=$('.cards')
  row.onscroll=()=>{
   $('[data-scroll="-1"]').disabled=row.scrollLeft<2
   $('[data-scroll="1"]').disabled=row.scrollLeft+row.clientWidth>=row.scrollWidth-2
  }
  if(row.scrollWidth<=row.clientWidth&&!eps)$('.tools').hidden=true
  row.onscroll()
  if(eps)$('select').onchange=e=>{season=+e.target.value;rail();$('select').focus()}
 }
}
const channels=['Canal Uno','Norte','Órbita','Arena']
const shows=['Noticias de la noche','Sin programación','Viaje al Ártico','Resumen de la jornada']
const favorites=new Set([0])
function live(only=false){
 main.innerHTML=`<section class="page"><h1>En directo</h1>
 <div class="tabs"><button data-live="all" aria-pressed="${!only}">Todos</button><button data-live="fav" aria-pressed="${only}">Favoritos</button></div>
 <div class="channels">${channels.map((name,i)=>only&&!favorites.has(i)?'':`<article>
 <button class="station" data-panel="${name}">${name}${icon('play')}</button>
 <div class="row"><strong>${shows[i]}</strong><button class="push" aria-label="Favorito: ${name}" aria-pressed="${favorites.has(i)}" data-fav="${i}">${icon(favorites.has(i)?'ok':'sumar')}</button></div>
 <small>${['21:30 El tiempo','Horario no disponible','22:00 Naturaleza','22:15 El debate'][i]}</small>
 <button data-panel="${name}">${icon('Eventos')}Ver programación</button></article>`).join('')||'<p>Añade canales con el botón +.</p>'}</div></section>`
}
function panel(name){
 const choices=(arr,current)=>arr.map((v,i)=>`<button data-choice="${i}" aria-pressed="${current===i}" class="${current===i?'chosen':''}">${v}${current===i?icon('ok'):''}</button>`).join('')
 const bodies={
  Versiones:choices(versions,selections[id]||0)+'<p>Al cambiar de versión conservarás tu posición.</p>',
  'Más opciones':choices(['Me gusta','No me interesa'],ratings[id])+`<button data-panel="Versiones">Cambiar versión</button>`,
  Buscar:'<input type="search" placeholder="Películas y series" aria-label="Buscar títulos"><div id="results"></div>',
  'Mi cuenta':'<p>Perfil de demostración</p><a href="#lista">Mi lista</a><button data-panel="Preferencias">Preferencias de reproducción</button>',
  Preferencias:'<p>Audio preferido: español<br>Subtítulos: desactivados</p>',
  'Audio y subtítulos':`<p>Audio: ${versions[selections[id]||0].split(' · ')[0]}</p><label>Subtítulos <select><option>Desactivados</option><option>Español</option></select></label>`
 }
 const channel=channels.indexOf(name)
 dialog.innerHTML=`<div class="row"><h2 id="heading">${name}</h2>${tool('Cerrar','salir','data-close')}</div>${bodies[name]||`<p>${shows[channel]}</p><p>Vista previa sin emisión.</p>`}`
 if(!dialog.open)dialog.showModal()
 if(name==='Buscar'){
  const input=$('input[type=search]')
  input.oninput=()=>$('#results').innerHTML=titles.map((t,i)=>t.toLowerCase().includes(input.value.toLowerCase())?`<a href="${detail(i)}">${t}</a>`:'').join('')||'<p>No hay coincidencias. Prueba otro título.</p>'
  input.oninput();input.focus()
 }
}
function player(n){
 episode=n
 const duration=(n?lengths[n-1]:166)*60
 main.innerHTML=`<section class="player" style="--art:url(media/${n?n:'a'+id}.webp)">
 <div class="row">${tool('Volver','volver','data-return')}<b>${titles[id]} ${n?' · '+episodes[n-1]:''}</b></div>
 <div class="row" style="margin-top:auto"><output></output><input aria-label="Posición" type="range" min="0" max="${duration}" value="${n===2?1431:0}"><output></output></div>
 <div class="row">${tool('Reproducir','play','data-toggle')}<button data-step="-10" aria-label="Retroceder diez segundos">−10</button><button data-step="10" aria-label="Avanzar diez segundos">+10</button>
 <span class="push"></span>${tool('Audio y subtítulos','subtitulos','data-panel="Audio y subtítulos"')}${tool('Versiones','capas','data-panel="Versiones"')}${tool('Pantalla completa','pantalla','data-full')}</div></section>`
 const range=$('input[type=range]'),format=t=>`${Math.floor(t/60)}:${String(t%60).padStart(2,'0')}`
 range.oninput=()=>{$('output').value=format(+range.value);$('output:last-child').value='−'+format(duration-range.value)}
 range.oninput();$('[data-return]').focus()
}
document.addEventListener('click',e=>{
 const b=e.target.closest('button')
 if(e.target.closest('a'))dialog.close()
 if(!b)return
 const d=b.dataset
 if(d.live)live(d.live==='fav')
 if(d.fav){
  const i=+d.fav
  favorites.has(i)?favorites.delete(i):favorites.add(i)
  live($('[data-live="fav"]').ariaPressed==='true')
  $(`[data-fav="${i}"]`)?.focus()
 }
 if(d.panel)panel(d.panel)
 if('close'in d)dialog.close()
 if('save'in d){saved.has(id)?saved.delete(id):saved.add(id);update()}
 if(d.tab){tab=+d.tab;rail();$(`[data-tab="${tab}"]`).focus()}
 if(d.scroll)$('.cards').scrollBy({left:+d.scroll*$('.card').getBoundingClientRect().width,behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'})
 if(d.choice){
  if($('#heading').textContent==='Versiones')selections[id]=+d.choice
  else ratings[id]=ratings[id]===+d.choice?null:+d.choice
  dialog.close();if($('.version'))update()
 }
 if(d.episode)player(+d.episode)
 if('return'in d){if(document.fullscreenElement)document.exitFullscreen();render();$(`[data-episode="${episode}"]`)?.focus()}
 if(d.step){const r=$('input[type=range]');r.value=+r.value+(+d.step);r.oninput()}
 if('toggle'in d){const start=b.ariaLabel==='Reproducir';b.innerHTML=icon(start?'pausa':'play');b.title=b.ariaLabel=start?'Pausar':'Reproducir'}
 if('full'in d)document.fullscreenElement?document.exitFullscreen():document.documentElement.requestFullscreen?.().catch(()=>{})
})
window.onhashchange=()=>{tab=0;season=1;render();scrollTo(0,0);main.focus()}
window.onresize=()=>$('.cards')?.onscroll?.()
render()
