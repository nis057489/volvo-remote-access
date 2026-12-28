// The phone's half: asks the server, and shows the car, its trips, and the settings.
const $ = id => document.getElementById(id)
const L = window.L
// as the car is set; until it has said so, as the phone's language has it
const miles = () => car()?.miles ?? /^en-(US|GB)$/.test(navigator.language)
let state = null, page = 'car', chosen = Number(localStorage.getItem('car')) || 0, skew = 0
let map, tiles, marker, target, line, followed = '', placing = false, place = null

// el('p', { class: 'soft' }, 'text', child): what comes from the server is only ever text, never markup
function el(tag, attrs = {}, ...inside) {
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v)
    else if (v === true) e.setAttribute(k, '')
    else if (v !== false && v != null) e.setAttribute(k, v)
  }
  e.append(...inside.flat().filter(x => x != null && x !== false))
  return e
}

class Problem extends Error { constructor(text, status) { super(text); this.status = status } }

async function api(method, path, body) {
  let r, o
  try {
    r = await fetch('api/' + path, { method, headers: body ? { 'Content-Type': 'application/json' } : {}, body: body && JSON.stringify(body), signal: AbortSignal.timeout(15000) })
    o = await r.json()
  } catch { throw new Problem('The server does not answer. Is the VPN on?', 0) }
  if (r.status === 401) { signIn(); throw new Problem(o.error, 401) }
  if (!r.ok) throw new Problem(o.error || 'The server answered ' + r.status, r.status)
  return o
}

// runs what a button does, and says so if it does not work
const act = fn => async e => {
  const b = e.currentTarget
  b.disabled = true
  try { await fn(e) } catch (x) { if (x.status !== 401) alert(x.message) } finally { b.disabled = false }
}

const now = () => Date.now() / 1000 + skew
const clock = t => new Date(t * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
function day(t) {
  const d = new Date(t * 1000), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(d).setHours(0, 0, 0, 0)) / 864e5)
  return days === 0 ? 'today' : days === 1 ? 'yesterday' : d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short', year: days > 300 ? 'numeric' : undefined })
}
const when = t => day(t) + ', ' + clock(t)
function span(s) {
  s = Math.max(0, Math.round(s))
  return s < 60 ? s + ' s' : s < 3600 ? Math.round(s / 60) + ' min' : s < 86400 ? Math.floor(s / 3600) + ' h ' + Math.round(s % 3600 / 60) + ' min' : Math.floor(s / 86400) + (s < 172800 ? ' day' : ' days')
}
const ago = t => now() - t < 60 ? 'just now' : span(now() - t) + ' ago'
const far = m => miles() ? (m / 1609.344).toFixed(1) + ' mi' : (m / 1000).toFixed(1) + ' km'
const at = p => [p.lat / 1e6, p.lon / 1e6]
const car = () => state && (state.cars.find(c => c.id === chosen) || state.cars[0])

// ---- what the values are called

const n1 = v => String(Math.round(v * 10) / 10)
const kpa = v => Math.round(v) + ' kPa'
const FIELDS = {
  fuel: ['Fuel', v => n1(v) + ' l'], range: ['Range', v => Math.round(miles() ? v / 1.609344 : v) + (miles() ? ' mi' : ' km')], odometer: ['Odometer', v => Math.round(miles() ? v / 1.609344 : v).toLocaleString() + (miles() ? ' mi' : ' km')],
  outside: ['Outside', v => n1(v) + ' °C'], speed: ['Speed', v => n1(v) + ' km/h'], consumption: ['Consumption', v => n1(v) + ' l/100 km'],
  door_fl: ['Driver’s door'], door_fr: ['Front passenger’s door'], door_rl: ['Rear door, driver’s side'], door_rr: ['Rear door, passenger’s side'], tailgate: ['Tailgate'],
  window_fl: ['Driver’s window'], window_fr: ['Front passenger’s window'], window_rl: ['Rear window, driver’s side'], window_rr: ['Rear window, passenger’s side'], sunroof: ['Sunroof'],
  tyre_fl: ['Tyre, front, driver’s side', kpa], tyre_fr: ['Tyre, front, passenger’s side', kpa], tyre_rl: ['Tyre, rear, driver’s side', kpa], tyre_rr: ['Tyre, rear, passenger’s side', kpa],
}
const opens = k => /^(door|window)_/.test(k) || k === 'tailgate' || k === 'sunroof'
// four doors are one word, also when one of them is open
function closed(keys, open) {
  const out = []
  for (const [kind, name] of [['door_', 'doors'], ['tailgate', 'tailgate'], ['window_', 'windows'], ['sunroof', 'sunroof']]) {
    const own = keys.filter(k => k.startsWith(kind))
    const others = open.filter(k => k.startsWith(kind)).length
    out.push(...(own.length === 4 ? [name] : own.length > 1 && own.length + others === 4 ? ['the other ' + name] : own.map(k => FIELDS[k][0].toLowerCase())))
  }
  return out.join(', ')
}

