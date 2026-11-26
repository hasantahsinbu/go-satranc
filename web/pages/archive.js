(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.archive=function(){
    return GS.initArchivePage&&GS.initArchivePage();
  };
  if(page=== 'archive' && typeof pages.archive==='function') pages.archive();
})();
