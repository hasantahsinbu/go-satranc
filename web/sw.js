let CACHE='go-satranc-legacy';
let PRECACHE=['/','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/account','/endgame','/lessons','/explorer','/leaderboard','/studio','/articles','/articles/new','/shared.css','/shared.js','/shared-shell.js','/analysis.js','/endgame.js','/account.js','/core/dom.js','/board/render.js','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{
  e.waitUntil((async()=>{
    let cacheName=CACHE, assets=PRECACHE.slice(), manifestOk=false;
    try{
      const r=await fetch('/assets-manifest.json',{cache:'no-store'});
      if(r.ok){
        const m=await r.json();
        if(m.hash) cacheName='go-satranc-'+m.hash;
        if(Array.isArray(m.assets)&&m.assets.length) assets=m.assets;
        manifestOk=true;
      }
    }catch(err){}
    const c=await caches.open(cacheName);
    const results=await Promise.allSettled(assets.map(async u=>{
      const r=await fetch(u,{cache:'no-store'});
      if(r&&r.ok&&r.type==='basic') await c.put(u,r.clone());
    }));
    // Only commit the new cache name once the precache actually succeeded.
    // A failed update must never delete a previously valid offline cache.
    if(manifestOk||results.some(r=>r.status==='fulfilled')){
      CACHE=cacheName; PRECACHE=assets;
    }
    await self.skipWaiting();
  })());
});
self.addEventListener('activate',e=>{e.waitUntil(Promise.all([
  // Never prune while still on the legacy name: an interrupted update must
  // leave the last good offline cache in place.
  CACHE==='go-satranc-legacy' ? Promise.resolve() :
    caches.keys().then(keys=>Promise.all(keys.filter(k=>k.startsWith('go-satranc-')&&k!==CACHE).map(k=>caches.delete(k)))),
  self.clients.claim()
]));});
function safePut(c,key,resp){
  if(resp&&resp.ok&&resp.type==='basic') c.put(key,resp.clone()).catch(()=>{});
}
self.addEventListener('fetch',e=>{
  if(e.request.method!=='GET')return;
  const url=new URL(e.request.url);
  if(url.origin!==self.location.origin||url.pathname.startsWith('/api/'))return;
  if(e.request.mode==='navigate'){
    const key=url.pathname;
    e.respondWith(fetch(e.request).then(resp=>{
      caches.open(CACHE).then(c=>safePut(c,key,resp)); return resp;
    }).catch(()=>caches.match(key,{ignoreSearch:true}).then(hit=>hit||Response.error())));
    return;
  }
  e.respondWith(fetch(e.request).then(resp=>{
    caches.open(CACHE).then(c=>safePut(c,e.request.url,resp));
    return resp;
  }).catch(()=>caches.match(e.request)));
});
