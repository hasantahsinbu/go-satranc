(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.puzzles=function(){
    return GS.initPuzzlesPage&&GS.initPuzzlesPage();
  };
  if(page=== 'puzzles' && typeof pages.puzzles==='function') pages.puzzles();
})();
