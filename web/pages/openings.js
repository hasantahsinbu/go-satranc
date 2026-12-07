(function(){
  const pages=window.GSPages=(window.GSPages||{});
  pages.openings=function(){ return true; };
  if((document.body&&document.body.dataset.page)==='openings') pages.openings();
})();
