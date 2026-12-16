// MTG Officiated service worker: opens instantly from the phone's cache, keeps data fresh in the background,
// and works offline. Bump VERSION with every release; caches from older versions are deleted on activate.
const VERSION = 'v1.4.0';
const SHELL = `phylactory-shell-${VERSION}`; // the app itself
const DATA = `phylactory-data-${VERSION}`;   // rules, cards and lists; fresh per release so new code never reads old formats
const ART = 'phylactory-art';                // card images (never change for a given address)
const FONTS = 'phylactory-fonts';
const PACK = 'phylactory-pack';
const LIBS = 'phylactory-libs';             // the card scanner's reading engine (Tesseract), from jsDelivr             // the offline copy saved from Settings; kept across releases
const ART_MAX = 800;
const SHELL_FILES = ['./', 'index.html', 'manifest.webmanifest', 'icons/icon-192.png', 'icons/apple-touch-icon.png'];
const DATA_FILES = ['data/brackets.json', 'data/banned.json', 'data/rules.json', 'data/cards.json', 'data/upcoming.json'];

self.addEventListener('install', e => {
  e.waitUntil(Promise.all([
    caches.open(SHELL).then(c => c.addAll(SHELL_FILES)),
    caches.open(DATA).then(c => c.addAll(DATA_FILES)),
  ]).then(() => self.skipWaiting()));
});

self.addEventListener('activate', e => {
  const keep = new Set([SHELL, DATA, ART, FONTS, PACK, LIBS]);
  e.waitUntil(caches.keys()
    .then(keys => Promise.all(keys.filter(k => k.startsWith('phylactory-') && !keep.has(k)).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});

async function trim(cacheName, max) {
  const c = await caches.open(cacheName), keys = await c.keys();
  for (let i = 0; i < keys.length - max; i++) await c.delete(keys[i]);
}

// Network first, so a new version shows up right away; after `wait` ms, or offline, the cached copy is used.
async function networkFirst(req, cacheName, ignoreSearch = true, wait = 3000) {
  const c = await caches.open(cacheName);
  const net = fetch(req).then(res => { if (res.ok) c.put(req, res.clone()); return res; });
  try {
    const res = await Promise.race([net, new Promise(r => setTimeout(r, wait))]);
    if (res) return res;
  } catch (err) { /* offline: fall back to the cache below */ }
  const hit = await c.match(req, {ignoreSearch});
  return hit || net;
}

// Cached copy at once, refreshed in the background for next time. Data files also fall back to the offline copy,
// and a fresh download also refreshes the offline copy when there is one.
async function staleWhileRevalidate(e, req, cacheName) {
  const c = await caches.open(cacheName), pack = cacheName === DATA ? await caches.open(PACK) : null;
  const hit = (await c.match(req, {ignoreSearch: true})) || (pack && await pack.match(req, {ignoreSearch: true}));
  const net = fetch(req).then(async res => {
    if (res.ok) { c.put(req, res.clone()); if (pack && await pack.match(req, {ignoreSearch: true})) pack.put(req, res.clone()); }
    return res;
  });
  if (hit) { e.waitUntil(net.catch(() => {})); return hit; }
  return net;
}

// Cache first for files that never change at a given address (card art, font files).
async function cacheFirst(req, cacheName, max) {
  const c = await caches.open(cacheName), hit = await c.match(req);
  if (hit) return hit;
  const res = await fetch(req);
  if (res.ok || res.type === 'opaque') { await c.put(req, res.clone()); if (max) trim(cacheName, max); }
  return res;
}

self.addEventListener('fetch', e => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  const h = url.hostname;
  if (h === 'cards.scryfall.io' || h === 'svgs.scryfall.io') { e.respondWith(cacheFirst(req, ART, ART_MAX)); return; }
  if (h === 'cdn.jsdelivr.net') { e.respondWith(cacheFirst(req, LIBS)); return; } // versioned addresses, so they never change
  if (h === 'fonts.gstatic.com') { e.respondWith(cacheFirst(req, FONTS)); return; }
  if (h === 'fonts.googleapis.com') { e.respondWith(staleWhileRevalidate(e, req, FONTS)); return; }
  // Each Scryfall query is its own answer, so match the full address when offline.
  if (h === 'api.scryfall.com') { e.respondWith(networkFirst(req, DATA, false, 4000)); return; }
  if (url.origin !== location.origin) return;
  if (url.pathname.includes('/data/')) { e.respondWith(staleWhileRevalidate(e, req, DATA)); return; }
  e.respondWith(networkFirst(req, SHELL));
});

// Phone alerts sent by the helper on your PC (Settings → Alerts).
self.addEventListener('push', e => {
  let a = {};
  try { a = e.data ? e.data.json() : {}; } catch (err) { a = {title: 'MTG Officiated', body: e.data ? e.data.text() : ''}; }
  e.waitUntil(self.registration.showNotification(a.title || 'MTG Officiated', {body: a.body || '', tag: a.tag || undefined, data: {url: a.url || './'}, icon: 'icons/icon-192.png', badge: 'icons/icon-192.png'}));
});
self.addEventListener('notificationclick', e => {
  e.notification.close();
  const url = new URL((e.notification.data && e.notification.data.url) || './', self.registration.scope).href;
  e.waitUntil(clients.matchAll({type: 'window', includeUncontrolled: true}).then(list => {
    for (const c of list) if (c.url.startsWith(self.registration.scope)) { c.navigate(url).catch(() => {}); return c.focus(); }
    return clients.openWindow(url);
  }));
});