// ---- signing in

function signIn() { $('app').hidden = true; $('login').hidden = false; $('password').focus() }

$('login').addEventListener('submit', async e => {
  e.preventDefault()
  $('login-error').textContent = ''
  try {
    await api('POST', 'login', { password: $('password').value })
    $('password').value = ''
    await refresh()
    go('car')
  } catch (x) { $('login-error').textContent = x.message }
})

// ---- the car

async function refresh() {
  try {
    state = await api('GET', 'cars')
    skew = state.now - Date.now() / 1000
    $('offline').hidden = true
  } catch (x) {
    if (x.status !== 401 && !$('app').hidden) { $('offline').textContent = x.message; $('offline').hidden = false }
    throw x
  }
  $('login').hidden = true; $('app').hidden = false
  if (page === 'car') showCar()
}

function startMap() {
  if (map) return
  map = L.map('map', { zoomControl: false }).setView([20, 0], 2)
  tiles = L.tileLayer(state.tiles, { maxZoom: 19, attribution: state.credit }).addTo(map)
  map.attributionControl.setPrefix('Leaflet')
  map.on('click', e => { if (placing) { place = e.latlng; showCar() } })
}
const pin = kind => L.divIcon({ className: '', html: `<div class="${kind}"></div>`, iconSize: [22, 22], iconAnchor: kind === 'there' ? [11, 24] : [11, 11] })

