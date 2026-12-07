(function(){
  const pages=window.GSPages=(window.GSPages||{});
  pages.battle=function(){ return true; };
  if((document.body&&document.body.dataset.page)==='battle') pages.battle();
})();
