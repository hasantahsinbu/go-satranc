(function(){
  "use strict";
  const GS=window.GS;
  if(!GS)return;
  const $=GS.$||((id)=>document.getElementById(id));
  const cache=new Map();
  let sequence=0,controller=null,timer=null,currentKey="";
  const trimCache=()=>{if(cache.size>128)cache.delete(cache.keys().next().value);};
  function neutralBadge(){
    const badge=$("openingBadge");if(!badge)return;
    badge.hidden=false;badge.textContent="ECO · Kitap dışı";badge.title="Bu pozisyon için eşleşen ECO varyasyonu yok";
  }
  function renderBadge(state){
    const badge=$("openingBadge");if(!badge)return;
    if(!state){badge.hidden=true;return;}
    const code=state.ecoCode||"",name=state.openingName||"";
    if(!code&&!name){neutralBadge();return;}
    badge.hidden=false;badge.textContent=(code?code+" • ":"")+(name||"Bilinmeyen varyasyon");
    badge.title=code+" "+name;
  }
  function hosts(kind){
    if(kind==="analysis")return {list:$("openingExplorerList"),meta:$("openingExplorerMeta")};
    if(kind==="studio")return {list:$("studioOpeningList"),meta:$("studioOpeningMeta")};
    return {list:$("liveOpeningList"),meta:$("liveOpeningMeta")};
  }
  function playable(kind,fen){
    if(kind==="analysis"){
      const snap=window.LiveAnalysis&&window.LiveAnalysis.current&&window.LiveAnalysis.current();
      return !!(snap&&snap.fen===fen&&(snap.legalMoves||[]).length);
    }
    if(kind!=="play"||!GS.state||GS.state.status!=="playing"||GS.APP.review.view)return false;
    if(GS.mode==="online"){
      if(GS.APP.session.seat==="spectator"||GS.state.turn!==GS.state.playerColor)return false;
      const room=GS.APP.session;
      if(!room.roomId)return false;
    }
    return (GS.state.legalMoves||[]).length>0&&GS.state.fen===fen;
  }
  function moveAllowed(fen,move){
    if(GS.mode==="analysis"){
      const snap=window.LiveAnalysis&&window.LiveAnalysis.current&&window.LiveAnalysis.current();
      return !!(snap&&snap.fen===fen&&(snap.legalMoves||[]).some(m=>m.from===move.uci.slice(0,2)&&m.to===move.uci.slice(2,4)));
    }
    return (GS.state&&GS.state.legalMoves||[]).some(m=>m.from===move.uci.slice(0,2)&&m.to===move.uci.slice(2,4));
  }
  async function play(kind,move,fen){
    if(!playable(kind,fen)||!moveAllowed(fen,move))return false;
    if(kind==="analysis"&&window.LiveAnalysis&&window.LiveAnalysis.playUCI){await window.LiveAnalysis.playUCI(move.uci);return true;}
    if(kind==="play"&&GS.playMove){return GS.playMove(move.uci.slice(0,2),move.uci.slice(2,4),move.uci.slice(4,5));}
    return false;
  }
  function rateBar(label,value,color){
    const wrap=document.createElement("span");wrap.className="opening-rate";
    wrap.title=label+" "+Number(value||0).toFixed(2)+"%";
    const bar=document.createElement("span");bar.className="opening-rate-bar";bar.style.width=Math.max(0,Math.min(100,Number(value)||0))+"%";bar.style.background=color;
    const text=document.createElement("span");text.className="opening-rate-text";text.textContent=label+" "+Number(value||0).toFixed(1)+"%";
    wrap.append(bar,text);return wrap;
  }
  // Polyglot book weights for the current position. Text and widths derive
  // from the server response only; nothing is injected as markup.
  function renderBook(data,context){
    const book=data&&data.ok&&data.book?data.book:null;
    const isAnalysis=context&&context.kind==="analysis";
    const card=$(isAnalysis?"analysisBook":"openingBookCard");
    const body=$(isAnalysis?"analysisBookBody":"openingBookBody");
    const meta=$(isAnalysis?"analysisBookMeta":"openingBookMeta");
    if(!card)return;
    const moves=book&&Array.isArray(book.moves)?book.moves:[];
    const found=!!(book&&book.found&&moves.length);
    card.hidden=!found;
    if(!found){ if(body)body.textContent=""; return; }
    if(meta){
      const source=book.source==="external"?"Dış kitap":book.source==="embedded"?"Gömülü kitap":"Kitap";
      meta.textContent=source+" · "+(book.entries||0)+" giriş · bu pozisyonda "+moves.length+" hamle";
      meta.title='Polyglot açılış kitabı ağırlıkları';
    }
    if(!body)return;
    body.textContent="";
    const total=moves.reduce((sum,m)=>sum+(Number(m.weight)||0),0);
    moves.slice(0,8).forEach(move=>{
      const row=document.createElement("div");row.className="book-row";
      const label=document.createElement("span");label.className="book-san";
      label.textContent=move.san||move.uci||"?";
      const prob=Number(move.probability);
      const pct=Number.isFinite(prob)?prob*100:(total?(Number(move.weight)||0)/total*100:0);
      const track=document.createElement("span");track.className="book-track";
      const fill=document.createElement("span");fill.className="book-fill";
      fill.style.width=Math.max(0,Math.min(100,pct))+"%";
      track.appendChild(fill);
      const pctText=document.createElement("span");pctText.className="book-pct";
      pctText.textContent=Math.round(pct)+"%";
      const uci=document.createElement("span");uci.className="muted book-uci";uci.textContent=move.uci||"";
      row.append(label,track,pctText,uci);
      body.appendChild(row);
    });
  }
  function render(data,context){
    renderBook(data,context);
    const {list,meta}=hosts(context.kind);if(!list)return;
    list.textContent="";
    if(!data||!data.ok){if(meta)meta.textContent=data&&data.error||"Açılış verisi yüklenemedi";return;}
    if(meta)meta.textContent=data.found?(data.ecoCode+" · "+data.name+" · "+data.games+" referans oyun"):("ECO · Kitap dışı · "+((data.continuations||[]).length?"bilinen devamlar":"bilinen devam yok"));
    const moves=data.continuations||[];
    if(!moves.length){const empty=document.createElement("div");empty.className="muted";empty.textContent="Bu pozisyon için bilinen devam yok.";list.appendChild(empty);return;}
    const can=playable(context.kind,context.fen);
    moves.forEach(move=>{
      const row=document.createElement("div");row.className="opening-row";
      const button=document.createElement("button");button.type="button";button.className="secondary small opening-move";
      button.textContent=move.san;button.disabled=!can||!moveAllowed(context.fen,move);
      button.title=button.disabled?"Bu görünümde hamle oynanamaz":((move.ecoCode||"ECO")+" "+(move.name||"")+" · hamleyi oyna");
      button.setAttribute("aria-label",move.san+" · "+move.games+" oyun"+(button.disabled?" · salt okunur":" · oyna"));
      if(!button.disabled)button.addEventListener("click",()=>play(context.kind,move,context.fen));
      const name=document.createElement("span");name.className="opening-name";name.textContent=(move.ecoCode?move.ecoCode+" · ":"")+(move.name||"Devam")+" · "+move.games+" oyun";
      const rates=document.createElement("div");rates.className="opening-rates";
      rates.append(rateBar("B",move.rates.white,"#e9edf3"),rateBar("B+",move.rates.draw,"#8c95a3"),rateBar("S",move.rates.black,"#3f699e"));
      row.append(button,name,rates);list.appendChild(row);
    });
  }
  async function lookup(fen,context,force){
    if(!fen)return null;
    const key=context.kind+"|"+fen;
    if(!force&&key===currentKey){const existing=cache.get(fen)||null;if(existing)render(existing,context);return existing;}
    currentKey=key;const token=++sequence;clearTimeout(timer);
    if(controller){controller.abort();controller=null;}
    if(cache.has(fen)){const cached=cache.get(fen);renderBadgeFromData(cached);render(cached,context);return cached;}
    timer=setTimeout(async()=>{
      controller=new AbortController();const local=controller;
      try{
        const data=await GS.api("/api/openings/lookup?fen="+encodeURIComponent(fen),null,{signal:local.signal});
        if(token!==sequence)return;
        cache.set(fen,data);trimCache();renderBadgeFromData(data);render(data,context);
      }catch(e){if(token===sequence){const failed={ok:false,error:"Çevrimdışı: açılış verisi yeniden denenebilir"};render(failed,context);}}
    },60);
    return null;
  }
  function renderBadgeFromData(data){
    if(!data||!data.ok){neutralBadge();return;}
    renderBadge(data.found?{ecoCode:data.ecoCode,openingName:data.name}:{});
  }
  function onPlayState(state,view){
    if(!state)return;
    const shown=view||state;renderBadge(shown);
    lookup(shown.fen,{kind:"play",fen:shown.fen},false);
  }
  function onPlayPly(state){if(state)onPlayState(GS.state,state);}
  function onAnalysisPosition(snap,force){if(snap&&snap.fen)return lookup(snap.fen,{kind:"analysis",fen:snap.fen},!!force);return null;}
  function onStudioPosition(state){if(state&&state.fen)return lookup(state.fen,{kind:"studio",fen:state.fen},false);return null;}
  window.addEventListener("pagehide",()=>{sequence++;clearTimeout(timer);if(controller)controller.abort();});
  window.GSOpenings={renderBadge:renderBadge,onPlayState:onPlayState,onPlayPly:onPlayPly,
    onAnalysisPosition:onAnalysisPosition,onStudioPosition:onStudioPosition,play:play,
    lookup:(fen)=>lookup(fen,{kind:"studio",fen:fen},true),get cache(){return cache;}};
})();