function showCar() {
  startMap()
  const c = car(), sheet = $('sheet')
  if (!c) {
    sheet.replaceChildren(el('h2', {}, 'No car yet'), el('p', { class: 'soft' }, 'Install the app in the car, then connect the two.'), el('button', { class: 'main', onclick: () => go('more') }, 'Add a car'))
    return
  }
  if (c.pos) {
    if (!marker) marker = L.marker([0, 0], { icon: pin('here'), alt: 'The car' }).addTo(map)
    marker.setLatLng(at(c.pos))
    const key = c.id + ':' + c.pos.lat + ':' + c.pos.lon
    if (!placing && !line && followed !== key) { map.setView(at(c.pos), Math.max(map.getZoom(), 16)); followed = key }
  } else if (marker) { marker.remove(); marker = null }
  const goal = placing ? place : c.dest && L.latLng(at(c.dest))
  if (goal) { if (!target) target = L.marker(goal, { icon: pin('there'), alt: 'Destination' }).addTo(map); target.setLatLng(goal) }
  else if (target) { target.remove(); target = null }
  if (placing) { if (!sheet.querySelector('#place-name')) sheet.replaceChildren(...placeForm(c)); sheet.querySelector('button.main').disabled = !place; return }

  const shown = Object.keys(FIELDS).filter(k => c.values[k])
  const open = shown.filter(k => opens(k) && c.values[k].v !== 0)
  const plain = shown.filter(k => !opens(k))
  sheet.replaceChildren(...[
    state.cars.length > 1
      ? el('select', { 'aria-label': 'Car', onchange: e => { chosen = Number(e.target.value); localStorage.setItem('car', chosen); clearLine(); showCar() } }, state.cars.map(x => el('option', { value: x.id, selected: x.id === c.id }, x.name)))
      : el('h2', {}, c.name),
    el('div', {},
      el('p', {}, !c.pos ? 'No position yet' : c.moving ? 'Under way since ' + clock(c.since) : 'Parked since ' + when(c.since)),
      el('p', { class: 'soft' }, c.seen ? 'Last heard from ' + ago(c.seen) + (now() - c.seen > 180 ? '. What is shown is from then.' : '') : 'The car has not reported yet')),
    open.length > 0 && el('p', { class: 'error' }, 'Open, as last reported ' + ago(Math.max(...open.map(k => c.values[k].t))) + ': ' + open.map(k => FIELDS[k][0].toLowerCase()).join(', ')),
    shown.some(k => opens(k) && !open.includes(k)) && el('p', { class: 'good' }, 'Closed when last reported: ' + closed(shown.filter(k => opens(k) && !open.includes(k)), open)),
    plain.length > 0 && el('dl', { class: 'values' }, plain.map(k => el('div', {}, el('dt', {}, FIELDS[k][0]), el('dd', {}, FIELDS[k][1](c.values[k].v))))),
    c.dest && el('div', { class: 'card' }, el('p', {}, 'Waiting for the car: ', el('b', {}, c.dest.name)), el('p', { class: 'soft' }, 'It appears on the car’s screen when the car is next online.'),
      el('button', { onclick: act(async () => { await api('DELETE', `cars/${c.id}/dest`); await refresh() }) }, 'Cancel it')),
    !c.dest && c.told && el('p', { class: 'soft' }, `${c.told.name}: ${c.told.state === 'started' ? 'navigation asked for in the car' : 'dismissed in the car'}, ${when(c.told.t)}`),
    line && el('button', { onclick: () => { clearLine(); followed = ''; showCar() } }, 'Hide the trip'),
    el('div', { class: 'row' },
      c.pos && el('a', { class: 'button', target: '_blank', rel: 'noreferrer', href: walk(c.pos) }, 'Walk to it'),
      el('button', { onclick: () => { placing = true; place = null; clearLine(); showCar() } }, 'Send destination')),
  ].filter(Boolean))
}

function walk(p) {
  const to = at(p).join(',')
  return /iPhone|iPad|Mac/.test(navigator.userAgent) ? 'https://maps.apple.com/?dirflg=w&daddr=' + to : 'https://www.google.com/maps/dir/?api=1&travelmode=walking&destination=' + to
}

function placeForm(c) {
  return [el('h2', {}, 'Send a destination'), el('p', { class: 'soft' }, 'Tap the place on the map.'),
    el('div', {}, el('label', { for: 'place-name' }, 'Name'), el('input', { id: 'place-name', maxlength: 40, placeholder: 'Place on the map' })),
    el('div', { class: 'row' },
      el('button', { onclick: () => { placing = false; place = null; showCar() } }, 'Cancel'),
      el('button', { class: 'main', disabled: true, onclick: act(async () => {
        const p = place.wrap()
        await api('POST', `cars/${c.id}/dest`, { name: $('place-name').value, lat: Math.round(p.lat * 1e6), lon: Math.round(p.lng * 1e6) })
        placing = false; place = null
        await refresh()
      }) }, 'Send'))]
}

function clearLine() { if (line) { line.remove(); line = null } }

// ---- trips

async function showTrips() {
  const box = $('page-trips'), c = car()
  if (!c) { box.replaceChildren(el('h1', {}, 'Trips'), el('p', { class: 'soft' }, 'Add a car first.')); return }
  const list = el('div', { class: 'card' })
  box.replaceChildren(el('h1', {}, 'Trips'), list)
  let last = ''
  const more = async before => {
    const o = await api('GET', `cars/${c.id}/trips` + (before ? '?before=' + before : ''))
    for (const t of o.trips) {
      if (day(t.from.t) !== last) list.append(el('h3', {}, (last = day(t.from.t)).replace(/^./, x => x.toUpperCase())))
      list.append(el('button', { class: 'trip', onclick: act(() => showTrip(c, t)) },
        el('span', {}, el('b', {}, clock(t.from.t) + ' – ' + (t.open ? 'now' : clock(t.to.t))), el('span', { class: 'soft' }, span(t.to.t - t.from.t))), el('span', {}, far(t.metres))))
    }
    if (!o.trips.length && !o.older) list.append(el('p', { class: 'soft' }, last ? 'That is all.' : 'No trips yet. They appear here once the car has been driven with the app open.'))
    if (o.older) box.append(el('button', { onclick: act(async e => { const b = e.currentTarget; await more(o.from - 1); b.remove() }) }, 'Older ones'))
  }
  await more()
}

