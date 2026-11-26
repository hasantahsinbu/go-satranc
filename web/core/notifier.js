(function(){
  const core=window.GSCore=(window.GSCore||{});
  core.notify={
    toast:msg=>window.GS?window.GS.toast(msg):undefined,
    status:msg=>{const el=document.getElementById('statusPill');if(el)el.textContent=msg;}
  };
})();
