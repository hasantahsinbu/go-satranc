let CACHE='go-satranc-fallback-v2';
let INSTALLED=false;
let PRECACHE=['/','/account','/account.html','/account.js','/analysis','/analysis.html','/analysis.js','/archive','/archive.html','/articles','/articles.html','/articles/new','/battle','/battle.html','/battle.js','/board/custom.js','/board/render.js','/charts.js','/coordinates','/coordinates.html','/coordinates.js','/core/api.js','/core/blindfold.js','/core/difficulty.js','/core/dom.js','/core/events.js','/core/notifier.js','/core/storage.js','/core/timers.js','/core/voice.js','/editor','/editor.html','/endgame','/endgame.html','/endgame.js','/explorer','/explorer.html','/favicon.ico','/icons/icon-192.svg','/icons/icon-512.svg','/index.html','/lan','/lan.html','/leaderboard','/leaderboard.html','/leagues','/leagues.html','/lessons','/lessons.html','/manifest.json','/opening-drill.js','/openings','/openings.html','/openings.js','/p10-lan.css','/p10-leagues.css','/p10-report.css','/p10-scanner.css','/p10-variant.css','/pages/account.js','/pages/analysis.js','/pages/archive.js','/pages/articles.js','/pages/battle.js','/pages/coordinates.js','/pages/editor.js','/pages/endgame.js','/pages/explorer.js','/pages/export.js','/pages/lan.js','/pages/leaderboard.js','/pages/leagues.js','/pages/lessons.js','/pages/openings.js','/pages/play.js','/pages/puzzle-studio.js','/pages/puzzles.js','/pages/report.js','/pages/scanner.js','/pages/settings.js','/pages/simul.js','/pages/studies.js','/pages/studio.js','/pages/tournaments.js','/pages/tv.js','/pages/variant-maker.js','/puzzle-studio','/puzzle-studio.html','/puzzles','/puzzles.html','/puzzles.json','/puzzles/create','/repertoire.js','/report','/report.html','/review.js','/scanner','/scanner.html','/settings','/settings.html','/shared-shell.js','/shared.css','/shared.js','/sharing.js','/simul','/simul.html','/simul.js','/studies','/studies.html','/studies.js','/studio','/studio.html','/study.js','/sw.js','/tactics.js','/tournaments','/tournaments.html','/tv','/tv.html','/tv.js','/variant-maker','/variant-maker.html'];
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
    CACHE=cacheName; PRECACHE=assets; INSTALLED=true;
    await self.skipWaiting();
  })());
});
self.addEventListener('activate',e=>{e.waitUntil(Promise.all([
  // Never prune while still on the legacy name: an interrupted update must
  // leave the last good offline cache in place.
  !INSTALLED || CACHE==='go-satranc-legacy' ? Promise.resolve() :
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