async function showTrip(c, t) {
  const o = await api('GET', `cars/${c.id}/track?from=${t.from.t}&to=${t.to.t}`)
  go('car')
  clearLine()
  line = L.polyline([at(t.from), ...o.points.map(at)], { color: '#d1481f', weight: 5 }).addTo(map)
  map.fitBounds(line.getBounds(), { padding: [30, 30] })
  showCar()
}

// ---- settings

let pairTimer = 0

function showMore() {
  clearInterval(pairTimer)
  const c = car()
  const add = el('div', { class: 'card' })
  const start = () => add.replaceChildren(el('h2', {}, 'Add a car'), el('p', { class: 'soft' }, 'It gives you a code to type into the app in the car.'),
    el('div', {}, el('label', { for: 'car-name' }, 'Name of the car'), el('input', { id: 'car-name', maxlength: 40, value: 'My Volvo' })),
    el('button', { class: 'main', onclick: act(() => pair(add, start)) }, 'Show a code'))
  start()
  $('page-more').replaceChildren(...[el('h1', {}, 'Settings'),
    c && el('div', { class: 'card' }, el('h2', {}, c.name), el('p', { class: 'soft' }, 'App in the car: ' + (c.app || 'not heard from yet')),
      el('button', { onclick: act(() => showValues(c)) }, 'Values from the car'), el('button', { onclick: act(() => showRuns(c)) }, 'How long it stays online'),
      el('button', { onclick: act(async () => { const n = prompt('Name of the car', c.name); if (n) { await api('POST', `cars/${c.id}/name`, { name: n }); await refresh(); showMore() } }) }, 'Rename'),
      el('button', { class: 'danger', onclick: act(async () => { if (confirm(`Remove ${c.name} with all its trips? This cannot be undone.`)) { await api('DELETE', 'cars/' + c.id); followed = ''; await refresh(); showMore() } }) }, 'Remove')),
    add,
    el('button', { onclick: act(async () => { await api('POST', 'logout'); signIn() }) }, 'Sign out'),
    el('p', { class: 'soft' }, `Volvo Remote Access ${state.version}, unofficial and not affiliated with Volvo. It cannot lock, unlock or start the car, and it cannot call for help.`)].filter(Boolean))
}

async function pair(box, start) {
  const o = await api('POST', 'pair', { name: $('car-name').value })
  const left = el('p', { class: 'soft', role: 'status' })
  box.replaceChildren(el('h2', {}, 'Code for the car'), el('p', { class: 'code' }, o.code), el('p', {}, 'In the car: open the VPN app and wait until it is connected. Then open Volvo Remote Access, tap Connect to my server, and type this server’s address and the code.'), left)
  const look = async () => {
    left.textContent = 'Good for ' + span(o.until - now())
    try {
      const s = await api('GET', 'pair')
      if (s.paired) { clearInterval(pairTimer); chosen = s.paired; localStorage.setItem('car', chosen); await refresh(); go('car') }
      else if (!s.waiting) { clearInterval(pairTimer); start() }
    } catch { /* the next look may work */ }
  }
  clearInterval(pairTimer)
  pairTimer = setInterval(look, 3000)
  look()
}

function sub(title, ...inside) { $('page-more').replaceChildren(el('button', { onclick: showMore }, '← Settings'), el('h1', {}, title), ...inside); $('page-more').scrollTop = 0 }

