(function(){
  const core=window.GSCore=(window.GSCore||{});
  const bus=new EventTarget();
  core.events={
    on:(type,fn)=>bus.addEventListener(type,fn),
    off:(type,fn)=>bus.removeEventListener(type,fn),
    emit:(type,detail)=>bus.dispatchEvent(new CustomEvent(type,{detail:detail}))
  };
})();
