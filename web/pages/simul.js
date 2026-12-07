(function(){
  const pages=window.GSPages=(window.GSPages||{});
  pages.simul=function(){ return true; };
  if((document.body&&document.body.dataset.page)==='simul') pages.simul();
})();
