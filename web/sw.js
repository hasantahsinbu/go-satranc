let CACHE='go-satranc-legacy';
let PRECACHE=['/','/favicon.ico','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/account','/endgame','/lessons','/explorer','/leaderboard','/studio','/articles','/articles/new','/tv','/tv.html','/coordinates','/coordinates.html','/studies','/studies.html','/variant-maker','/variant-maker.html','/lan','/lan.html','/leagues','/leagues.html','/scanner','/scanner.html','/report','/report.html','/puzzle-studio','/puzzle-studio.html','/puzzles/create','/shared.css','/shared.js','/shared-shell.js','/review.js','/openings.js','/charts.js','/sharing.js','/analysis.js','/endgame.js','/account.js','/core/dom.js','/core/blindfold.js','/board/render.js','/tv.js','/coordinates.js','/studies.js','/pages/tv.js','/pages/coordinates.js','/pages/studies.js','/pages/variant-maker.js','/pages/lan.js','/pages/leagues.js','/pages/puzzle-studio.js','/pages/scanner.js','/pages/report.js','/board/custom.js','/core/voice.js','/p10-variant.css','/p10-lan.css','/p10-report.css','/p10-scanner.css','/p10-leagues.css','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{
  e.waitUntil((async()=>{
    let cacheName=CACHE, assets=PRECACHE.slice();
    try{
      const r=await fetch('/assets-manifest.json',{cache:'no-store'});
      if(r.ok){
        const m=await r.json();
        if(m.hash) cacheName='go-satranc-'+m.hash;
        if(Array.isArray(m.assets)&&m.assets.length) assets=m.assets;
      }
    }catch(err){}
    const c=await caches.open(cacheName);
    // Activate only a complete offline snapshot. HTTP errors, opaque responses,
    // network failures and cache-write failures all reject installation, while
    // the previous cache name and its valid contents remain untouched.
    await Promise.all(assets.map(async u=>{
      const r=await fetch(u,{cache:'no-store'});
      if(!r||!r.ok||r.type!=='basic') throw new Error('precache asset failed: '+u);
      await c.put(u,r.clone());
    }));
    CACHE=cacheName; PRECACHE=assets;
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
