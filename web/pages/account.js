(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.account=function(){
    if(window.GSAccount&&GS.initAccountPage) GS.initAccountPage();
    return !!window.GSAccount;
  };
  if(page==='account'&&typeof pages.account==='function') pages.account();
})();
