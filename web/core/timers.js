(function(){
  const timers=window.GSTimers=(window.GSTimers||{});
  const descriptors=new Map();
  const active=new Map();
  let currentPage=document.body&&document.body.dataset.page||'play';
  function start(name){
    const d=descriptors.get(name);
    if(!d||active.has(name)) return;
    const id=setInterval(()=>{
      if(d.pages&&d.pages.indexOf(currentPage)<0) return;
      if(d.predicate&&!d.predicate()) return;
      d.fn();
    },d.interval);
    active.set(name,id);
  }
  function stop(name){
    if(!active.has(name)) return;
    clearInterval(active.get(name)); active.delete(name);
  }
  timers.add=(name,fn,interval,pages,predicate)=>{
    stop(name);
    descriptors.set(name,{fn:fn,interval:interval,pages:pages||[],predicate:predicate});
    start(name);
  };
  timers.remove=(name)=>{stop(name);descriptors.delete(name);};
  timers.clear=(name)=>stop(name);
  timers.clearAll=()=>{for(const name of Array.from(active.keys())) stop(name);};
  timers.configure=(page)=>{
    currentPage=page||'play';
    timers.clearAll();
    for(const [name,d] of descriptors){
      if(!d.pages||d.pages.indexOf(currentPage)>=0) start(name);
    }
  };
  timers.active=()=>Array.from(active.keys());
})();
