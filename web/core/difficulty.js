(function(){
  // Ten-step difficulty slider. One implementation serves both the lobby
  // selector and the in-game live-difficulty control. Pointer Events handle
  // mouse and touch identically; ARIA slider semantics and keyboard controls
  // are first-class alternatives. No interaction reloads the document.
  const core=window.GSCore=(window.GSCore||{});
  const NAMES=['','Çok Kolay','Kolay','Öğrenci','Orta-altı','Orta','Güçlü','İyi','Usta','İleri','Maksimum'];
  const $=(id)=>document.getElementById(id);

  function makeSlider(sliderId,trackId,thumbId,onCommit,onInput){
    const slider=$(sliderId), track=$(trackId), thumb=$(thumbId);
    if(!slider||!track||!thumb) return {set(){},sync(){}};
    let value=1, pointer=null, busy=false;
    for(let i=0;i<10;i++){
      const tick=document.createElement('span');
      tick.className='difficulty-tick';
      tick.setAttribute('aria-hidden','true');
      track.appendChild(tick);
    }
    const ticks=Array.from(track.children);
    function fromX(clientX){
      const r=slider.getBoundingClientRect();
      const ratio=(clientX-r.left)/Math.max(1,r.width);
      return Math.max(1,Math.min(10,Math.round(1+ratio*9)));
    }
    function paint(){
      slider.setAttribute('aria-valuenow',String(value));
      slider.setAttribute('aria-valuetext','Seviye '+value+' — '+NAMES[value]);
      thumb.style.left=((value-1)/9*100)+'%';
      ticks.forEach((tick,i)=>tick.classList.toggle('selected',i<value));
    }
    function set(next,notify){
      next=Math.max(1,Math.min(10,Math.round(next)));
      if(next===value) return;
      value=next;
      paint();
      if(notify) slider.dispatchEvent(new Event('input',{bubbles:true}));
      return true;
    }
    function commit(){
      if(!busy) slider.dispatchEvent(new Event('change',{bubbles:true}));
    }
    slider.addEventListener('input',()=>{ if(onInput) onInput(value); });
    slider.addEventListener('change',()=>onCommit(value));
    slider.addEventListener('pointerdown',(e)=>{
      if(busy || (e.pointerType==='mouse' && e.button!==0)) return;
      pointer=e.pointerId;
      try{ slider.setPointerCapture(e.pointerId); }catch(err){}
      set(fromX(e.clientX),true);
      e.preventDefault();
    });
    slider.addEventListener('pointermove',(e)=>{
      if(busy || e.pointerId!==pointer) return;
      set(fromX(e.clientX),true);
      e.preventDefault();
    });
    function release(e){
      if(e.pointerId!==pointer) return;
      pointer=null;
      try{ slider.releasePointerCapture(e.pointerId); }catch(err){}
      commit();
    }
    slider.addEventListener('pointerup',release);
    slider.addEventListener('pointercancel',release);
    slider.addEventListener('lostpointercapture',(e)=>{
      if(e.pointerId===pointer){ pointer=null; commit(); }
    });
    slider.addEventListener('keydown',(e)=>{
      if(busy) return;
      let next=null;
      if(e.key==='ArrowRight'||e.key==='ArrowUp') next=value+1;
      else if(e.key==='ArrowLeft'||e.key==='ArrowDown') next=value-1;
      else if(e.key==='Home') next=1;
      else if(e.key==='End') next=10;
      else if(e.key==='PageUp') next=value+3;
      else if(e.key==='PageDown') next=value-3;
      if(next===null) return;
      e.preventDefault();
      if(set(next,true)) commit();
    });
    paint();
    return {
      get value(){ return value; },
      set(next){ set(next); },
      setBusy(v){ busy=!!v; slider.setAttribute('aria-busy',busy?'true':'false'); },
      release
    };
  }

  // Lobby: synchronise the hidden select that all existing creators read.
  const lobbySelect=$('difficulty');
  const lobbyReadout=$('difficultyReadout');
  function updateLobby(value){
    if(lobbySelect) lobbySelect.value=String(value);
    if(lobbyReadout) lobbyReadout.textContent='Seviye '+value+' — '+NAMES[value];
  }
  const lobby=makeSlider('difficultySlider','difficultyTrack','difficultyThumb',updateLobby,updateLobby);
  if(lobbySelect){
    lobbySelect.value='5';
    lobby.set(5);
    if(lobbyReadout) lobbyReadout.textContent='Seviye 5 — '+NAMES[5];
  }

  // In game: PATCH the active AI game in place, with in-flight locking and
  // rollback on failure. The existing board, history and clocks stay intact.
  const wrap=$('liveDifficultyWrap');
  const liveReadout=$('liveDifficultyReadout');
  let committed=5;
  const live=makeSlider('liveDifficultySlider','liveDifficultyTrack','liveDifficultyThumb',async(value)=>{
    const gs=window.GS;
    const id=gs&&gs.APP&&gs.APP.game&&gs.APP.game.id;
    if(!id||!gs||!gs.mode||gs.mode!=='ai') return;
    if(live.value===committed) return;
    const previous=committed;
    live.setBusy(true);
    if(liveReadout){ liveReadout.textContent='Kaydediliyor…'; liveReadout.dataset.busy='true'; }
    try{
      const res=await gs.api('/api/game/'+encodeURIComponent(id)+'/difficulty',
        {difficulty:String(value)},{method:'PATCH'});
      if(!res||!res.ok) throw new Error((res&&res.error)||'Zorluk güncellenemedi');
      committed=value;
      if(lobbySelect) lobbySelect.value=String(value);
      if(liveReadout) liveReadout.textContent=res.name||('Seviye '+value);
      gs.toast('Zorluk: '+(res.name||value));
    }catch(err){
      live.set(previous);
      if(liveReadout) liveReadout.textContent='Seviye '+previous+' — '+NAMES[previous];
      gs.toast(err&&err.message?err.message:'Zorluk güncellenemedi');
    }finally{
      live.setBusy(false);
      if(liveReadout) delete liveReadout.dataset.busy;
    }
  },(value)=>{
    if(liveReadout) liveReadout.textContent='Seviye '+value+' — '+NAMES[value];
  });

  let lastVisible=false;
  function sync(){
    if(!wrap) return;
    const gs=window.GS;
    const id=gs&&gs.APP&&gs.APP.game&&gs.APP.game.id;
    const gameView=$('game');
    const visible=!!id&&!!gs&&gs.mode==='ai'&&!!gameView&&!gameView.hidden;
    wrap.hidden=!visible;
    if(visible&&!lastVisible&&lobbySelect){
      // A new AI game inherits the lobby's selected level.
      committed=Math.max(1,Math.min(10,parseInt(lobbySelect.value,10)||5));
      live.set(committed);
    }
    lastVisible=visible;
    if(visible&&liveReadout&&liveReadout.textContent.indexOf('Kaydediliyor')<0){
      liveReadout.textContent='Seviye '+committed+' — '+NAMES[committed];
    }
  }
  if(document.readyState==='loading') document.addEventListener('DOMContentLoaded',sync);
  else sync();
  core.difficulty={sync:sync,lobby:lobby,live:live,
    get committed(){return committed;}, set committed(v){committed=v;live.set(v);}};
  window.GSDifficulty=core.difficulty;
})();
