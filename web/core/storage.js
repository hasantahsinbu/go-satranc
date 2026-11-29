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
})();
