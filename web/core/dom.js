(function(){
  const core=window.GSCore=(window.GSCore||{});
  core.dom={
    $:id=>document.getElementById(id),
    on:(id,type,fn,opts)=>{const el=document.getElementById(id);if(el)el.addEventListener(type,fn,opts);return el;},
    qs:(selector,root)=>(root||document).querySelector(selector),
    qsa:(selector,root)=>Array.from((root||document).querySelectorAll(selector))
  };
})();
