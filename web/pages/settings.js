(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.settings=function(){
    return GS.initSettingsPage&&GS.initSettingsPage();
  };
  if(page=== 'settings' && typeof pages.settings==='function') pages.settings();
})();
