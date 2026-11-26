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
})();
