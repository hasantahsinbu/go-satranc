(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.analysis=function(){
    return window.LiveAnalysis&&window.LiveAnalysis.start&&window.LiveAnalysis.start();
  };
  if(page=== 'analysis' && typeof pages.analysis==='function') pages.analysis();
})();
