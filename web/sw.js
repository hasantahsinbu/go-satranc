let CACHE='go-satranc-legacy';
let PRECACHE=['/','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/account','/endgame','/shared.css','/shared.js','/analysis.js','/puzzles.js','/editor.js','/settings.js','/endgame.js','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{
  e.waitUntil((async()=>{
    try{
      const r=await fetch('/assets-manifest.json',{cache:'no-store'});
      if(r.ok){
        const m=await r.json();
        if(m.hash) CACHE='go-satranc-'+m.hash;
        if(Array.isArray(m.assets)&&m.assets.length) PRECACHE=m.assets;
      }
    }catch(err){}
    const c=await caches.open(CACHE);
    await Promise.allSettled(PRECACHE.map(async u=>{
      const r=await fetch(u,{cache:'no-store'});
      if(r&&r.ok&&r.type==='basic') await c.put(u,r.clone());
    }));
    await self.skipWaiting();
  })());
});
self.addEventListener('activate',e=>{e.waitUntil(Promise.all([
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
  e.respondWith(caches.match(e.request).then(hit=>{
    const network=fetch(e.request).then(resp=>{
      caches.open(CACHE).then(c=>safePut(c,e.request.url,resp)); return resp;
    }).catch(()=>hit);
    return hit||network;
  }));
});
