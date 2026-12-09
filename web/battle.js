(function(){
  "use strict";
  const GS=window.GS; if(!GS) return;
  const $=GS.$||((id)=>document.getElementById(id));
  let battleId="", seatToken="", state=null, legal=[], selected="", busy=false, es=null, timer=null;

  function api(path,body){return GS.api(path,body);}
  function setError(msg){const e=$("battleError"); if(e) e.textContent=msg||"";}
  function showGame(){const lobby=$("battleLobby"), game=$("battleGame"); if(lobby) lobby.hidden=!!battleId; if(game) game.hidden=!battleId;}
  function setSession(id,token){
    battleId=id||""; seatToken=token||"";
    if(battleId){ try{ localStorage.setItem("gs-battle",JSON.stringify({battleId,seatToken})); }catch(e){} }
    showGame();
  }
  function restore(){ try{ const raw=localStorage.getItem("gs-battle"); if(!raw) return; const v=JSON.parse(raw); if(v&&v.battleId) {battleId=v.battleId;seatToken=v.seatToken||"";} }catch(e){} }
  function colorName(c){return c==="w"?"Beyaz":"Siyah";}
  function sideAtTop(){return "b";}
  function renderBoard(){
    const host=$("battleBoard"); if(!host||!state||!state.puzzle) return;
    const fen=state.puzzle.fen; const flat=GS.parseFENBoard(fen);
    const turn=(fen.split(" ")[1]||"w");
    window.GSBoard.renderSquares(host,flat,{orientation:"w",selected:selected,targets:selected?legal.filter(m=>m.from===selected).map(m=>m.to):[],lastMove:null},GS.makePieceEl);
    if(window.GSBoard.drawArrows) window.GSBoard.drawArrows($("battleOverlay"),[],"w");
    const meta=$("battlePuzzleMeta");
    if(meta) meta.textContent=(state.puzzle.theme||"taktik")+" · "+state.puzzle.rating+" · sıra "+(turn==="w"?"Beyaz":"Siyah")+" · bulmaca "+(Math.min((state.you&&state.you.index||0)+1,state.sequenceLen||0))+"/"+(state.sequenceLen||0);
    const status=$("battleStatus"); if(status) status.textContent=state.status==="playing"?"Oynanıyor":state.status==="finished"?"Bitti":"Bekleniyor";
  }
  function renderScores(){
    if(!state) return;
    const h=state.host||{}, g=state.guest||{}, you=state.you||{}, opp=state.opponent||{};
    if($("battleHostName")) $("battleHostName").textContent=h.name||"Ev Sahibi";
    if($("battleGuestName")) $("battleGuestName").textContent=g.name||"Rakip";
    if($("battleHostScore")) $("battleHostScore").textContent=h.score||0;
    if($("battleGuestScore")) $("battleGuestScore").textContent=g.score||0;
    if($("battleHostStreak")) $("battleHostStreak").textContent="Seri "+(h.streak||0)+" · Hata "+(h.strikes||0);
    if($("battleGuestStreak")) $("battleGuestStreak").textContent="Seri "+(g.streak||0)+" · Hata "+(g.strikes||0);
    const remain=Math.max(0,Math.ceil((state.remainingMs||0)/1000));
    if($("battleRemaining")) $("battleRemaining").textContent=Math.floor(remain/60)+":"+String(remain%60).padStart(2,"0");
    const max=Math.max(1,(you.score||0),(opp.score||0));
    const bar=$("battleYouBar"); if(bar) bar.style.width=Math.round(((you.score||0)/max)*100)+"%";
    if(state.status==="finished"){
      const sum=$("battleSummary"); if(sum){ sum.hidden=false; sum.textContent=(state.summary||"Maç bitti")+" · "+(state.winner==="draw"?"Berabere":state.winner==="host"?(h.name||"Ev Sahibi")+" kazandı":(g.name||"Rakip")+" kazandı"); }
    }
  }
  function render(){renderScores();renderBoard();}
  async function loadState(){
    if(!battleId) return;
    try{
      const d=await api("/api/battle/state?battleId="+encodeURIComponent(battleId)+"&seatToken="+encodeURIComponent(seatToken));
      if(d&&d.ok){ state=d; render(); return true; }
      throw new Error("expired");
    }catch(e){
      battleId=""; seatToken=""; state=null; try{localStorage.removeItem("gs-battle");}catch(err){}
      if(es){es.close();es=null;} if(timer){clearInterval(timer);timer=null;}
      showGame(); setError("Düello bulunamadı veya süresi doldu. Yeni bir düello oluştur."); return false;
    }
  }
  async function start(){
    try{ const d=await api("/api/battle/start",{battleId,seatToken}); if(!d.ok) setError(d.error||"Başlatılamadı"); else {state=d.state;render();connect();} }catch(e){setError("Başlatılamadı");}
  }
  function connect(){
    if(es||typeof EventSource==="undefined"||!battleId) return;
    es=new EventSource("/api/battle/events?battleId="+encodeURIComponent(battleId)+"&seatToken="+encodeURIComponent(seatToken));
    es.addEventListener("battle_state",e=>{try{const d=JSON.parse(e.data);if(d&&d.state){state=d.state;render();}}catch(err){}});
    es.addEventListener("tick",e=>{try{const d=JSON.parse(e.data);if(d&&d.state){state=d.state;render();}}catch(err){}});
    es.addEventListener("hello",e=>{try{const d=JSON.parse(e.data);if(d&&d.ok){state=d;render();}}catch(err){}});
    es.onerror=()=>{};
    if(!timer) timer=setInterval(()=>{ if(state&&state.status==="playing") loadState(); },2500);
  }
  async function tap(sq){
    if(!state||!state.puzzle||state.status!=="playing"||busy) return;
    if(!legal.length){
      try{
        const d=await api("/api/analysis/move",{fen:state.puzzle.fen,from:"",to:"",variant:"standard"});
        legal=(d&&d.legalMoves)||[];
      }catch(e){ legal=[]; }
    }
    if(!selected){
      if(!legal.some(m=>m.from===sq)) return;
      selected=sq; renderBoard(); return;
    }
    if(sq===selected){selected="";renderBoard();return;}
    const mv=legal.find(m=>m.from===selected&&m.to===sq);
    if(!mv){ selected=legal.some(m=>m.from===sq)?sq:""; renderBoard(); return; }
    const promo=(mv.san||"").includes("=")?("q"):"";
    busy=true;
    try{
      const d=await api("/api/battle/answer",{battleId,seatToken,puzzleId:state.puzzle.id,fen:state.puzzle.fen,from:selected,to:sq,promo});
      selected="";legal=[];
      if(d&&d.ok){
        if(d.state){state=d.state;render();}
        if(!d.correct&&window.GS.toast) GS.toast("Yanlış · "+((d.strikes||0)>0?"seri sıfırlandı":"tekrar dene"));
        else loadState();
      }else if(window.GS.toast) GS.toast((d&&d.error)||"Cevap gönderilemedi");
    }catch(e){ if(GS.toast) GS.toast("Cevap gönderilemedi"); }
    finally{busy=false;}
  }
  function bind(){
    const create=$("battleCreateBtn"); if(create) create.addEventListener("click",async()=>{
      setError("");
      try{ const d=await api("/api/battle/create",{durationSec:180}); if(!d.ok){setError(d.error||"Oluşturulamadı");return;} setSession(d.battleId,d.seatToken); if($("battleCode"))$("battleCode").textContent=d.battleId; if($("battleInvite"))$("battleInvite").hidden=false; state=d.state;render();connect(); }
      catch(e){setError("Sunucuya ulaşılamadı");}
    });
    const join=$("battleJoinBtn"); if(join) join.addEventListener("click",async()=>{
      const code=($("battleJoinCode")||{}).value||""; const name=($("battleJoinName")||{}).value||"";
      setError("");
      try{ const d=await api("/api/battle/join",{battleId:code.trim(),name}); if(!d.ok){setError(d.error||"Katılınamadı");return;} setSession(d.battleId,d.seatToken); state=d.state;render();connect(); }
      catch(e){setError("Sunucuya ulaşılamadı");}
    });
    const startBtn=$("battleStartBtn"); if(startBtn) startBtn.addEventListener("click",start);
    const copy=$("battleCopyBtn"); if(copy) copy.addEventListener("click",()=>{ const url=location.origin+"/battle?battle="+encodeURIComponent(battleId); if(navigator.clipboard) navigator.clipboard.writeText(url).then(()=>GS.toast&&GS.toast("Bağlantı kopyalandı")).catch(()=>{}); });
    const board=$("battleBoard"); if(board) board.addEventListener("click",e=>{const cell=e.target.closest(".sq");if(cell&&cell.dataset.sq)tap(cell.dataset.sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası"));});
    if(board&&window.GSBoard&&window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(board,sq=>tap(sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası")));
  }
  function cleanup(){
    if(es){ try{ es.close(); }catch(e){} es=null; }
    if(timer){ clearInterval(timer); timer=null; }
  }
  window.addEventListener("pagehide",cleanup);
  window.addEventListener("beforeunload",cleanup);
  window.GSBattle={init:function(){restore();bind();if(battleId){showGame();loadState().then(ok=>{if(ok)connect();});}},loadState};
  document.addEventListener("DOMContentLoaded",()=>window.GSBattle.init());
})();
