(function(){
  const core=window.GSCore=(window.GSCore||{});
  const bus=new EventTarget();
  core.events={
    on:(type,fn)=>bus.addEventListener(type,fn),
    off:(type,fn)=>bus.removeEventListener(type,fn),
    emit:(type,detail)=>bus.dispatchEvent(new CustomEvent(type,{detail:detail}))
  };
})();

(function(){
  // V30-39: cross-tab settings propagation. BroadcastChannel is the primary
  // path; storage events remain a bounded fallback for browsers that lack it.
  const core=window.GSCore=(window.GSCore||{});
  const bus=core.events||{on(){},emit(){}};
  const CHANNEL='go-satranc-settings';
  let channel=null;
  try{ if(typeof BroadcastChannel!=='undefined') channel=new BroadcastChannel(CHANNEL); }catch(e){}
  function publish(key,value){
    const msg={key:key,value:value,at:Date.now()};
    try{ bus.emit('settings:changed',msg); }catch(e){}
    try{ if(channel) channel.postMessage(msg); }catch(e){}
  }
  function subscribe(fn){
    if(channel) channel.onmessage=e=>{ if(e.data) fn(e.data); };
    try{
      window.addEventListener('storage',e=>{
        if(!e.key||!e.key.startsWith('satranc-')) return;
        fn({key:e.key,value:e.newValue,at:Date.now(),fromStorage:true});
      });
    }catch(e){}
  }
  core.events.publishSettings=publish;
  core.events.subscribeSettings=subscribe;
})();
