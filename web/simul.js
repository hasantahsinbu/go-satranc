(function(){
  "use strict";
  const GS=window.GS; if(!GS) return;
  const $=GS.$||((id)=>document.getElementById(id));
  let simulId="", seatToken="", state=null, activeBoard="", legal=[], selected="", busy=false, es=null, timer=null;
  function setError(s){const e=$("simulError");if(e)e.textContent=s||"";}
  function persist(){try{localStorage.setItem("gs-simul",JSON.stringify({simulId,seatToken,activeBoard}));}catch(e){}}
  function restore(){try{const v=JSON.parse(localStorage.getItem("gs-simul")||"{}");simulId=v.simulId||"";seatToken=v.seatToken||"";activeBoard=v.activeBoard||"";}catch(e){}}
  function show(){const lobby=$("simulLobby"),game=$("simulGame");if(lobby)lobby.hidden=!!simulId;if(game)game.hidden=!simulId;}
  function setSession(id,token){simulId=id||"";seatToken=token||"";if($("simulCode"))$("simulCode").textContent=simulId;if($("simulInvite"))$("simulInvite").hidden=false;persist();show();}
  function boardById(id){return (state&&state.boards||[]).find(b=>b.boardId===id)||null;}
  function activeBoardObj(){if(!activeBoard&&state&&state.boards&&state.boards.length)activeBoard=state.boards[0].boardId;return boardById(activeBoard);}
  function renderGrid(){
    const grid=$("simulGrid"); if(!grid) return;
    grid.textContent="";
    const boards=(state&&state.boards)||[];
    boards.forEach(b=>{
      const card=document.createElement("button");
      card.type="button"; card.className="simul-card"+(b.boardId===activeBoard?" active":"")+(b.active?" host-turn":"");
      card.dataset.board=b.boardId;
      card.setAttribute("aria-label","Tahta "+(b.opponentName||"rakip")+(b.active?" · sıra sende":""));
      const title=document.createElement("span"); title.className="simul-card-title";
      title.textContent=(b.opponentName||"Rakip")+(b.active?" · SIRA":"");
      const mini=document.createElement("div"); mini.className="simul-mini"; mini.dataset.mini=b.boardId;
      card.append(title,mini);
      grid.appendChild(card);
      if(window.GSBoard){ try{ GSBoard.renderSquares(mini,GS.parseFENBoard(b.fen),{orientation:b.hostColor==="b"?"b":"w"},GS.makePieceEl);}catch(e){} }
    });
    const count=$("simulActiveCount"); if(count) count.textContent=(state&&state.activeCount||0)+" aktif tahta · rol: "+((state&&state.yourRole)||"—");
    const status=$("simulStatus"); if(status) status.textContent=(state&&state.status)||"Bekleniyor";
  }
  function renderMain(){
    const b=activeBoardObj(); const host=$("simulBoard"); if(!host) return;
    if(!b){host.textContent="";if($("simulBoardMeta"))$("simulBoardMeta").textContent="";return;}
    const flat=GS.parseFENBoard(b.fen);
    const mine=state&&state.yourRole==="host"?b.hostColor:(b.hostColor==="w"?"b":"w");
    const targets=selected?legal.filter(m=>m.from===selected).map(m=>m.to):[];
    try{ GSBoard.renderSquares(host,flat,{orientation:mine==="b"?"b":"w",selected:selected,targets:targets,lastMove:b.lastMove||null},GS.makePieceEl); }catch(e){}
    if(window.GSBoard.drawArrows) GSBoard.drawArrows($("simulOverlay"),[],mine==="b"?"b":"w");
    const meta=$("simulBoardMeta");
    if(meta) meta.textContent=(b.opponentName||"Rakip")+" · "+(b.active?"Sıra sende":(b.status==="finished"?"Bitti":"Rakip düşünüyor"))+" · "+(b.moveCount||0)+" hamle";
  }
  function render(){renderGrid();renderMain();}
  async function load(){
    if(!simulId) return;
    try{const d=await GS.api("/api/simul/state?simulId="+encodeURIComponent(simulId)+"&seatToken="+encodeURIComponent(seatToken));if(d&&d.ok){state=d;render();return true;}throw new Error("expired");}
    catch(e){simulId="";seatToken="";state=null;try{localStorage.removeItem("gs-simul");}catch(err){}if(es){es.close();es=null;}if(timer){clearInterval(timer);timer=null;}show();setError("Gösteri bulunamadı veya kapandı.");return false;}
  }
  function connect(){
    if(es||typeof EventSource==="undefined"||!simulId) return;
    es=new EventSource("/api/simul/events?simulId="+encodeURIComponent(simulId)+"&seatToken="+encodeURIComponent(seatToken));
    es.addEventListener("simul_state",e=>{try{const d=JSON.parse(e.data);if(d&&d.state){state=d.state;render();}}catch(err){}});
    es.addEventListener("tick",e=>{try{const d=JSON.parse(e.data);if(d&&d.state){state=d.state;render();}}catch(err){}});
    es.addEventListener("hello",e=>{try{const d=JSON.parse(e.data);if(d&&d.ok){state=d;render();}}catch(err){}});
    if(!timer) timer=setInterval(load,2500);
  }
  async function tap(sq){
    const b=activeBoardObj(); if(!b||busy||!state) return;
    if(b.status==="finished") return;
    if(!legal.length){
      try{const d=await GS.api("/api/analysis/move",{fen:b.fen,from:"",to:"",variant:state.variant||"standard"});legal=(d&&d.legalMoves)||[];}catch(e){legal=[];}
    }
    if(!selected){
      if(!legal.some(m=>m.from===sq)) return;
      selected=sq;renderMain();return;
    }
    if(sq===selected){selected="";renderMain();return;}
    const mv=legal.find(m=>m.from===selected&&m.to===sq);
    if(!mv){selected=legal.some(m=>m.from===sq)?sq:"";renderMain();return;}
    const promo=(mv.san||"").includes("=")?"q":"";
    busy=true;
    try{
      const d=await GS.api("/api/simul/move",{simulId,boardId:b.boardId,seatToken,from:selected,to:sq,promo});
      selected="";legal=[];
      if(d&&d.ok&&d.state){state=d.state;render();}
      else if(GS.toast) GS.toast((d&&d.error)||"Hamle uygulanamadı");
    }catch(e){if(GS.toast)GS.toast("Sunucuya ulaşılamadı");}
    finally{busy=false;}
  }
  function bind(){
    const create=$("simulCreateBtn");if(create)create.addEventListener("click",async()=>{
      setError("");
      try{const d=await GS.api("/api/simul/create",{hostName:($("simulHostName")||{}).value||"",boards:parseInt(($("simulBoards")||{}).value,10)||4,variant:($("simulVariant")||{}).value||"standard",baseSeconds:600,incrementSeconds:2});
        if(!d.ok){setError(d.error||"Oluşturulamadı");return;}setSession(d.simulId,d.hostToken);state=d.state;render();connect();
      }catch(e){setError("Sunucuya ulaşılamadı");}
    });
    const join=$("simulJoinBtn");if(join)join.addEventListener("click",async()=>{
      setError("");
      try{const d=await GS.api("/api/simul/join",{simulId:(($("simulJoinCode")||{}).value||"").trim(),name:($("simulJoinName")||{}).value||""});
        if(!d.ok){setError(d.error||"Katılınamadı");return;}setSession(d.simulId,d.seatToken);activeBoard=d.boardId||"";state=d.state;render();connect();
      }catch(e){setError("Sunucuya ulaşılamadı");}
    });
    const start=$("simulStartBtn");if(start)start.addEventListener("click",async()=>{
      try{const d=await GS.api("/api/simul/start",{battleId:simulId,seatToken});if(!d.ok)setError(d.error||"Başlatılamadı");else{state=d.state;render();connect();}}catch(e){setError("Başlatılamadı");}
    });
    const copy=$("simulCopyBtn");if(copy)copy.addEventListener("click",()=>{const url=location.origin+"/simul?simul="+encodeURIComponent(simulId);if(navigator.clipboard)navigator.clipboard.writeText(url).then(()=>GS.toast&&GS.toast("Bağlantı kopyalandı")).catch(()=>{});});
    const grid=$("simulGrid");if(grid)grid.addEventListener("click",e=>{const card=e.target.closest("[data-board]");if(!card)return;activeBoard=card.dataset.board;selected="";legal=[];persist();render();});
    const board=$("simulBoard");if(board)board.addEventListener("click",e=>{const cell=e.target.closest(".sq");if(cell&&cell.dataset.sq)tap(cell.dataset.sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası"));});
    if(board&&window.GSBoard&&window.GSBoard.enableKeyboard)window.GSBoard.enableKeyboard(board,sq=>tap(sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası")));
  }
  function cleanup(){
    if(es){ try{ es.close(); }catch(e){} es=null; }
    if(timer){ clearInterval(timer); timer=null; }
  }
  window.addEventListener("pagehide",cleanup);
  window.addEventListener("beforeunload",cleanup);
  window.GSSimul={init:function(){restore();bind();if(simulId){show();load().then(ok=>{if(ok)connect();});}},load};
  document.addEventListener("DOMContentLoaded",()=>window.GSSimul.init());
})();