async function showRuns(c) {
  const o = await api('GET', `cars/${c.id}/runs`)
  sub('How long it stays online', el('p', { class: 'soft' }, 'The app in the car notes once a minute that it is still running, also while it is offline. “After parking” tells how long it went on when the car had stopped: that is how long the car can still be reached, if it has a connection.'),
    el('div', { class: 'card' }, o.runs.length ? el('table', {}, el('thead', {}, el('tr', {}, el('th', {}, 'Started'), el('th', {}, 'Ran for'), el('th', {}, 'After parking'))),
      el('tbody', {}, o.runs.map(r => el('tr', {}, el('td', {}, when(r.first)), el('td', {}, span(r.last - r.first) + (r.quiet > 90 ? ', screen stopped for ' + span(r.quiet) : '')), el('td', {}, r.parked ? span(r.last - r.parked) : '–'))))) : el('p', {}, 'Nothing yet.')))
}

// finding out which of the car's nameless values is which
const TYPES = { u8: '1 byte', i8: '1 byte, with sign', u16: '2 bytes', i16: '2 bytes, with sign', u32: '4 bytes', i32: '4 bytes, with sign', f32: '4 bytes, decimal number' }
const BLOCKS = { live: 'Live values', more: 'Doors, windows, sunroof, climate', settings: 'Settings, fuel use, tyres' }

