(function(){
  "use strict";
  const GS=window.GS; if(!GS) return;
  const $=GS.$||((id)=>document.getElementById(id));
  let drills=[], drill=null, fen="", moves=[], legal=[], selected="", startedAt=0, tick=null, busy=false, done=false;
  function pick(){ if(!drills.length) return null; return drills[Math.floor(Math.random()*drills.length)]; }
  function setText(id,t){const el=$(id);if(el)el.textContent=t||"";}
  function renderPips(prefix,total){
    const host=$("drillPips"); if(!host) return; host.textContent="";
    for(let i=0;i<total;i++){ const s=document.createElement("span"); s.className="drill-pip"+(i<prefix?" done":""); host.appendChild(s); }
  }
  function renderTimer(){
    const remain=Math.max(0,30-Math.floor((Date.now()-startedAt)/1000));
    setText("drillTimer","0:"+String(remain).padStart(2,"0"));
    if(remain<=0&&drill&&!done) finish(false);
  }
  function startTimer(){clearInterval(tick);startedAt=Date.now();renderTimer();tick=setInterval(renderTimer,1000);}
  function orientation(){return drill&&drill.side==="black"?"b":"w";}
  function renderBoard(){
    const host=$("drillBoard"); if(!host||!fen) return;
    const flat=GS.parseFENBoard(fen);
    const targets=selected?legal.filter(m=>m.from===selected).map(m=>m.to):[];
    try{GSBoard.renderSquares(host,flat,{orientation:orientation(),selected:selected,targets:targets,lastMove:null},GS.makePieceEl);}catch(e){}
    if(window.GSBoard.drawArrows)GSBoard.drawArrows($("drillOverlay"),[],orientation());
    if(window.GSOpenings&&window.GSOpenings.lookup) window.GSOpenings.lookup(fen);
  }
  function showDrill(d){
    drill=d; fen=d.startFen||"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
    moves=[];legal=[];selected="";done=false;
    setText("drillTitle",(d.eco?d.eco+" · ":"")+(d.name||"Açılış")+" · "+(d.side==="black"?"Siyah":"Beyaz"));
    setText("drillIdeaText",d.anaFikir||"—"); setText("drillTarget",d.target||"");
    setText("drillStatus","Hazır · ilk hamleyi oyna"); setText("drillHint","");
    setText("drillStars","☆☆☆");
    renderPips(0,10); renderBoard(); startTimer(); autoOpponent();
  }
  async function legalFor(position){
    try{const d=await GS.api("/api/analysis/move",{fen:position,from:"",to:"",variant:"standard"});return (d&&d.legalMoves)||[];}catch(e){return [];}
  }
  async function applyMove(uci){
    const from=uci.slice(0,2),to=uci.slice(2,4),promo=uci.length>4?uci[4]:"";
    try{const d=await GS.api("/api/analysis/move",{fen,from,to,promo,variant:"standard"});if(!d||!d.ok)return false;fen=d.fen;return true;}catch(e){return false;}
  }
  async function verify(){
    try{
      const d=await GS.api("/api/openings/drills/verify",{id:drill.id,moves,elapsedMs:Date.now()-startedAt});
      if(!d||!d.ok)return null;
      renderPips(d.correctPrefix||0,10);
      if(d.completed){ finish(true,d); return d; }
      setText("drillStatus",(d.elapsedMs/1000).toFixed(1)+" sn · "+(d.nextExpected?"sıradaki: "+d.nextExpected:"devam"));
      if(d.message) setText("drillHint",d.message);
      return d;
    }catch(e){return null;}
  }
  async function finish(completed,d){
    clearInterval(tick);
    done=true;
    const stars=completed?(d&&d.stars)||3:0;
    setText("drillStars",stars>=3?"★★★":stars===2?"★★☆":stars===1?"★☆☆":"☆☆☆");
    if(completed){ setText("drillStatus","Tamamlandı · "+(d.stars>=3?"30 saniye içinde":d.stars===2?"süre doldu":"kısmi")); if(GS.toast)GS.toast("İlk 5 hamle tamamlandı"); }
    else { setText("drillStatus","Süre doldu · tekrar dene"); }
  }
  async function autoOpponent(){
    if(!drill||busy||done)return;
    const d=await verify();
    const toMove=(fen.split(" ")[1]||"w");
    if(!d||!d.nextExpected||toMove===orientation())return;
    const next=d.nextExpected;
    busy=true;
    try{
      if(await applyMove(next)){ moves.push(next); await verify(); renderBoard(); }
    }finally{ busy=false; }
    if(!done) setTimeout(autoOpponent,220);
  }
  async function tap(sq){
    if(!drill||!fen||busy) return;
    if(done){ if(GS.toast)GS.toast("Süre doldu · Yeni Ders ile tekrar dene"); return; }
    const turn=(fen.split(" ")[1]||"w");
    if(turn!==orientation()){ return; }
    if(!legal.length){ legal=await legalFor(fen); }
    if(!selected){
      if(!legal.some(m=>m.from===sq))return;
      selected=sq;renderBoard();return;
    }
    if(sq===selected){selected="";renderBoard();return;}
    const mv=legal.find(m=>m.from===selected&&m.to===sq);
    if(!mv){selected=legal.some(m=>m.from===sq)?sq:"";renderBoard();return;}
    const promo=(mv.san||"").includes("=")?"q":"";
    const uci=selected+sq+promo;
    selected="";legal=[];
    const candidate=moves.concat(uci);
    let check=null;
    try{ check=await GS.api("/api/openings/drills/verify",{id:drill.id,moves:candidate,elapsedMs:Date.now()-startedAt}); }catch(e){}
    if(!check||!check.ok){ if(GS.toast)GS.toast("Doğrulanamadı"); return; }
    if(check.correctPrefix!==candidate.length){
      setText("drillHint","Beklenen: "+(check.expectedSan||"başka bir hamle"));
      renderBoard(); return;
    }
    if(!(await applyMove(uci))){ if(GS.toast)GS.toast("Hamle uygulanamadı"); return; }
    moves.push(uci); renderPips(check.correctPrefix||0,10); renderBoard();
    if(check.completed){ await finish(true,check); renderBoard(); return; }
    setText("drillStatus",((Date.now()-startedAt)/1000).toFixed(1)+" sn · sıradaki: "+(check.nextExpected||"devam"));
    autoOpponent();
  }
  function bind(){
    const neu=$("drillNewBtn");if(neu)neu.addEventListener("click",()=>{const d=pick();if(d)showDrill(d);});
    const side=$("drillSide");if(side)side.addEventListener("change",load);
    const board=$("drillBoard");if(board)board.addEventListener("click",e=>{const cell=e.target.closest(".sq");if(cell&&cell.dataset.sq)tap(cell.dataset.sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası"));});
    if(board&&window.GSBoard&&window.GSBoard.enableKeyboard)window.GSBoard.enableKeyboard(board,sq=>tap(sq).catch(err=>GS.toast&&GS.toast((err&&err.message)||"Hamle hatası")));
    if(board&&window.GSBoard&&window.GSBoard.enableDragDrop){
      const idxOf=sq=>(sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8;
      window.GSBoard.enableDragDrop(board,{
        canDrag:sq=>{
          if(!drill||!fen||done||busy) return false;
          const turn=(fen.split(" ")[1]||"w");
          if(turn!==orientation()) return false;
          const pc=(GS.parseFENBoard(fen)||[])[idxOf(sq)]||0;
          return turn==="w"?pc>0:pc<0;
        },
        makeGhost:sq=>{
          const pc=(GS.parseFENBoard(fen)||[])[idxOf(sq)]||0;
          return pc&&GS.makePieceEl?GS.makePieceEl(pc):null;
        },
        onDragStart:from=>{
          selected=from;
          legalFor(fen).then(list=>{ legal=list; renderBoard(); }).catch(()=>{});
        },
        onDrop:(from,to)=>{
          selected=from;
          return tap(to);
        },
        onCancel:()=>{ selected=""; renderBoard(); }
      });
    }
  }
  async function load(){
    const side=($("drillSide")||{}).value||"";
    try{
      const d=await GS.api("/api/openings/drills?side="+encodeURIComponent(side));
      drills=(d&&d.drills)||[];
      if(!drills.length){setText("drillStatus","Ders bulunamadı");return;}
      showDrill(drills[Math.floor(Math.random()*drills.length)]);
    }catch(e){setText("drillStatus","Dersler yüklenemedi · çevrimiçi olunca yeniden dene");setText("drillTitle","Çevrimdışı");}
  }
  window.GSOpeningDrill={init:function(){bind();load();},load};
  document.addEventListener("DOMContentLoaded",()=>window.GSOpeningDrill.init());
})();
