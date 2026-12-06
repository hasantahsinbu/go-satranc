(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.account=function(){
    if(window.GSAccount&&!window.GSAccount.ready&&GS.initAccountPage) GS.initAccountPage();
    if(window.GSAccount&&GS.setAccountState) GS.setAccountState(window.GSAccount.user(),window.GSAccount.ratings());
    if(window.GSCharts) window.GSCharts.load();
    return !!window.GSAccount;
  };
  if(page==='account'&&typeof pages.account==='function') pages.account();
})();
