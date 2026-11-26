(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.play=function(){
    return GS.initPlayPage&&GS.initPlayPage();
  };
  if(page=== 'play' && typeof pages.play==='function') pages.play();
})();
