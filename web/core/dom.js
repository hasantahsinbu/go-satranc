(function(){
  const core=window.GSCore=(window.GSCore||{});
  const SAN_TR={K:'Ş',Q:'V',R:'K',B:'F',N:'A'};
  function formatSanTR(san){
    return String(san==null?'':san).replace(/[KQRBN]/g,ch=>SAN_TR[ch]);
  }
  core.dom={
    $:id=>document.getElementById(id),
    on:(id,type,fn,opts)=>{const el=document.getElementById(id);if(el)el.addEventListener(type,fn,opts);return el;},
    qs:(selector,root)=>(root||document).querySelector(selector),
    qsa:(selector,root)=>Array.from((root||document).querySelectorAll(selector)),
    formatSanTR:formatSanTR
  };
  core.formatSanTR=formatSanTR;
})();
