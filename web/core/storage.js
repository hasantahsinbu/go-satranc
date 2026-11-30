(function(){
  const core=window.GSCore=(window.GSCore||{});
  const gs=()=>window.GS||{};
  core.storage={
    open:()=>gs().openThemeDB?gs().openThemeDB():Promise.resolve(null),
    get:(store,key)=>gs().dbGet?gs().dbGet(store,key):Promise.resolve(undefined),
    set:(store,key,value)=>gs().dbSet?gs().dbSet(store,key,value):Promise.resolve(),
    del:(store,key)=>gs().dbDelete?gs().dbDelete(store,key):Promise.resolve(),
    localGet:key=>gs().safeStorageGet?gs().safeStorageGet(key):null,
    localSet:(key,value)=>gs().safeStorageSet&&gs().safeStorageSet(key,value)
  };
  // Repertoires are authoritative on the server; IndexedDB is only a read
  // cache for offline display. Never write back to the server from here.
  const repKey=id=>'repertoire:'+(id||'');
  core.storage.repertoire={
    key:repKey,
    getCached:id=>core.storage.get('games',repKey(id)),
    setCached:(id,rep)=>core.storage.set('games',repKey(id),rep),
    clearCached:id=>core.storage.del('games',repKey(id)),
    sync:async()=>{
      const api=gs().api;
      if(!api) return [];
      try{
        const d=await api('/api/repertoire');
        const list=(d&&d.repertoires)||[];
        for(const rep of list) await core.storage.setCached(rep.id,rep);
        return list;
      }catch(e){ return []; }
    }
  };
  // Shared studies are cached for offline reading. Write operations always go
  // to the server; the cache never grants edit access.
  core.storage.study={
    key:token=>'study:'+(token||''),
    cacheShared:(token,view)=>core.storage.set('games','study:'+(token||''),view),
    cachedShared:token=>core.storage.get('games','study:'+(token||''))
  };


  // V30-32: social data uses a server-authoritative / cache-read policy.
  // Cache keys are always scoped by the authenticated user id, so switching
  // accounts in one tab never exposes a previous account's private profile.
  core.storage.social=(()=>{
    const prefix=()=>'social:'+((window.__gsUserId)||'guest')+':';
    const key=name=>prefix()+name;
    const scope=user=>{ window.__gsUserId=user||'guest'; };
    const getCached=name=>core.storage.get('games',key(name));
    const setCached=(name,value)=>core.storage.set('games',key(name),value);
    const clearCached=async()=>{
      const db=await core.storage.open();
      if(!db) return;
      try{
        const tx=db.transaction('games','readwrite');
        const store=tx.objectStore('games');
        const req=store.getAllKeys();
        req.onsuccess=()=>{
          (req.result||[]).forEach(k=>{
            if(String(k).startsWith(prefix())) store.delete(k);
          });
        };
      }catch(e){}
    };
    const sync=async()=>{
      const api=gs().api;
      if(!api) return null;
      try{
        const d=await api('/api/leaderboard');
        await setCached('leaderboard',d||{});
        return d;
      }catch(e){ return null; }
    };
    return {key,scope,getCached,setCached,clearCached,sync};
  })();
})();
