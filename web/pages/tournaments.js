(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.tournaments=function(){
    return GS.initTournamentsPage&&GS.initTournamentsPage();
  };
  if(page=== 'tournaments' && typeof pages.tournaments==='function') pages.tournaments();
})();
