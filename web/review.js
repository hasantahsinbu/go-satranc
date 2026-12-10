(function(){
  "use strict";
  const GS=window.GS;
  if(!GS) return;
  const $=GS.$||((id)=>document.getElementById(id));
  const NS="http://www.w3.org/2000/svg";
  const mistakeLabels=new Set(["Inaccuracy ?!","Mistake ?","Blunder ??"]);
  const classTr=c=>(GS.classificationLabelTr?GS.classificationLabelTr(c||""):c)||"";
  let review=null, identity="", generation=0, pollTimer=null, controller=null;
  let graphPoints=[], drill=null, drillGeneration=0;
  const retryBoard=$("retryBoard");
  if(retryBoard) retryBoard.addEventListener("click",event=>{
    const cell=event.target&&event.target.closest?event.target.closest("[data-sq]"):null;
    if(cell&&retryBoard.contains(cell)) attemptSquare(cell.dataset.sq);
  });
  if(retryBoard&&window.GSBoard&&window.GSBoard.enableDragDrop){
    window.GSBoard.enableDragDrop(retryBoard,{
      canDrag:()=>true,
      onDrop:(from,to)=>attemptSquare(to)
    });
  }

  function gameIdentity(){
    const online=GS.mode==="online";
    const id=online?GS.APP.session.roomId:GS.APP.game.id;
    return (online?"room:":"game:")+(id||"");
  }
  function gameID(){ return GS.mode==="online"?GS.APP.session.roomId:GS.APP.game.id; }
  function reviewPath(id,revision){
    const params=new URLSearchParams();
    if(revision)params.set("revision",revision);
    const credential=GS.mode==="online"&&GS.APP.session.token;
    if(credential)params.set("sessionToken",credential);
    const query=params.toString();return "/api/game/"+encodeURIComponent(id)+"/review"+(query?"?"+query:"");
  }
  function completed(){ return !!(GS.state&&GS.state.status!=="playing"&&gameID()); }
  function spectator(){ return GS.APP.session.seat==="spectator"; }
  function status(text,failed){
    const el=$("gameReviewStatus");
    if(el){ el.textContent=text||""; el.classList.toggle("error",!!failed); }
    const retry=$("gameReviewRetryBtn"); if(retry) retry.hidden=!failed;
  }
  function clearPolling(){
    clearTimeout(pollTimer); pollTimer=null;
    if(controller){ controller.abort(); controller=null; }
  }
  function reset(){
    generation++; clearPolling(); review=null; graphPoints=[];
    drillGeneration++; drill=null;
    const panel=$("gameReviewPanel"); if(panel) panel.hidden=true;
    const drillEl=$("retryDrill"); if(drillEl) drillEl.hidden=true;
    const queue=$("retryMistakeQueue"); if(queue) queue.textContent="";
    showGenerated(0);
  }
  function showGenerated(count){
    const host=$("gameReviewGenerated");
    if(!host) return;
    const value=Number(count)||0;
    host.textContent="";
    host.hidden=value<=0;
    if(value<=0) return;
    const text=document.createElement("span");
    text.textContent=value+" bulmaca üretildi · ";
    const link=document.createElement("a");
    link.href="/puzzles?source=generated";
    link.textContent="Üretilen bulmacaları aç";
    host.append(text,link);
  }
  async function pollGenerated(id,token,tries){
    if(!id||token!==generation) return null;
    try{
      const d=await GS.api("/api/puzzles/generated?gameId="+encodeURIComponent(id));
      if(token!==generation) return null;
      const count=Number(d&&(d.generatedCount!=null?d.generatedCount:(d.puzzles||d.items||[]).length))||0;
      if(count>0){ showGenerated(count); return d; }
      if((tries||0)<8){ setTimeout(()=>pollGenerated(id,token,(tries||0)+1),2000); }
      return d;
    }catch(e){
      if(token===generation&&(tries||0)<8) setTimeout(()=>pollGenerated(id,token,(tries||0)+1),2500);
      return null;
    }
  }
  function onState(state){
    const next=gameIdentity();
    if(next!==identity){ identity=next; reset(); identity=next; }
    if(!state||state.status==="playing"){
      if(review) reset();
      const button=$("gameReviewBtn"); if(button) button.hidden=true;
      return;
    }
    const button=$("gameReviewBtn"); if(button) button.hidden=!completed()||spectator();
  }
  function mistakes(){ return review?review.plies.filter(p=>mistakeLabels.has(p.classification)):[]; }
  function fmtAccuracy(value){ return typeof value==="number"&&isFinite(value)?value.toFixed(2)+"%":"—"; }
  function renderSummary(){
    const host=$("gameReviewSummary"); if(!host||!review) return;
    host.textContent="";
    ["white","black"].forEach(color=>{
      const card=document.createElement("div"); card.className="review-side-summary";
      const title=document.createElement("strong"); title.textContent=color==="white"?"Beyaz":"Siyah";
      const accuracy=document.createElement("span"); accuracy.className="review-accuracy";
      accuracy.textContent=fmtAccuracy(review.summary[color+"Accuracy"]);
      const moves=document.createElement("span"); moves.className="muted";
      moves.textContent=(review.summary[color+"Moves"]||0)+" hamle";
      card.append(title,accuracy,moves); host.appendChild(card);
    });
    const counts=document.createElement("div"); counts.className="review-classification-counts";
    Object.keys(review.summary.counts||{}).sort().forEach(label=>{
      const item=document.createElement("span"); item.className="pill";
      item.textContent=classTr(label)+": "+review.summary.counts[label]; counts.appendChild(item);
    });
    host.appendChild(counts);
  }
  function ensureSnapshots(){
    if(!review) return;
    const old=GS.APP.review.snapshots||[];
    const snapshots=new Array(review.plies.length+1);
    const make=(fen,ply)=>{
      const previous=old[ply];
      if(previous&&previous.fen===fen) return previous;
      const before=ply===0?null:review.plies[ply-1];
      const first=review.plies[0];
      const ev=before?before.after:(first?first.before:{centipawns:0,mate:0,whiteWinChance:50});
      return {
        ply:ply,fen:fen,board:GS.parseFENBoard(fen),moves:review.plies.slice(0,ply).map(p=>p.playedSan),
        lastMove:before?{from:before.playedUci.slice(0,2),to:before.playedUci.slice(2,4),san:before.playedSan}:null,
        evaluation:{centipawns:ev.centipawns||0,mate:ev.mate||0,depth:ev.depth||0},
        material:{advantage:0,capturedWhite:[],capturedBlack:[]},turn:(fen.split(" ")[1]||"w"),
        variant:review.variant,badge:before?before.classification:"Good",inCheck:false,legal:0
      };
    };
    const initial=review.plies.length?review.plies[0].preFen:review.initialFen;
    for(let ply=0;ply<snapshots.length;ply++) snapshots[ply]=make(ply===0?initial:review.plies[ply-1].postFen,ply);
    review.plies.forEach(p=>{ snapshots[p.ply].badge=p.classification; snapshots[p.ply].serverBadge=true; });
    if(snapshots.length) snapshots[0].badge="";
    GS.APP.review.snapshots=snapshots;
    GS.renderHistory();
    if(GS.reviewIndex>=0) GS.setReviewIndex(GS.reviewIndex);
  }
  function svgEl(name,attrs,text){
    const el=document.createElementNS(NS,name);
    Object.keys(attrs||{}).forEach(key=>el.setAttribute(key,String(attrs[key])));
    if(text!==undefined) el.textContent=text;
    return el;
  }
  function graphDetail(point){
    const meta=$("gameReviewGraphDetail"); if(!meta||!point) return;
    meta.textContent=point.label+" · Beyaz kazanma olasılığı "+point.wp.toFixed(1)+"%"+(point.classification?" · "+classTr(point.classification):"");
  }
  function selectPly(ply){
    if(!review) return;
    const bounded=Math.max(0,Math.min(review.plies.length,ply));
    GS.setReviewIndex(bounded);
    onPly(bounded);
  }
  function renderGraph(current){
    const svg=$("gameReviewGraph"); if(!svg||!review) return;
    while(svg.firstChild) svg.removeChild(svg.firstChild);
    graphPoints=[{ply:0,wp:review.plies.length?review.plies[0].before.whiteWinChance:50,label:"Başlangıç",classification:""}];
    review.plies.forEach(p=>graphPoints.push({ply:p.ply,wp:p.after.whiteWinChance,
      label:p.ply+". hamle · "+p.playedSan+(p.after.mate?" · M"+Math.abs(p.after.mate):""),classification:p.classification}));
    const x=ply=>graphPoints.length<=1?360:12+(696*ply/(graphPoints.length-1));
    const y=wp=>160-(Math.max(0,Math.min(100,wp))*1.45);
    svg.appendChild(svgEl("rect",{x:0,y:15,width:720,height:72.5,rx:5,fill:"#f4f4f5",opacity:.09}));
    svg.appendChild(svgEl("rect",{x:0,y:87.5,width:720,height:72.5,rx:5,fill:"#050608",opacity:.18}));
    svg.appendChild(svgEl("line",{x1:0,y1:87.5,x2:720,y2:87.5,stroke:"#a5acb9","stroke-dasharray":"5 5"}));
    svg.appendChild(svgEl("text",{x:8,y:12,fill:"#d8dde7","font-size":11},"Beyaz 100%"));
    svg.appendChild(svgEl("text",{x:8,y:179,fill:"#d8dde7","font-size":11},"Siyah 100% · 0% Beyaz"));
    const path=graphPoints.map((p,i)=>(i?"L":"M")+x(p.ply).toFixed(2)+","+y(p.wp).toFixed(2)).join(" ");
    svg.appendChild(svgEl("path",{d:path,fill:"none",stroke:"#79a7ff","stroke-width":3,"stroke-linejoin":"round"}));
    const selected=typeof current==="number"&&current>=0?current:review.plies.length;
    graphPoints.forEach(point=>{
      const active=point.ply===selected;
      const grp=svgEl("g",{tabindex:0,role:"button","aria-label":point.label+". Seçmek için Enter"});
      grp.appendChild(svgEl("circle",{cx:x(point.ply),cy:y(point.wp),r:22,"class":"graph-hit"}));
      grp.appendChild(svgEl("circle",{cx:x(point.ply),cy:y(point.wp),r:active?7:5,
        fill:active?"#f0b429":"#79a7ff",stroke:"#11151d","stroke-width":2,"pointer-events":"none"}));
      grp.addEventListener("click",()=>selectPly(point.ply));
      grp.addEventListener("keydown",e=>{if(e.key==="Enter"||e.key===" "){e.preventDefault();selectPly(point.ply);}});
      grp.addEventListener("mouseenter",()=>graphDetail(point));
      grp.addEventListener("focus",()=>graphDetail(point));
      svg.appendChild(grp);
    });
    const chosen=graphPoints[selected]||graphPoints[graphPoints.length-1]; graphDetail(chosen);
  }
  function onPly(ply){ if(review) renderGraph(ply); }
  function renderQueue(){
    const host=$("retryMistakeQueue"); if(!host||!review) return;
    host.textContent="";
    const list=mistakes();
    $("retryMistakes").hidden=false;
    if(!list.length){ host.textContent="Tekrarlanacak hata bulunamadı."; return; }
    list.forEach((p,index)=>{
      const button=document.createElement("button"); button.type="button"; button.className="secondary small";
      button.textContent=p.ply+". "+p.playedSan+" · "+classTr(p.classification);
      button.setAttribute("aria-label",(index+1)+". hatayı çalış: "+p.playedSan);
      button.addEventListener("click",()=>selectMistake(p.ply)); host.appendChild(button);
    });
  }
  function drillPosition(){
    if(!drill||!window.GSBoard) return;
    const fen=drill.attemptedFen||drill.ply.preFen;
    window.GSBoard.renderSquares($("retryBoard"),GS.parseFENBoard(fen),{
      orientation:drill.ply.color==="black"?"b":"w",selected:drill.selected||null,
      targets:drill.selected?(drill.legal||[]).filter(m=>m.from===drill.selected).map(m=>m.to):[],lastMove:null
    },GS.makePieceEl);
    if(window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard($("retryBoard"),attemptSquare);
  }
  function drillText(text){ const el=$("retryDrillMeta"); if(el) el.textContent=text||""; }
  function feedback(text,kind){
    const el=$("retryFeedback"); if(el){el.textContent=text||"";el.className=kind||"";}
  }
  async function selectMistake(plyNumber){
    if(!review) return null;
    const ply=review.plies.find(p=>p.ply===plyNumber);
    if(!ply||!mistakeLabels.has(ply.classification)) return null;
    const token=++drillGeneration;
    drill={ply:ply,legal:[],selected:null,attemptedFen:"",solved:false};
    $("retryDrill").hidden=false; feedback(""); drillText("Pozisyon yükleniyor…"); drillPosition();
    try{
      const d=await GS.api("/api/analysis/move",{fen:ply.preFen,variant:review.variant});
      if(token!==drillGeneration||!drill||drill.ply!==ply) return null;
      if(!d||!d.ok){drillText(d&&d.error||"Pozisyon yüklenemedi");return d;}
      drill.legal=d.legalMoves||[];
      drillText(ply.ply+". hamle · "+classTr(ply.classification)+" · "+(ply.color==="white"?"Beyaz":"Siyah")+" için daha iyi hamleyi bul");
      drillPosition();
      return d;
    }catch(e){if(token===drillGeneration)drillText("Çevrimdışı: pozisyon tekrar denenebilir");return null;}
  }
  async function attemptSquare(sq){
    if(!drill||!drill.legal.length||drill.solved) return;
    if(!drill.selected){
      if(drill.legal.some(m=>m.from===sq)){drill.selected=sq;drillPosition();}
      return;
    }
    if(drill.selected===sq){drill.selected=null;drillPosition();return;}
    const candidates=drill.legal.filter(m=>m.from===drill.selected&&m.to===sq);
    if(!candidates.length){
      if(drill.legal.some(m=>m.from===sq)){drill.selected=sq;drillPosition();}
      return;
    }
    const move=candidates.find(m=>drill.ply.bestMoveUci.length===5&&m.san.includes("="+drill.ply.bestMoveUci[4].toUpperCase()))||candidates[0];
    const from=drill.selected; drill.selected=null;
    try{
      const promotion=(move.san.match(/=([QRBN])/)||[])[1]||"";
      const d=await GS.api("/api/analysis/move",{fen:drill.ply.preFen,from:from,to:sq,promo:promotion.toLowerCase(),variant:drill?review.variant:"standard"});
      if(!d||!d.ok){feedback(d&&d.error||"Yasal olmayan hamle","error");drillPosition();return;}
      drill.attemptedFen=d.fen;
      const actual=(from+sq+(d.uci&&d.uci[4]||"")).toLowerCase();
      drill.solved=actual===String(drill.ply.bestMoveUci).toLowerCase();
      feedback(drill.solved?"Doğru! Motorun önerdiği geliştirmeyi buldun.":"Bu yasal, fakat kaydedilen en iyi hamle değil. Tekrar dene veya cevabı göster.",drill.solved?"success":"error");
      drillPosition();
    }catch(e){feedback("Hamle doğrulanamadı; bağlantıyı kontrol et.","error");}
  }
  function retryAttempt(){
    if(!drill)return;
    drill.attemptedFen="";drill.selected=null;drill.solved=false;feedback("");drillPosition();
  }
  function reveal(){
    if(!drill)return;
    feedback("En iyi hamle: "+(drill.ply.bestMoveSan||drill.ply.bestMoveUci||"kayıtlı değil"),"revealed");
  }
  function nextMistake(){
    if(!drill)return;
    const list=mistakes(),at=list.findIndex(p=>p.ply===drill.ply.ply);
    selectMistake(list[(at+1+list.length)%list.length].ply);
  }
  function exitDrill(){drillGeneration++;drill=null;$("retryDrill").hidden=true;}
  function complete(data){
    review=data.review; ensureSnapshots(); renderSummary(); renderGraph(GS.reviewIndex); renderQueue();
    if(window.GSSharing) window.GSSharing.onReview(review);
    $("gameReviewGraphWrap").hidden=false; status("İnceleme hazır · "+review.plies.length+" hamle · "+review.engine.name,false);
    const count=Number(data.generatedCount)||0;
    if(count>0) showGenerated(count);
    else pollGenerated(gameID(),generation,0);
  }
  async function poll(id,revision,token){
    if(token!==generation)return;
    try{
      controller=new AbortController();
      const data=await GS.api(reviewPath(id,revision),null,{signal:controller.signal});
      controller=null;
      if(token!==generation)return;
      if(data&&data.status==="complete"&&data.review){complete(data);return;}
      if(data&&(data.status==="running"||data.status==="pending")){pollTimer=setTimeout(()=>poll(id,revision,token),180);return;}
      status(data&&data.error||"İnceleme başarısız",true);
    }catch(e){if(token===generation)status("Çevrimdışı: inceleme daha sonra tekrar denenebilir",true);}
  }
  async function start(){
    if(!completed()||spectator())return null;
    const id=gameID(),token=++generation;
    clearPolling(); review=null; drillGeneration++; drill=null;
    $("gameReviewPanel").hidden=false;$("gameReviewGraphWrap").hidden=true;$("retryMistakes").hidden=true;
    $("gameReviewSummary").textContent="";$("retryDrill").hidden=true;
    status("Motor incelemesi başlatılıyor…",false);
    try{
      controller=new AbortController();
      const data=await GS.api(reviewPath(id,""),{}, {signal:controller.signal});
      controller=null;
      if(token!==generation)return null;
      if(data&&data.status==="complete"&&data.review){complete(data);return data;}
      if(data&&(data.status==="running"||data.status==="pending")){
        pollTimer=setTimeout(()=>poll(id,data.revision,token),120);return data;
      }
      status(data&&data.error||"İnceleme başlatılamadı",true);return data;
    }catch(e){if(token===generation)status("İnceleme isteği başarısız; tekrar deneyin",true);return null;}
  }
  const startButton=$("gameReviewBtn");if(startButton)startButton.addEventListener("click",start);
  const retryButton=$("gameReviewRetryBtn");if(retryButton)retryButton.addEventListener("click",start);
  const closeButton=$("gameReviewCloseBtn");if(closeButton)closeButton.addEventListener("click",()=>{clearPolling();$("gameReviewPanel").hidden=true;exitDrill();});
  const graph=$("gameReviewGraph");if(graph)graph.addEventListener("keydown",e=>{
    if(!review)return;
    const at=typeof GS.reviewIndex==="number"&&GS.reviewIndex>=0?GS.reviewIndex:review.plies.length;
    let next=null;if(e.key==="ArrowLeft")next=at-1;else if(e.key==="ArrowRight")next=at+1;
    else if(e.key==="Home")next=0;else if(e.key==="End")next=review.plies.length;
    if(next!==null){e.preventDefault();selectPly(next);}
  });
  [["retryAttemptBtn",retryAttempt],["retryRevealBtn",reveal],["retryNextBtn",nextMistake],["retryExitBtn",exitDrill]].forEach(([id,fn])=>{const el=$(id);if(el)el.addEventListener("click",fn);});
  window.addEventListener("pagehide",()=>{generation++;drillGeneration++;clearPolling();});
  window.GSGameReview={start:start,reset:reset,onState:onState,onPly:onPly,renderGraph:renderGraph,
    selectMistake:selectMistake,attemptSquare:attemptSquare,retryAttempt:retryAttempt,
    get review(){return review;},get drill(){return drill;},get generation(){return generation;}};
})();