async function showValues(c) {
  let o = await api('GET', `cars/${c.id}/raw`)
  const seen = {}, picked = { block: '', at: 0, type: 'u8', scale: 1, plus: 0, key: 'fuel' }
  const read = el('div', { class: 'card' }), showNow = () => {
    const v = (state.cars.find(x => x.id === c.id) || c).values, keys = Object.keys(FIELDS).filter(k => v[k])
    read.replaceChildren(...[keys.length ? el('table', {}, el('tbody', {}, keys.map(k => el('tr', {}, el('td', {}, FIELDS[k][0]), el('td', { class: opens(k) && v[k].v !== 0 && 'error' }, opens(k) ? v[k].v !== 0 ? 'Open' : 'Closed' : FIELDS[k][1](v[k].v)))))) : el('p', { class: 'soft' }, 'Nothing that can be read yet.'),
      keys.length > 0 && el('p', { class: 'soft' }, 'As last reported ' + ago(Math.max(...keys.map(k => v[k].t))))].filter(Boolean))
  }
  const known = el('div', { class: 'card' }), blocks = el('div'), detail = el('div', { class: 'card', hidden: true })

  const save = async fields => { await api('POST', `cars/${c.id}/fields`, { fields }); o.fields = fields; showKnown(); await refresh(); showNow() }
  const showKnown = () => known.replaceChildren(el('h3', {}, 'Identified by you'), ...(o.fields.length ? o.fields.map(f => el('div', { class: 'row' }, el('span', {}, `${FIELDS[f.key][0]}: ${f.block} ${f.at}, ${TYPES[f.type]}`),
    el('button', { 'aria-label': 'Forget ' + FIELDS[f.key][0], onclick: act(() => save(o.fields.filter(x => x !== f))) }, 'Forget'))) : [el('p', { class: 'soft' }, 'None yet.')]))
  const showBlocks = () => blocks.replaceChildren(...o.blocks.map(b => {
    const bytes = b.hex.match(/../g).map(x => parseInt(x, 16)), old = seen[b.name] || bytes.map(() => ({}))
    seen[b.name] = bytes.map((v, i) => ({ v, changed: old[i].changed || (old[i].v !== undefined && old[i].v !== v) }))
    return el('div', { class: 'card' }, el('h3', {}, BLOCKS[b.name]), el('p', { class: 'soft' }, 'From ' + when(b.t)),
      el('div', { class: 'bytes' }, seen[b.name].map((x, i) => el('button', { class: x.changed && 'changed', 'aria-pressed': String(picked.block === b.name && picked.at === i), onclick: act(async () => { picked.block = b.name; picked.at = i; showBlocks(); await showDetail(); detail.scrollIntoView({ behavior: 'smooth' }) }) }, String(x.v), el('small', {}, String(i))))))
  }))
  const showDetail = async () => {
    const table = el('div'), field = (id, label, input) => { input.id = id; return el('div', {}, el('label', { for: id }, label), input) }
    const history = async () => {
      const h = await api('GET', `cars/${c.id}/raw/history?block=${picked.block}&at=${picked.at}&type=${picked.type}&scale=${picked.scale}&plus=${picked.plus}`)
      table.replaceChildren(el('table', {}, el('thead', {}, el('tr', {}, el('th', {}, 'Changed'), el('th', {}, 'to'))), el('tbody', {}, h.changes.slice(-60).reverse().map(x => el('tr', {}, el('td', {}, day(x.t) + ', ' + new Date(x.t * 1000).toLocaleTimeString()), el('td', {}, n1(x.v)))))))
    }
    const change = fn => async e => { fn(e.target.value); try { await history() } catch (x) { table.replaceChildren(el('p', { class: 'error' }, x.message)) } }
    const num = fn => change(v => { const n = Number(v.replace(',', '.')); if (Number.isFinite(n)) fn(n) })
    detail.hidden = false
    detail.replaceChildren(el('h3', {}, `Value ${picked.at} of ${picked.block}`),
      field('v-type', 'Read as', el('select', { onchange: change(v => { picked.type = v }) }, Object.entries(TYPES).map(([k, v]) => el('option', { value: k, selected: k === picked.type }, v)))),
      el('div', { class: 'two' }, field('v-scale', 'Times', el('input', { inputmode: 'decimal', value: picked.scale, onchange: num(n => { picked.scale = n || 1 }) })), field('v-plus', 'Plus', el('input', { value: picked.plus, onchange: num(n => { picked.plus = n }) }))),
      field('v-key', 'This is', el('select', { onchange: e => { picked.key = e.target.value } }, Object.entries(FIELDS).map(([k, v]) => el('option', { value: k, selected: k === picked.key }, v[0])))),
      el('p', { class: 'soft' }, 'Doors: 0 has to mean closed. If 1 is closed, use times −1, plus 1. Fuel in litres, range and odometer in km, outside in °C.'),
      el('button', { class: 'main', onclick: act(() => save([...o.fields.filter(f => f.key !== picked.key), { key: picked.key, block: picked.block, at: picked.at, type: picked.type, scale: picked.scale, plus: picked.plus }])) }, 'Save'),
      el('h3', {}, 'The last seven days'), table)
    await history()
  }
  sub('Values from the car', read, el('details', {}, el('summary', {}, 'Raw numbers, for finding out more'),
    el('p', { class: 'soft' }, 'This is what the car sends. What is listed above is already read. To find something else, change it in the parked car and see which number changes: it gets a green edge. Tap it to say what it is; that goes before the server’s own reading. Old reports are then read again as well.'), known, blocks, detail))
  showNow(); showKnown(); showBlocks()
  if (!o.blocks.length) blocks.replaceChildren(el('p', {}, 'The car has not sent any yet.'))
  const timer = setInterval(async () => {
    if (!blocks.isConnected) { clearInterval(timer); return }
    if (document.hidden) return
    try { const f = o.fields; o = await api('GET', `cars/${c.id}/raw`); o.fields = f; showNow(); if (o.blocks.length) showBlocks() } catch { /* the next look may work */ }
  }, 5000)
}

// ---- getting about

function go(to) {
  page = to
  clearInterval(pairTimer)
  for (const p of ['car', 'trips', 'more']) $('page-' + p).hidden = p !== to
  for (const b of document.querySelectorAll('nav button')) b.dataset.page === to ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current')
  if (to === 'car') { showCar(); map.invalidateSize() }
  if (to === 'trips') showTrips().catch(x => { if (x.status !== 401) $('page-trips').append(el('p', { class: 'error' }, x.message)) })
  if (to === 'more') showMore()
}
for (const b of document.querySelectorAll('nav button')) b.addEventListener('click', () => go(b.dataset.page))
setInterval(() => { if (!document.hidden && !$('app').hidden) refresh().catch(() => {}) }, 10000)
document.addEventListener('visibilitychange', () => { if (!document.hidden && !$('app').hidden) refresh().catch(() => {}) })
async function begin() {
  try { await refresh(); go('car') } catch (x) {
    if (x.status === 401) return
    $('login').hidden = false; $('login-error').textContent = x.message
    setTimeout(() => { if ($('app').hidden) { $('login').hidden = true; begin() } }, 5000)
  }
}
begin()
