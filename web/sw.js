const CACHE='go-satranc-v14';
const PRECACHE=['/','/analysis','/puzzles','/tournaments','/editor','/archive','/settings','/shared.css','/shared.js','/analysis.js','/puzzles.js','/editor.js','/settings.js','/manifest.json','/sw.js','/puzzles.json'];
self.addEventListener('install',e=>{
  self.skipWaiting();
  e.waitUntil(caches.open(CACHE).then(c=>Promise.allSettled(PRECACHE.map(async u=>{
    const r=await fetch(u,{cache:'no-store'});
    if(r&&r.ok&&r.type==='basic') await c.put(u,r.clone());
  }))).then(()=>undefined).catch(()=>{}));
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
