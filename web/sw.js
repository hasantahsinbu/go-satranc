const CACHE='go-satranc-v11';
const PRECACHE=['/','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/shared.css','/shared.js','/analysis.js','/puzzles.js','/editor.js','/settings.js','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{self.skipWaiting();e.waitUntil(caches.open(CACHE).then(c=>Promise.allSettled(PRECACHE.map(u=>c.add(u)))).then(()=>undefined).catch(()=>{}));});
self.addEventListener('activate',e=>{e.waitUntil(Promise.all([
  caches.keys().then(keys=>Promise.all(keys.filter(k=>k.startsWith('go-satranc-')&&k!==CACHE).map(k=>caches.delete(k)))),
  self.clients.claim()
]));});
self.addEventListener('fetch',e=>{
  if(e.request.method!=='GET')return;
  const url=new URL(e.request.url);
  if(url.origin!==self.location.origin||url.pathname.startsWith('/api/'))return;
  if(e.request.mode==='navigate'){
    const key=url.pathname;
    e.respondWith(fetch(e.request).then(resp=>{
      const copy=resp.clone();caches.open(CACHE).then(c=>c.put(key,copy)).catch(()=>{});return resp;
    }).catch(()=>caches.match(key).then(hit=>hit||Response.error())));
    return;
  }
  e.respondWith(caches.match(e.request).then(hit=>hit||fetch(e.request).then(resp=>{
    const copy=resp.clone();caches.open(CACHE).then(c=>c.put(e.request,copy)).catch(()=>{});return resp;
  }).catch(()=>hit)));
});
