(function(){
  const pages=window.GSPages=(window.GSPages||{});
  pages.endgame=function(){ return !!window.GS; };
  if((document.body&&document.body.dataset.page)==='endgame') pages.endgame();
})();
