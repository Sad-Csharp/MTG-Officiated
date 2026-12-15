// The Phylactory service worker: offline app shell, cached card data and card images.
// Bump VERSION with every release; old caches are deleted on activate so nothing is left behind.
const VERSION = 'v0.9.4';
const SHELL = `phylactory-shell-${VERSION}`;
const DATA = 'phylactory-data';
const ART = 'phylactory-art';
const ART_MAX = 800;
const PRECACHE = ['./', 'index.html', 'manifest.webmanifest', 'icons/icon-192.png', 'icons/apple-touch-icon.png',
  'data/brackets.json', 'data/rules.json', 'data/cards.json', 'data/upcoming.json'];

self.addEventListener('install', e => {
  e.waitUntil(caches.open(SHELL).then(c => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', e => {
  const keep = new Set([SHELL, DATA, ART]);
  e.waitUntil(caches.keys()
    .then(keys => Promise.all(keys.filter(k => k.startsWith('phylactory-') && !keep.has(k)).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});

async function trim(cacheName, max) {
  const c = await caches.open(cacheName), keys = await c.keys();
  for (let i = 0; i < keys.length - max; i++) await c.delete(keys[i]);
}

// Network first, so weekly data refreshes and new versions show up; cache when offline.
async function networkFirst(req, cacheName, ignoreSearch = true) {
  const c = await caches.open(cacheName);
  try {
    const res = await fetch(req);
    if (res.ok) c.put(req, res.clone());
    return res;
  } catch (err) {
    const hit = await c.match(req, {ignoreSearch});
    if (hit) return hit;
    throw err;
  }
}

// Cache first for card art: images never change for a given URL.
async function cacheFirst(req, cacheName) {
  const c = await caches.open(cacheName), hit = await c.match(req);
  if (hit) return hit;
  const res = await fetch(req);
  if (res.ok || res.type === 'opaque') { await c.put(req, res.clone()); trim(cacheName, ART_MAX); }
  return res;
}

self.addEventListener('fetch', e => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.hostname === 'cards.scryfall.io' || url.hostname === 'svgs.scryfall.io') { e.respondWith(cacheFirst(req, ART)); return; }
  // Each Scryfall query is its own answer, so match the full URL when offline.
  if (url.hostname === 'api.scryfall.com') { e.respondWith(networkFirst(req, DATA, false)); return; }
  if (url.origin !== location.origin) return;
  if (url.pathname.includes('/data/c/')) { e.respondWith(networkFirst(req, DATA)); return; }
  e.respondWith(networkFirst(req, SHELL));
});
