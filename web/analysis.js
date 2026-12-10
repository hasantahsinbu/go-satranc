(function(){
  const GS=window.GS;
  if(!GS) return;
  const Core=window.GSCore||{};
  const {
    $, api, toast, on, APP, CONFIG,
    parseFENBoard, makePieceEl, applyEvalBar, evalLabel,
    dbGet, dbSet, dbDelete, openThemeDB, idbDone, dbFallback,
    safeStorageGet, safeStorageSet, pgnStartFen, showMenu,
    syncSoundToggle, scheduleSave, appearance
  }=GS;
  const dom=Core.dom||{}, coreApi=Core.api||{}, storageCore=Core.storage||{}, notifier=Core.notify||{};
  const formatSanTR=dom.formatSanTR||Core.formatSanTR||GS.formatSanTR||(san=>String(san==null?'':san));
  // Analysis Studio (server engine + interactive review)
  // -------------------------------------------------------------------------
  let analysisResult=null;
  let postGameReviewURL='/api/analyze/mistakes';
  let analysisGameResult='', analysisGameReason='';
  let evalGraphCache=new Map(), evalGraphData=[], evalGraphAbort=null, evalGraphTimer=null;
  let mistakesQueue=[], mistakeAbort=null;

  // -------------------------------------------------------------------------
  // Interactive two-sided live analysis board
  // -------------------------------------------------------------------------
  let analysis=null, analysisOrientation='w', analysisSelected=null;
  let analysisAbort=null, analysisTimer=null, analysisArrows=3, analysisLines=[];
  let lastRenderedAnalysisMoveCount=-1, analysisNoteEditorOpen=false;
  let analysisLastEval={cp:0,mate:0};
  try{ analysisArrows=Math.max(0,Math.min(3,parseInt(safeStorageGet('satranc-analysis-arrows')||'3',10)||0)); }catch(e){}

  function extractPgnMoves(pgn){
    const text=String(pgn||'').replace(/\r/g,'');
    const out=[]; let inMoves=false;
    for(const line of text.split('\n')){
      const t=line.trim();
      if(!t){ if(inMoves) break; continue; }
      if(t.startsWith('[')) continue;
      inMoves=true;
      for(let tok of t.split(/\s+/)){
        if(tok.startsWith('{')||tok.startsWith(';')) break;
        if(tok.includes('.')){ tok=tok.slice(tok.indexOf('.')+1); if(!tok) continue; }
        if(['1-0','0-1','1/2-1/2','*'].includes(tok)) continue;
        out.push(tok);
      }
    }
    return out;
  }
  function analysisNode(id){ return analysis&&analysis.nodes[id]||null; }
  function analysisCurrent(){ return analysisNode(analysis?analysis.currentNodeId:null); }
  function analysisSnap(){ return analysisCurrent(); }
  function analysisNewId(){ return 'n'+(++analysis.idSeq); }
  function analysisCreateNode(parent,info){
    const id=analysisNewId();
    const node={
      id:id,parentId:parent?parent.id:null,
      san:info.san||'',uci:info.uci||'',fen:info.fen||'',
      board:parseFENBoard(info.fen||''),legalMoves:info.legalMoves||[],
      lastMove:info.lastMove||null,
      turn:info.turn||String(info.fen||'').split(' ')[1]||'w',
      status:info.status||'playing',result:info.result||'*',resultReason:info.resultReason||'',
      inCheck:!!info.inCheck,ecoCode:info.ecoCode||'',openingName:info.openingName||'',
      ply:parent?parent.ply+1:0,
      color:parent?((parent.fen.split(' ')[1]||'w')==='w'?'w':'b'):'',
      children:[],comment:'',nag:''
    };
    analysis.nodes[id]=node;
    if(parent) parent.children.push(id);
    return node;
  }
  function analysisRoot(){ return analysis?analysis.nodes.root:null; }
  function analysisMainLine(){
    const out=[]; let node=analysisRoot();
    while(node&&node.children.length){ node=analysisNode(node.children[0]); if(node) out.push(node); }
    return out;
  }
  function analysisGoto(id){
    if(!analysis||!analysis.nodes[id]) return;
    const n=analysis.nodes[id];
    if(!n.board) n.board=parseFENBoard(n.fen||'');
    if(!n.children) n.children=[];
    analysis.currentNodeId=id; analysisSelected=null;
    renderLiveBoard(); renderLiveMoves(); renderAnalysisActionBar(); scheduleAnalysis(); scheduleEvalGraph();
    if(window.GSOpenings&&window.GSOpenings.onAnalysisPosition) window.GSOpenings.onAnalysisPosition(n);
  }
  function analysisFindChild(parent,uci){
    if(!parent) return null;
    for(const id of parent.children){ const c=analysisNode(id); if(c&&c.uci===uci) return c; }
    return null;
  }
  function analysisIsSubvariation(node){
    if(!node||!node.parentId) return false;
    const p=analysisNode(node.parentId);
    return !!(p&&p.children[0]!==node.id);
  }
  function analysisPathNodes(){
    const out=[]; let n=analysisCurrent();
    while(n){ out.unshift(n); n=n.parentId?analysisNode(n.parentId):null; }
    return out;
  }
  function renderAnalysisArrows(){
    const svg=$('analysisEngineOverlay');
    if(!svg||!window.GSBoard) return;
    const snap=analysisSnap();
    if(!snap||!(snap.legalMoves||[]).length){ GSBoard.drawArrows(svg,[],analysisOrientation,0.11); return; }
    const colors=['#27c98a','#5b9dff','#f0b429'], widths=[0.14,0.11,0.09];
    const arrows=(analysisLines||[]).slice(0,analysisArrows).map((line,i)=>{
      const m=String(line.move||'');
      if(m.length<4) return null;
      return {from:m.slice(0,2),to:m.slice(2,4),color:colors[i],width:widths[i]};
    }).filter(Boolean);
    GSBoard.drawArrows(svg,arrows,analysisOrientation,0.11);
  }
  function renderAnalysisAnnotations(){
    const svg=$('analysisAnnoOverlay');
    if(!svg||!window.GSBoard) return;
    GSBoard.drawSquares(svg,APP.annotations.squares||[],analysisOrientation);
    GSBoard.drawArrows(svg,APP.annotations.arrows||[],analysisOrientation,0.10);
  }
  function renderLiveBoard(){
    const el=$('analysisBoard'), snap=analysisSnap();
    if(!el||!snap||!window.GSBoard) return;
    const targets=analysisSelected?(snap.legalMoves||[]).filter(m=>m.from===analysisSelected).map(m=>m.to):[];
    GSBoard.renderSquares(el,snap.board,{
      orientation:analysisOrientation,selected:analysisSelected,targets:targets,lastMove:snap.lastMove
    },makePieceEl);
    const flip=analysisOrientation==='b';
    const top=$('analysisTopLabel'), bottom=$('analysisBottomLabel');
    if(top) top.textContent=flip?'Beyaz':'Siyah';
    if(bottom) bottom.textContent=flip?'Siyah':'Beyaz';
    renderAnalysisArrows(); renderAnalysisAnnotations();
    if(window.GSBoard&&window.GSBoard.enableKeyboard) GSBoard.enableKeyboard(el,sq=>handleAnalysisTap(sq).catch(e=>toast((e&&e.message)||'Hamle hatası')));
  }
  function analysisToken(node,label){
    const cell=document.createElement('span');
    cell.className='move-cell'+(analysis.currentNodeId===node.id?' active-move':'');
    cell.textContent=formatSanTR(label)+(node.nag||'');
    cell.title='Hamle '+(node.ply||'')+' — git';
    cell.addEventListener('click',()=>analysisGoto(node.id));
    return cell;
  }
  function analysisNote(node){
    if(!node||!node.comment) return null;
    const box=document.createElement('div'); box.className='analysis-note';
    box.textContent='{ '+node.comment+' }'; return box;
  }
  function renderVariationInline(host,parent,childId,depth){
    if(depth>8) return;
    let node=analysisNode(childId); if(!node) return;
    const wrap=document.createElement('span'); wrap.className='variation-inline';
    wrap.textContent=' ( ';
    let first=true;
    while(node){
      if(!first) wrap.appendChild(document.createTextNode(' '));
      if(first&&node.color==='b') wrap.appendChild(document.createTextNode(Math.ceil(node.ply/2)+'... '));
      if(node.color==='w') wrap.appendChild(document.createTextNode(Math.ceil(node.ply/2)+'. '));
      wrap.appendChild(analysisToken(node,node.san));
      if(node.comment) wrap.appendChild(document.createTextNode(' '+node.comment));
      for(let i=1;i<node.children.length;i++) renderVariationInline(wrap,node,node.children[i],depth+1);
      first=false;
      node=node.children.length?analysisNode(node.children[0]):null;
    }
    wrap.appendChild(document.createTextNode(' )'));
    host.appendChild(wrap);
  }
  function renderVariationBlocks(host,node){
    for(let i=1;i<node.children.length;i++){
      const block=document.createElement('div'); block.className='variation-block';
      renderVariationInline(block,node,node.children[i],0);
      host.appendChild(block);
    }
  }
  const GRAPH_NS='http://www.w3.org/2000/svg';
  let evalGraphError='';
  function graphEl(name,attrs,text){
    const node=document.createElementNS(GRAPH_NS,name);
    Object.keys(attrs||{}).forEach(key=>node.setAttribute(key,String(attrs[key])));
    if(text!==undefined) node.textContent=text;
    return node;
  }
  function graphWinPercent(v){
    if(v.mate) return v.mate>0?100:0;
    const cp=Math.max(-1600,Math.min(1600,Number(v.cp)||0));
    return 100/(1+Math.exp(-cp/400));
  }
  function graphPointLabel(v){
    if(!v) return 'Hamle bazlı değerlendirme';
    const move=v.ply?('Hamle '+v.ply+' '+formatSanTR(v.san||'')):(v.custom?'Özel pozisyon':'Başlangıç');
    if(v.known===false) return move+' · değerlendirme bekleniyor';
    return move+' · '+evalLabel(v.cp,v.mate)+' · Beyaz kazanma '+graphWinPercent(v).toFixed(1)+'%';
  }
  function renderEvalGraph(values,currentPly){
    evalGraphData=values||[];
    const host=$('analysisEvalGraph'); if(!host) return;
    host.textContent=''; host.removeAttribute('hidden');
    host.setAttribute('viewBox','0 0 640 190');
    host.setAttribute('preserveAspectRatio','xMidYMid meet');
    host.appendChild(graphEl('rect',{x:0,y:20,width:640,height:67.5,rx:5,fill:'#f4f4f5',opacity:.09}));
    host.appendChild(graphEl('rect',{x:0,y:87.5,width:640,height:67.5,rx:5,fill:'#050608',opacity:.2}));
    host.appendChild(graphEl('line',{x1:34,y1:87.5,x2:628,y2:87.5,stroke:'#a5acb9','stroke-dasharray':'5 5'}));
    host.appendChild(graphEl('text',{x:8,y:13,fill:'currentColor','font-size':11},'Beyaz 100%'));
    host.appendChild(graphEl('text',{x:8,y:179,fill:'currentColor','font-size':11},'Siyah 100% · Beyaz 0%'));
    if(!evalGraphData.length){
      host.appendChild(graphEl('text',{x:320,y:94,'text-anchor':'middle',fill:'currentColor','font-size':13},'Hamle eklediğinizde değerlendirme eğrisi oluşur'));
      const empty=$('analysisGraphMeta'); if(empty) empty.textContent='Henüz hamle yok';
      return;
    }
    const x=i=>evalGraphData.length===1?320:34+(594*i/(evalGraphData.length-1));
    const y=v=>155-(Math.max(0,Math.min(100,graphWinPercent(v)))*1.35);
    let path='',drawing=false;
    evalGraphData.forEach((v,i)=>{
      if(v.known===false){ drawing=false; return; }
      path+=(drawing?'L':'M')+x(i).toFixed(2)+','+y(v).toFixed(2)+' '; drawing=true;
    });
    if(path) host.appendChild(graphEl('path',{d:path.trim(),fill:'none',stroke:'#79a7ff','stroke-width':3,'stroke-linejoin':'round'}));
    const selected=evalGraphData.findIndex(v=>v.ply===currentPly);
    evalGraphData.forEach((v,i)=>{
      const active=i===(selected>=0?selected:evalGraphData.length-1),known=v.known!==false;
      const cy=known?y(v):87.5;
      const point=graphEl('g',{tabindex:0,role:'button','aria-label':graphPointLabel(v)+'. Seçmek için Enter'});
      point.appendChild(graphEl('title',{},graphPointLabel(v)));
      point.appendChild(graphEl('circle',{cx:x(i),cy:cy,r:20,'class':'graph-hit'}));
      point.appendChild(graphEl('circle',{cx:x(i),cy:cy,r:active?7:5,
        fill:active?'#f0b429':(known?'#79a7ff':'#606979'),stroke:'#11151d','stroke-width':2,'pointer-events':'none'}));
      const choose=()=>{ if(v.node) analysisGoto(v.node.id); };
      point.addEventListener('click',choose);
      point.addEventListener('keydown',e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();choose();}});
      const detail=()=>{const m=$('analysisGraphMeta');if(m)m.textContent=graphPointLabel(v);};
      point.addEventListener('mouseenter',detail); point.addEventListener('focus',detail);
      host.appendChild(point);
    });
    const chosen=evalGraphData[selected>=0?selected:evalGraphData.length-1];
    const meta=$('analysisGraphMeta');
    if(meta) meta.textContent=graphPointLabel(chosen)+(evalGraphError?' · Bazı değerler alınamadı':'');
  }
  function scheduleEvalGraph(){
    clearTimeout(evalGraphTimer);
    evalGraphTimer=setTimeout(()=>{ void buildEvalGraph(); },180);
  }
  async function buildEvalGraph(){
    if(!analysis||GS.mode!=='analysis') return;
    if(evalGraphAbort) evalGraphAbort.abort();
    evalGraphAbort=new AbortController();
    const ctrl=evalGraphAbort,session=analysis;
    const line=analysisMainLine(),rootNode=analysisRoot();
    const uncached=line.filter(n=>!evalGraphCache.has(n.fen));
    evalGraphError='';
    if(uncached.length){
      try{
        // One bounded request evaluates the whole line instead of N requests.
        const d=await api('/api/analyze/graph',{
          fen:rootNode&&rootNode.fen?rootNode.fen:undefined,
          moves:line.map(n=>n.uci).filter(Boolean),
          variant:session.variant||'standard',budgetMs:35
        },{signal:ctrl.signal});
        if(ctrl.signal.aborted||analysis!==session) return;
        if(!d||!d.ok) throw new Error(d&&d.error||'graph unavailable');
        line.forEach((n,i)=>{
          const p=(d.plies||[])[i];
          if(p&&Number.isFinite(Number(p.centipawns))) evalGraphCache.set(n.fen,{known:true,cp:Number(p.centipawns),mate:Number(p.mate)||0});
        });
        if((d.plies||[]).length<uncached.length) evalGraphError='Eksik değerlendirme';
      }catch(e){ if(ctrl.signal.aborted||analysis!==session) return; evalGraphError=e.message||'Grafik yüklenemedi'; }
    }
    if(ctrl.signal.aborted||analysis!==session) return;
    const nodes=rootNode?[rootNode].concat(line):line;
    const values=nodes.map((node,index)=>{
      const e=evalGraphCache.get(node.fen);
      return {node:node,color:node.color,ply:node.ply||0,custom:index===0&&node.fen!==('rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1'),
        known:!!e,cp:e?e.cp:0,mate:e?e.mate:0,evalCp:e?e.cp:0,mateIn:e?e.mate:0,san:node.san};
    });
    const current=analysisCurrent();
    renderEvalGraph(values,current?current.ply:line.length);
  }
  async function loadOpeningExplorer(){
    const snap=analysisSnap(); if(!snap||GS.mode!=='analysis') return null;
    if(window.GSOpenings&&window.GSOpenings.onAnalysisPosition) return window.GSOpenings.onAnalysisPosition(snap,true);
    return null;
  }
  function mistakeBadge(classification){
    const badge=document.createElement('span');
    badge.className='move-badge '+({'Blunder':'blunder','Mistake':'mistake','Inaccuracy':'inaccuracy','??':'blunder','?':'mistake','?!':'inaccuracy','Blunder ??':'blunder','Mistake ?':'mistake','Inaccuracy ?!':'inaccuracy'}[classification]||'inaccuracy');
    badge.textContent=(GS.classificationLabelTr?GS.classificationLabelTr(classification||''):classification)||'';
    return badge;
  }
  function replayMistake(m){
    const root=analysisRoot();
    const pre=root&&root.fen===m.fen?root:analysisMainLine().find(n=>n.fen===m.fen);
    if(pre){
      analysisGoto(pre.id);
      if(analysisAbort) analysisAbort.abort();
      clearTimeout(analysisTimer);
    }
    analysisLines=m.bestMoveUci?[{move:m.bestMoveUci,san:m.bestMoveSan||'',scoreCp:0,mateIn:0,pv:[]}]:[];
    renderAnalysisArrows();
    const meta=$('mistakesReviewMeta');
    if(meta) meta.textContent='Hamle '+(m.ply||0)+' · '+formatSanTR(m.san||'')+' → '+formatSanTR(m.bestMoveSan||m.bestMoveUci||'—');
    toast(pre?'Hata pozisyonuna gidildi':'Pozisyon ağaçta yok');
  }
  function renderMistakesQueue(){
    const host=$('mistakesQueueList'); if(!host) return;
    host.innerHTML='';
    const meta=$('mistakesReviewMeta');
    if(meta) meta.textContent=mistakesQueue.length?(mistakesQueue.length+' hata'):'Hata bulunamadı';
    mistakesQueue.forEach(m=>{
      const row=document.createElement('div'); row.className='hrow';
      row.style.gridTemplateColumns='42px 1fr 1fr auto';
      const num=document.createElement('span'); num.className='num'; num.textContent=(m.ply||0)+'.';
      const played=document.createElement('span'); played.textContent=formatSanTR(m.san||'');
      played.style.cursor='pointer'; played.title='Hata pozisyonuna git';
      played.onclick=()=>replayMistake(m);
      const best=document.createElement('span'); best.className='muted'; best.textContent=formatSanTR(m.bestMoveSan||'');
      row.append(num,played,best,mistakeBadge(m.classification)); host.appendChild(row);
    });
  }
  // Post-game report hook: shared.js calls this after rendering an analysis
  // response so the review action and estimate wording stay in one place.
  function onPostGameResult(r){
    if(!r||!r.ok) return;
    analysisResult=r;
    if(r.reviewMistakesUrl) postGameReviewURL=r.reviewMistakesUrl;
    const meta=$('mistakesReviewMeta');
    if(meta) meta.textContent=(r.accuracyIsEstimate?'Tahmini hata kuyruğu':'Hata kuyruğu')+' · incelemek için düğmeye basın';
  }
  if(window.GS) window.GS.onAnalysisResult=onPostGameResult;
  async function loadMistakesQueue(){
    if(!analysis||GS.mode!=='analysis') return;
    if(mistakeAbort) mistakeAbort.abort();
    mistakeAbort=new AbortController();
    const ctrl=mistakeAbort,session=analysis;
    const meta=$('mistakesReviewMeta');
    const moves=analysisMainLine().map(n=>n.uci).filter(Boolean);
    if(!moves.length){mistakesQueue=[];renderMistakesQueue();if(meta)meta.textContent='İncelenecek hamle yok';return;}
    if(meta) meta.textContent='Hatalar hesaplanıyor…';
    try{
      const d=await api(postGameReviewURL,{
        pgn:session.pgn||'',fen:session.startFen||'',moves:moves,
        variant:session.variant||'standard',budgetMs:20
      },{signal:ctrl.signal});
      if(ctrl.signal.aborted||analysis!==session) return;
      if(!d||!d.ok) throw new Error(d&&d.error||'Hata kuyruğu yüklenemedi');
      mistakesQueue=(d&&d.mistakes)||[];
      renderMistakesQueue();
    }catch(e){ if(!ctrl.signal.aborted&&analysis===session&&meta) meta.textContent=e.message||'Hata kuyruğu yüklenemedi'; }
  }
  function renderLiveMoves(){
    const host=$('liveAnalysisMoves'); if(!host||!analysis) return;
    const count=analysisMainLine().length;
    const prevScroll=host.scrollTop;
    const nearBottom=host.scrollHeight-host.clientHeight-prevScroll<=40;
    const grew=count!==lastRenderedAnalysisMoveCount;
    host.innerHTML='';
    const line=analysisMainLine();
    for(let i=0;i<line.length;i+=2){
      const white=line[i], black=line[i+1];
      const row=document.createElement('div'); row.className='hrow';
      const num=document.createElement('span'); num.className='num'; num.textContent=(Math.floor(i/2)+1)+'.';
      const w=white?analysisToken(white,white.san):document.createElement('span');
      const b=black?analysisToken(black,black.san):document.createElement('span');
      row.append(num,w,b); host.appendChild(row);
      if(white&&white.comment){ const n=analysisNote(white); if(n) host.appendChild(n); }
      if(white&&white.children.length>1) renderVariationBlocks(host,white);
      if(black&&black.comment){ const n=analysisNote(black); if(n) host.appendChild(n); }
      if(black&&black.children.length>1) renderVariationBlocks(host,black);
    }
    host.scrollTop=(grew&&nearBottom)?host.scrollHeight:prevScroll;
    lastRenderedAnalysisMoveCount=count;
    const cur=analysisCurrent();
    const statusEl=$('analysisStatus');
    if(statusEl){
      const custom=cur&&cur.id==='root'&&cur.fen!=='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
      let text=!cur||cur.id==='root'?(custom?'Özel pozisyon':'Başlangıç pozisyonu'):('Hamle '+(cur.ply||0));
      if(cur&&cur.status&&cur.status!=='playing') text+=' · Oyun bitti';
      else text+=' · Sıra: '+((cur&&cur.turn||String(cur&&cur.fen||'').split(' ')[1])==='b'?'Siyah':'Beyaz');
      if(cur&&cur.inCheck) text+=' · Şah';
      statusEl.textContent=text;
    }
    renderAnalysisResultLabel();
    if(evalGraphData.length) renderEvalGraph(evalGraphData,cur?cur.ply:0);
    renderAnalysisBlindfoldMoves();
  }
  function renderAnalysisBlindfoldMoves(){
    const host=$('blindfoldMoves');
    if(!host) return;
    const enabled=!!(window.GSBlindfold&&window.GSBlindfold.enabled);
    host.hidden=!enabled;
    const live=$('liveAnalysisMoves');
    if(live) live.hidden=enabled;
    if(!enabled){ host.textContent=''; return; }
    const line=analysisMainLine();
    host.textContent='';
    if(!line.length){
      const empty=document.createElement('div');
      empty.className='muted';
      empty.textContent='Kör modda cebirsel hamle listesi burada görünür.';
      host.appendChild(empty);
      return;
    }
    const fmt=(window.GS&&window.GS.formatSanTR)||(s=>String(s==null?'':s));
    for(let i=0;i<line.length;i+=2){
      const row=document.createElement('div'); row.className='hrow';
      const num=document.createElement('span'); num.className='num'; num.textContent=(i/2+1)+'.';
      const white=document.createElement('span'); white.textContent=fmt(line[i]&&line[i].san||'');
      const black=document.createElement('span'); black.textContent=fmt(line[i+1]&&line[i+1].san||'');
      row.append(num,white,black); host.appendChild(row);
    }
  }
  function updateAnalysisEval(cp,mate){
    const label=evalLabel(cp,mate);
    const te=$('analysisEvalText'); if(te){ te.textContent=label; te.title=label+' (beyaz perspektifi)'; }
    applyEvalBar($('analysisEvalFill'),cp,mate,analysisOrientation!=='b');
  }
  function scheduleAnalysis(){
    if(analysisAbort){ analysisAbort.abort(); analysisAbort=null; }
    clearTimeout(analysisTimer);
    analysisLines=[]; renderAnalysisArrows();
    const meta=$('analysisEvalMeta');if(meta)meta.textContent='…';
    analysisTimer=setTimeout(requestLiveAnalysis,120);
  }
  async function requestLiveAnalysis(){
    const snap=analysisSnap(); if(!snap||!analysis||GS.mode!=='analysis') return;
    if(analysisAbort) analysisAbort.abort();
    analysisAbort=new AbortController();
    const ctrl=analysisAbort,session=analysis,fen=snap.fen;
    try{
      const d=await api('/api/analyze/position',{
        fen:fen,variant:session.variant||'standard',multiPv:analysisArrows,budgetMs:200
      },{signal:ctrl.signal});
      if(ctrl.signal.aborted||analysis!==session||!analysisSnap()||analysisSnap().fen!==fen) return;
      if(!d||!d.ok) throw new Error(d&&d.error||'Analiz alınamadı');
      analysisLastEval={cp:Number(d.evalCp)||0,mate:Number(d.mateIn)||0};
      evalGraphCache.set(fen,{known:true,cp:analysisLastEval.cp,mate:analysisLastEval.mate});
      updateAnalysisEval(analysisLastEval.cp,analysisLastEval.mate);
      analysisLines=analysisArrows?(d.lines||[]):[];
      const meta=$('analysisEvalMeta'),depth=Number(d.depth)||0;
      if(meta){
        if(snap.status&&snap.status!=='playing') meta.textContent='Son pozisyon';
        else if(!analysisArrows) meta.textContent='kapalı'+(depth?' · d'+depth:'');
        else if(!analysisLines.length) meta.textContent=depth?('d'+depth):'Temel değerlendirme';
        else meta.textContent=analysisLines.length+' hat'+(depth?' · d'+depth:'');
        if(d.tablebase&&d.tablebase.supported){
          const tb=d.tablebase;
          if(tb.proven) meta.textContent+=' · TB '+(tb.wdl>0?'Kazanır':tb.wdl<0?'Kaybeder':'Berabere')+(tb.dtmMoves?' M'+tb.dtmMoves:'');
          else meta.textContent+=' · TB hesaplanıyor';
        }
      }
      renderAnalysisArrows();
      void buildEvalGraph();
    }catch(e){
      if(!ctrl.signal.aborted&&analysis===session&&analysisSnap()&&analysisSnap().fen===fen){
        const meta=$('analysisEvalMeta');if(meta)meta.textContent=e.message||'Analiz alınamadı';
      }
    }
  }
  async function analysisMove(from,to,promo,uciOverride){
    const parent=analysisCurrent(); if(!parent||!analysis) return;
    analysisSelected=null;
    const uci=uciOverride||(from+to+(promo||'')).toLowerCase();
    const existing=analysisFindChild(parent,uci);
    if(existing){ analysisGoto(existing.id); return; }
    try{
      const body=uciOverride&&uciOverride.indexOf(':san:')===0
        ?{fen:parent.fen,san:uciOverride.slice(5),variant:analysis.variant||'standard'}
        :{fen:parent.fen,from:from,to:to,promo:promo||'',variant:analysis.variant||'standard'};
      const d=await api('/api/analysis/move',body);
      if(!d.ok){ toast(d.error||'Geçersiz hamle'); renderLiveBoard(); return; }
      const node=analysisCreateNode(parent,Object.assign({},d,{
        fen:d.fen,legalMoves:d.legalMoves,san:d.san,
        uci:d.uci||uci,lastMove:{from:from||d.uci.slice(0,2),to:to||d.uci.slice(2,4)}
      }));
      analysisGoto(node.id);
    }catch(e){ toast('Hamle uygulanamadı'); renderLiveBoard(); }
  }
  async function handleAnalysisTap(sq){
    const snap=analysisSnap(); if(!snap) return;
    const pc=snap.board[analysisIdxOf(sq)]||0, turn=(snap.fen.split(' ')[1]||'w');
    const mine=turn==='w'?pc>0:pc<0;
    const targets=(analysisSelected?(snap.legalMoves||[]).filter(m=>m.from===analysisSelected):[]);
    if(analysisSelected===null){
      if(!mine||!(snap.legalMoves||[]).some(m=>m.from===sq)) return;
      analysisSelected=sq; renderLiveBoard(); return;
    }
    if(sq===analysisSelected){ analysisSelected=null; renderLiveBoard(); return; }
    const target=targets.find(m=>m.to===sq);
    if(target){
      let promo='';
      const rank=parseInt(sq[1],10);
      const srcPc=snap.board[analysisIdxOf(analysisSelected)]||0;
      if(Math.abs(srcPc)===1&&(rank===1||rank===8)) promo='q';
      analysisMove(analysisSelected,sq,promo); return;
    }
    if(mine&&(snap.legalMoves||[]).some(m=>m.from===sq)){ analysisSelected=sq; renderLiveBoard(); return; }
    analysisSelected=null; renderLiveBoard();
  }
  function setAnalysisIndex(i){
    // Kept for compatibility: interpret i as a ply in the main line.
    if(!analysis) return;
    const line=analysisMainLine();
    analysisGoto(i<=0?'root':(line[Math.min(i,line.length)-1]||line[line.length-1]||analysisRoot()).id);
  }
  function analysisStepBack(){
    const n=analysisCurrent(); if(!n||!n.parentId) return;
    analysisGoto(n.parentId);
  }
  function analysisStepForward(){
    const n=analysisCurrent(); if(!n||!n.children.length) return;
    analysisGoto(n.children[0]);
  }
  function analysisStepEnd(){
    let n=analysisCurrent(); if(!n) return;
    while(n.children.length) n=analysisNode(n.children[0]);
    analysisGoto(n.id);
  }
  async function resetLiveAnalysis(variant){
    clearLoadedIdentity();
    if(analysisAbort){analysisAbort.abort();analysisAbort=null;}
    if(evalGraphAbort){evalGraphAbort.abort();evalGraphAbort=null;}
    if(mistakeAbort){mistakeAbort.abort();mistakeAbort=null;}
    clearTimeout(analysisTimer);clearTimeout(evalGraphTimer);
    let initial=null;
    try{ initial=await api('/api/analysis/move',{fen:'',from:'',to:'',variant:variant||'standard'}); }
    catch(e){ $('analysisEvalMeta').textContent='Motor bağlantısı yok'; }
    const start=initial&&initial.ok?initial.fen:'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
    const info=initial&&initial.ok?initial:{fen:start,turn:'w',status:'playing',result:'*',legalMoves:[]};
    analysis={variant:info.variant||variant||'standard',startFen:start,pgn:'',idSeq:0,
      nodes:{root:{id:'root',parentId:null,san:'',uci:'',fen:start,
        board:parseFENBoard(start),legalMoves:info.legalMoves||[],lastMove:null,ply:0,color:'',
        turn:info.turn||start.split(' ')[1]||'w',status:info.status||'playing',result:info.result||'*',
        resultReason:info.resultReason||'',inCheck:!!info.inCheck,ecoCode:info.ecoCode||'',openingName:info.openingName||'',
        children:[],comment:'',nag:''}},
      currentNodeId:'root'};
    analysisLines=[]; mistakesQueue=[]; lastRenderedAnalysisMoveCount=-1;
    analysisLastEval={cp:0,mate:0};
    const evalText=$('analysisEvalText');if(evalText)evalText.textContent='…';
    const evalMeta=$('analysisEvalMeta');if(evalMeta&&initial)evalMeta.textContent='…';
    evalGraphData=[]; evalGraphCache.clear(); evalGraphError='';
    analysisGameResult=''; analysisGameReason='';
    const graph=$('analysisEvalGraph'); if(graph){ graph.textContent=''; graph.setAttribute('hidden',''); }
    renderLiveBoard(); renderLiveMoves(); renderAnalysisActionBar(); renderMistakesQueue(); scheduleAnalysis();
    if(window.GSOpenings&&window.GSOpenings.onAnalysisPosition) window.GSOpenings.onAnalysisPosition(analysisRoot(),true);
  }
  async function analysisApplySAN(parent,san,meta){
    try{
      const cleanSan=String(san||'').replace(/[!?]+$/,'');
      const d=await api('/api/analysis/move',{fen:parent.fen,san:cleanSan,variant:analysis.variant||'standard'});
      if(!d.ok) return null;
      const node=analysisCreateNode(parent,Object.assign({},d,{
        fen:d.fen,legalMoves:d.legalMoves,san:d.san,uci:d.uci||'',
        lastMove:{from:d.uci.slice(0,2),to:d.uci.slice(2,4)}
      }));
      if(meta&&meta.comment) node.comment=meta.comment;
      if(meta&&meta.nag) node.nag=meta.nag;
      return node;
    }catch(e){ return null; }
  }
  function pgnTagValue(text,key){
    const re=new RegExp('\\['+key+'\\s+"([^"]+)"\\]','i');
    const found=String(text||'').match(re);
    return found?found[1]:'';
  }
  function renderAnalysisResultLabel(){
    const el=$('analysisResult'); if(!el) return;
    const cur=analysisCurrent(),line=analysisMainLine();
    const atEnd=!!cur&&(line.length?cur.id===line[line.length-1].id:cur.id==='root');
    let result=atEnd?analysisGameResult:'',reason=atEnd?analysisGameReason:'';
    // A detached terminal FEN is authoritative even without a PGN result tag.
    if(cur&&cur.result&&cur.result!=='*'){ result=cur.result; reason=cur.resultReason||reason; }
    if(!result||result==='*'){ el.textContent=''; return; }
    const label=result==='1-0'?'Beyaz kazandı':result==='0-1'?'Siyah kazandı':result==='1/2-1/2'?'Berabere':'';
    if(!label){ el.textContent=''; return; }
    const reasons={checkmate:'Şah mat',timeout:'Zaman',resignation:'Teslim',stalemate:'Pat',
      'draw agreed':'Anlaşma','fifty-move rule':'50 hamle','seventy-five-move rule':'75 hamle',
      'threefold repetition':'Üç tekrar','fivefold repetition':'Beş tekrar','insufficient material':'Yetersiz materyal',
      'three checks':'Üç şah','king exploded':'Kral patladı','atomic double explosion':'Çifte patlama','king of the hill':'Tepe Kralı'};
    el.textContent=label+(reason?' · '+(reasons[reason]||reason):'');
  }
  async function loadLiveFromMoves(moves,variant,startFen,pgn,parsedTree,savedTree,currentNodeId,idSeq,meta){
    await resetLiveAnalysis(variant);
    if(savedTree&&savedTree.root){
      analysis.nodes=JSON.parse(JSON.stringify(savedTree));
      analysis.idSeq=idSeq||Object.keys(analysis.nodes).length;
      analysis.currentNodeId=analysis.nodes[currentNodeId||'root']?currentNodeId:'root';
      analysis.startFen=startFen||(analysis.nodes.root&&analysis.nodes.root.fen)||analysis.startFen;
      analysis.pgn=pgn||analysis.pgn||'';
      analysisGameResult=(meta&&meta.result)||pgnTagValue(pgn,'Result')||'';
      analysisGameReason=(meta&&meta.resultReason)||pgnTagValue(pgn,'Termination')||'';
      renderAnalysisResultLabel();
      lastRenderedAnalysisMoveCount=-1;
      analysisGoto(analysis.currentNodeId);
      return true;
    }
    if(startFen&&startFen!==analysis.startFen){
      const init=await api('/api/analysis/move',{fen:startFen,from:'',to:'',variant:variant||'standard'});
      if(!init||!init.ok){ toast(init&&init.error||'Pozisyon yüklenemedi'); return false; }
      analysis.startFen=init.fen; analysis.variant=init.variant||analysis.variant;
      const root=analysisRoot();
      Object.assign(root,{fen:init.fen,board:parseFENBoard(init.fen),legalMoves:init.legalMoves||[],
        turn:init.turn||init.fen.split(' ')[1]||'w',status:init.status||'playing',result:init.result||'*',
        resultReason:init.resultReason||'',inCheck:!!init.inCheck,ecoCode:init.ecoCode||'',openingName:init.openingName||'',lastMove:null});
    }
    if(parsedTree&&parsedTree.length){
      await analysisBuildTree(analysisRoot(),parsedTree);
    }else if(moves&&moves.length){
      let parent=analysisRoot();
      for(const mv of moves){
        const node=await analysisApplySAN(parent,mv);
        if(!node) break;
        parent=node;
      }
    }
    analysis.pgn=pgn||'';
    analysisGameResult=(meta&&meta.result)||pgnTagValue(pgn,'Result')||'';
    analysisGameReason=(meta&&meta.resultReason)||pgnTagValue(pgn,'Termination')||'';
    if(!analysisGameResult||analysisGameResult==='*'){
      const line=analysisMainLine(); const last=line[line.length-1];
      if(last&&/#$/.test(last.san||'')){
        analysisGameResult=last.color==='w'?'1-0':'0-1';
        analysisGameReason='checkmate';
      }
    }
    renderAnalysisResultLabel();
    analysisGoto(analysisRoot().id);
    return true;
  }
  // ---- PGN variation/comment parsing and tree builders ----
  function parsePgnTree(pgn){
    const text=String(pgn||'').replace(/\r/g,'').split('\n').filter(l=>!l.trim().startsWith('[')).join('\n');
    let i=0;
    const readSeq=inVar=>{
      const seq=[];
      while(i<text.length){
        if(/\s/.test(text[i])){ i++; continue; }
        if(inVar&&text[i]===')'){ i++; break; }
        if(text[i]==='('){ i++; const v=readSeq(true); if(seq.length&&v.length) seq[seq.length-1].variations.push(v); continue; }
        if(text[i]==='{'){
          const end=text.indexOf('}',i+1);
          const c=end<0?text.slice(i+1):text.slice(i+1,end);
          i=end<0?text.length:end+1;
          if(seq.length) seq[seq.length-1].comment=(seq[seq.length-1].comment?seq[seq.length-1].comment+' ':'')+c.trim();
          continue;
        }
        if(text[i]===';'){ while(i<text.length&&text[i]!=='\n') i++; continue; }
        if(text[i]==='$'){
          i++;
          let num=''; while(i<text.length&&/\d/.test(text[i])){ num+=text[i]; i++; }
          if(seq.length&&num) seq[seq.length-1].nag='$'+num;
          continue;
        }
        const numMove=/^(\d+)\.(\.\.)?/.exec(text.slice(i));
        if(numMove){ i+=numMove[0].length; continue; }
        const result=/^(1-0|0-1|1\/2-1\/2|\*)/.exec(text.slice(i));
        if(result){ i+=result[0].length; continue; }
        const start=i;
        while(i<text.length&&!/[\s(){}]/.test(text[i])) i++;
        const tok=text.slice(start,i);
        if(!tok){ i++; continue; }
        if(/^[!?]+$/.test(tok)){ if(seq.length) seq[seq.length-1].nag=tok; continue; }
        const embedded=tok.match(/[!?]+$/);
        seq.push({san:tok,nag:embedded?embedded[0]:'',comment:'',variations:[]});
      }
      return seq;
    };
    return readSeq(false);
  }
  async function analysisBuildTree(parent,seq){
    let cur=parent;
    for(const item of seq){
      const base=cur;
      const clean=String(item.san||'').replace(/[!?]+$/,'');
      const node=await analysisApplySAN(base,clean,{comment:item.comment,nag:item.nag});
      if(!node) break;
      for(const v of (item.variations||[])) await analysisBuildTree(base,v);
      cur=node;
    }
  }
  function pgnMoveText(node){
    return node.san+(node.nag||'')+(node.comment?' {'+node.comment+'}':'');
  }
  function pgnLine(node,isFirst){
    let out='',cur=node,first=isFirst;
    while(cur){
      if(first&&cur.color==='b') out+=Math.ceil(cur.ply/2)+'... ';
      if(cur.color==='w') out+=Math.ceil(cur.ply/2)+'. ';
      out+=pgnMoveText(cur)+' ';
      for(let i=1;i<cur.children.length;i++){
        const v=analysisNode(cur.children[i]);
        if(v) out+='( '+pgnLine(v,true)+') ';
      }
      first=false;
      cur=cur.children.length?analysisNode(cur.children[0]):null;
    }
    return out.trim();
  }
  function analysisToPGN(){
    if(!analysis) return '';
    const root=analysisRoot(), first=root.children.length?analysisNode(root.children[0]):null;
    let result=analysisGameResult||pgnTagValue(analysis.pgn,'Result')||'*';
    if(result==='*'){
      const line=analysisMainLine(); const last=line[line.length-1];
      if(last&&/#$/.test(last.san||'')) result=last.color==='w'?'1-0':'0-1';
    }
    const tags=['[Event "Live Analysis"]','[Site "go-satranc"]','[Date "'+new Date().toISOString().slice(0,10)+'"]',
      '[White "Analysis"]','[Black "Analysis"]','[Result "'+result+'"]'];
    if(analysisGameReason) tags.push('[Termination "'+analysisGameReason+'"]');
    if(analysis.variant&&analysis.variant!=='standard') tags.push('[Variant "'+analysis.variant+'"]');
    if(analysis.startFen&&analysis.startFen!=='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1')
      tags.push('[FEN "'+analysis.startFen+'"]');
    return tags.join('\n')+'\n\n'+(first?pgnLine(first,true):'')+'\n';
  }
  function exportAnalysisPGN(){
    const text=analysisToPGN();
    const ta=$('analysisTreePgn'); if(ta) ta.value=text;
    try{
      navigator.clipboard.writeText(text).then(()=>toast('PGN kopyalandı')).catch(()=>toast('PGN hazır'));
    }catch(e){ toast('PGN hazır'); }
  }
  async function importAnalysisPGN(){
    const ta=$('analysisTreePgn');
    const text=ta&&ta.value.trim()||'';
    if(!text){ toast('Önce PGN yapıştırın'); return; }
    const fen=pgnStartFen(text)||'';
    const tagVariant=/\[Variant\s+"([^"]+)"\]/i.exec(text);
    const parsed=parsePgnTree(text);
    await loadLiveFromMoves([],tagVariant?tagVariant[1]:(analysis&&analysis.variant||'standard'),fen,text,parsed);
    toast('PGN yüklendi');
  }

  // ---- Move action bar ----
  let analysisDraftNag='';
  function syncNagButtons(){
    const editor=$('analysisNoteEditor'); if(!editor) return;
    const node=analysisCurrent();
    const nag=(node&&node.nag)||analysisDraftNag||'';
    editor.querySelectorAll('[data-nag]').forEach(b=>{
      const active=b.dataset.nag===nag;
      b.classList.toggle('active',active);
      b.setAttribute('aria-pressed',active?'true':'false');
    });
  }
  function renderAnalysisActionBar(){
    const node=analysisCurrent(), root=!node||node.id==='root';
    const note=$('analysisNoteBtn'), del=$('analysisDeleteBtn'), promo=$('analysisPromoteBtn');
    if(note) note.disabled=root;
    if(del) del.disabled=root;
    if(promo) promo.hidden=root||!analysisIsSubvariation(node);
    const editor=$('analysisNoteEditor');
    if(editor&&analysisNoteEditorOpen&&root){ editor.hidden=true; analysisNoteEditorOpen=false; }
    analysisDraftNag=(node&&node.nag)||'';
    syncNagButtons();
  }
  function toggleAnalysisNoteEditor(){
    const node=analysisCurrent(); if(!node||node.id==='root') return;
    const editor=$('analysisNoteEditor'); if(!editor) return;
    analysisNoteEditorOpen=!analysisNoteEditorOpen;
    editor.hidden=!analysisNoteEditorOpen;
    if(analysisNoteEditorOpen){
      analysisDraftNag=node.nag||'';
      const input=$('analysisNoteInput'); if(input) input.value=node.comment||'';
      syncNagButtons();
    }
  }
  function saveAnalysisNote(){
    const node=analysisCurrent(); if(!node||node.id==='root') return;
    const input=$('analysisNoteInput');
    node.comment=input?input.value.trim():'';
    node.nag=analysisDraftNag||'';
    analysisNoteEditorOpen=false;
    const editor=$('analysisNoteEditor'); if(editor) editor.hidden=true;
    renderLiveMoves(); renderAnalysisActionBar(); syncNagButtons(); toast('Not kaydedildi');
  }
  function deleteAnalysisMove(){
    const node=analysisCurrent(); if(!node||!node.parentId) return;
    const parent=analysisNode(node.parentId);
    if(parent) parent.children=parent.children.filter(id=>id!==node.id);
    const remove=id=>{
      const n=analysisNode(id); if(!n) return;
      n.children.forEach(remove); delete analysis.nodes[id];
    };
    remove(node.id);
    analysisGoto(parent.id);
    toast('Hamle silindi');
  }
  function promoteAnalysisVariation(){
    const node=analysisCurrent(); if(!node||!node.parentId) return;
    const parent=analysisNode(node.parentId); if(!parent||parent.children[0]===node.id) return;
    parent.children=[node.id].concat(parent.children.filter(id=>id!==node.id));
    renderLiveMoves(); renderAnalysisActionBar(); toast('Ana varyant yapıldı');
  }

  function showAnalysisView(){
    if(document.body.dataset.page==='analysis') return; // dedicated page: no view swapping
    showMenu();
    menuView.hidden=true; gameView.hidden=false;
    const surface=gameView.querySelector('.game-surface'); if(surface) surface.hidden=true;
    ['roomPanel','reactionBar','chatPills','chatBox','puzzleBar','reviewBar'].forEach(id=>{ const el=$(id); if(el) el.hidden=true; });
    $('analysisView').hidden=false;
    GS.mode='analysis';
  }
  function openLiveAnalysis(moves,variant,startFen,pgn,tree,currentNodeId,idSeq){
    showAnalysisView();
    analysisOrientation='w'; analysisSelected=null;
    if(moves&&moves.length||tree) loadLiveFromMoves(moves,variant||'standard',startFen,pgn,null,tree,currentNodeId,idSeq);
    else resetLiveAnalysis(variant||'standard');
  }
  function closeLiveAnalysis(){
    if(document.body.dataset.page==='analysis'){ window.location.href='/'; return; }
    if(analysisAbort) analysisAbort.abort();
    $('analysisView').hidden=true;
    const surface=gameView.querySelector('.game-surface'); if(surface) surface.hidden=false;
    GS.mode='ai'; showMenu();
  }
  function applyArrowPreference(){
    try{ safeStorageSet('satranc-analysis-arrows',String(analysisArrows)); }catch(e){}
    if($('analysisArrows')) $('analysisArrows').value=String(analysisArrows);
    const cycle=$('analysisArrowsCycleBtn'); if(cycle) cycle.textContent='Oklar: '+analysisArrows;
    renderAnalysisArrows(); scheduleAnalysis();
  }
  function toggleAnalysisSound(){
    appearance.muted=!appearance.muted;
    const mute=$('muteSound'); if(mute) mute.checked=!!appearance.muted;
    syncSoundToggle(); scheduleSave();
    toast(appearance.muted?'Ses kapalı':'Ses açık');
  }
  let analysisLoadedId=null, analysisLoadedName='';

  async function saveNamedAnalysisRecord(record){
    await dbSet('saved_analyses',record.id,record);
  }
  async function listNamedAnalyses(){
    let all=[];
    try{
      const db=await openThemeDB();
      if(db) all=await idbDone(db.transaction('saved_analyses','readonly').objectStore('saved_analyses').getAll());
      else all=Array.from(dbFallback.saved_analyses.values());
    }catch(e){ return []; }
    all.sort((a,b)=>(b.updatedAt||b.created||0)-(a.updatedAt||a.created||0));
    return all;
  }
  async function renameNamedAnalysis(id,newName){
    const rec=await dbGet('saved_analyses',id);
    if(!rec) return false;
    rec.name=newName; rec.updatedAt=Date.now();
    await dbSet('saved_analyses',id,rec);
    return true;
  }
  async function deleteNamedAnalysis(id){
    await dbDelete('saved_analyses',id);
  }
  function analysisTreeSnapshot(){
    return JSON.parse(JSON.stringify(analysis.nodes||{}));
  }
  function analysisMoveCount(){
    const t=analysis.nodes||{};
    return Object.keys(t).filter(k=>k!=='root').length;
  }
  function applyLoadedIdentity(id,name){
    analysisLoadedId=id||null; analysisLoadedName=name||'';
    const input=$('analysisSaveNameInput'); if(input) input.value=analysisLoadedName;
    const overwrite=$('analysisOverwriteBtn'); if(overwrite) overwrite.hidden=!analysisLoadedId;
  }
  function clearLoadedIdentity(){
    analysisLoadedId=null; analysisLoadedName='';
    const overwrite=$('analysisOverwriteBtn'); if(overwrite) overwrite.hidden=true;
  }
  async function saveNamedAnalysis(overwrite){
    if(!analysis) return;
    const input=$('analysisSaveNameInput');
    const name=((input&&input.value)||'').trim()||analysisLoadedName||'';
    if(!name){ toast('Analiz için bir ad girin'); return; }
    const id=(overwrite&&analysisLoadedId)||'an:'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,7);
    const record={
      id:id,name:name,variant:analysis.variant||'standard',
      startFen:analysis.startFen,pgn:analysisToPGN(),
      tree:analysisTreeSnapshot(),currentNodeId:analysis.currentNodeId,idSeq:analysis.idSeq,
      moveCount:analysisMoveCount(),created:(await dbGet('saved_analyses',id))?.created||Date.now(),
      updatedAt:Date.now()
    };
    try{
      await saveNamedAnalysisRecord(record);
      applyLoadedIdentity(id,name);
      toast(overwrite&&analysisLoadedId?'Analiz güncellendi':'Analiz kaydedildi');
      renderSavedAnalyses();
    }catch(e){ toast('Kaydedilemedi'); }
  }
  function formatSavedDate(ts){
    try{ return new Date(ts||0).toLocaleString(); }catch(e){ return ''; }
  }
  async function loadSavedAnalysis(a){
    if(!a) return;
    const oldTree=a.tree&&a.tree.root?a.tree:null;
    await loadLiveFromMoves(a.moves||[],a.variant||'standard',a.startFen||a.fen||'',a.pgn||'',null,oldTree,a.currentNodeId,a.idSeq);
    applyLoadedIdentity(a.id,a.name);
    renderLiveBoard(); renderLiveMoves(); scheduleAnalysis();
    toast('Analiz yüklendi: '+a.name);
  }
  async function renderSavedAnalyses(){
    const host=$('savedAnalysesList'); if(!host) return;
    const all=await listNamedAnalyses();
    if(!all.length){ host.textContent='Henüz kayıtlı analiz yok'; return; }
    host.innerHTML='';
    all.forEach(a=>{
      const row=document.createElement('div'); row.className='hrow';
      row.style.gridTemplateColumns='1fr auto';
      const info=document.createElement('span');
      const count=a.moveCount!==undefined?a.moveCount:
        (a.tree?Object.keys(a.tree).filter(k=>k!=='root').length:((a.moves||[]).length));
      info.textContent=a.name+' · ['+(a.variant||'standard')+'] · '+count+' hamle · '+formatSavedDate(a.updatedAt||a.created);
      const actions=document.createElement('span');
      const load=document.createElement('button'); load.className='secondary small'; load.textContent='Yükle';
      load.onclick=()=>loadSavedAnalysis(a);
      const ren=document.createElement('button'); ren.className='secondary small'; ren.textContent='Ad Değiştir';
      ren.onclick=async()=>{
        const v=prompt('Yeni analiz adı:',a.name);
        if(!v||!v.trim()) return;
        if(await renameNamedAnalysis(a.id,v.trim())){
          if(analysisLoadedId===a.id) applyLoadedIdentity(a.id,v.trim());
          toast('Ad güncellendi'); renderSavedAnalyses();
        }else toast('Analiz bulunamadı');
      };
      const del=document.createElement('button'); del.className='secondary small'; del.textContent='Sil';
      del.onclick=async()=>{
        await deleteNamedAnalysis(a.id);
        if(analysisLoadedId===a.id) clearLoadedIdentity();
        toast('Analiz silindi'); renderSavedAnalyses();
      };
      actions.append(load,ren,del); row.append(info,actions); host.appendChild(row);
    });
  }

  function analysisIdxOf(sq){ return (sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8; }

  let analysisDrag=null, analysisSuppressClick=false;
  function cancelAnalysisDrag(){
    const drag=analysisDrag; analysisDrag=null;
    if(analysisBoard){ analysisBoard.style.touchAction=''; analysisBoard.classList.remove('dragging'); }
    if(drag&&drag.ghost) drag.ghost.remove();
    // A tap loses its implicit pointer capture after pointerup; only a real
    // drag may clear the tap-to-select selection.
    if(drag&&drag.moved){ analysisSelected=null; renderLiveBoard(); }
  }
  const analysisBoard=$('analysisBoard');
  if(analysisBoard){
    analysisBoard.addEventListener('click',e=>{
      if(analysisSuppressClick){ analysisSuppressClick=false; return; }
      const cell=e.target.closest('.sq'); if(!cell) return;
      handleAnalysisTap(cell.dataset.sq).catch(err=>toast((err&&err.message)||'Hamle hatası'));
    });
    analysisBoard.addEventListener('contextmenu',e=>{
      e.preventDefault(); cancelAnalysisDrag();
    });
    analysisBoard.addEventListener('pointerdown',e=>{
      if(analysisDrag) return;
      if(e.pointerType==='mouse'&&e.button!==0) return;
      const cell=e.target.closest('.sq'); if(!cell) return;
      const snap=analysisSnap(); if(!snap) return;
      const from=cell.dataset.sq, pc=snap.board[analysisIdxOf(from)]||0;
      const turn=(snap.fen.split(' ')[1]||'w');
      if((turn==='w')!==(pc>0)) return;
      if(!(snap.legalMoves||[]).some(m=>m.from===from)) return;
      analysisDrag={from:from,x:e.clientX,y:e.clientY,id:e.pointerId,moved:false,ghost:null};
      if(e.pointerType!=='mouse') analysisBoard.style.touchAction='none';
      // Preserve the square target of a plain click; capture only real drags.
    });
    analysisBoard.addEventListener('pointermove',e=>{
      if(!analysisDrag||e.pointerId!==analysisDrag.id) return;
      const dx=e.clientX-analysisDrag.x, dy=e.clientY-analysisDrag.y;
      if(!analysisDrag.moved&&Math.hypot(dx,dy)<6) return;
      if(!analysisDrag.moved){
        analysisDrag.moved=true;
        analysisBoard.classList.add('dragging');
        try{ analysisBoard.setPointerCapture(e.pointerId); }catch(err){}
        const snap=analysisSnap();
        const ghost=document.createElement('div'); ghost.className='drag-ghost';
        ghost.appendChild(makePieceEl(snap?snap.board[analysisIdxOf(analysisDrag.from)]||0:1));
        document.body.appendChild(ghost); analysisDrag.ghost=ghost;
      }
      analysisDrag.ghost.style.left=(e.clientX-26)+'px';
      analysisDrag.ghost.style.top=(e.clientY-26)+'px';
    });
    analysisBoard.addEventListener('pointerup',async e=>{
      if(!analysisDrag||e.pointerId!==analysisDrag.id) return;
      const drag=analysisDrag; analysisDrag=null; analysisBoard.style.touchAction=''; analysisBoard.classList.remove('dragging');
      try{ analysisBoard.releasePointerCapture(drag.id); }catch(err){}
      if(drag.ghost) drag.ghost.remove();
      if(!drag.moved) return;
      analysisSuppressClick=true;
      setTimeout(()=>{ analysisSuppressClick=false; },150);
      const under=document.elementFromPoint(e.clientX,e.clientY);
      const cell=under&&under.closest?under.closest('.sq'):null;
      if(cell&&cell.dataset.sq){
        const snap=analysisSnap();
        const src=snap?snap.board[analysisIdxOf(drag.from)]||0:0;
        const rank=parseInt(cell.dataset.sq.slice(1),10);
        const promo=Math.abs(src)===1&&(rank===1||rank===8)?'q':'';
        await analysisMove(drag.from,cell.dataset.sq,promo);
      }
    });
    analysisBoard.addEventListener('pointercancel',cancelAnalysisDrag);
    analysisBoard.addEventListener('lostpointercapture',cancelAnalysisDrag);
    window.addEventListener('blur',cancelAnalysisDrag);
    document.addEventListener('visibilitychange',()=>{ if(document.hidden) cancelAnalysisDrag(); });
  }

  function bindAnalysisControls(){
  on('analysisGraphBtn','click',buildEvalGraph);
  on('openingExplorerBtn','click',loadOpeningExplorer);
  on('mistakesReviewBtn','click',loadMistakesQueue);
    on('analysisFirstBtn','click',()=>analysisGoto('root'));
    on('analysisPrevBtn','click',analysisStepBack);
    on('analysisNextBtn','click',analysisStepForward);
    on('analysisLastBtn','click',analysisStepEnd);
    on('analysisResetBtn','click',()=>resetLiveAnalysis(analysis?analysis.variant:'standard'));
    on('analysisSettingsBtn','click',()=>{
      const p=$('analysisSettingsPanel'),b=$('analysisSettingsBtn'); if(!p) return;
      p.hidden=!p.hidden; if(b) b.setAttribute('aria-expanded',String(!p.hidden));
      if(!p.hidden) renderSavedAnalyses();
    });
    on('analysisArrows','change',e=>{ analysisArrows=parseInt(e.target.value,10)||0; applyArrowPreference(); });
    on('analysisFlipBtn','click',()=>{ analysisOrientation=analysisOrientation==='w'?'b':'w'; renderLiveBoard(); updateAnalysisEval(analysisLastEval.cp,analysisLastEval.mate); });
    on('analysisFlipCompactBtn','click',()=>{ analysisOrientation=analysisOrientation==='w'?'b':'w'; renderLiveBoard(); updateAnalysisEval(analysisLastEval.cp,analysisLastEval.mate); });
    on('analysisArrowsCycleBtn','click',()=>{ analysisArrows=(analysisArrows+1)%4; applyArrowPreference(); });
    on('analysisSoundBtn','click',toggleAnalysisSound);
    on('analysisSaveBtn','click',()=>saveNamedAnalysis(false));
    on('analysisOverwriteBtn','click',()=>saveNamedAnalysis(true));
    on('analysisNoteBtn','click',toggleAnalysisNoteEditor);
    on('analysisDeleteBtn','click',deleteAnalysisMove);
    on('analysisPromoteBtn','click',promoteAnalysisVariation);
    on('analysisNoteSaveBtn','click',saveAnalysisNote);
    on('analysisNoteCancelBtn','click',()=>{ analysisNoteEditorOpen=false; const ed=$('analysisNoteEditor'); if(ed) ed.hidden=true; });
    on('analysisNagClearBtn','click',()=>{
      analysisDraftNag='';
      const node=analysisCurrent();
      if(node&&node.id!=='root'){ node.nag=''; renderLiveMoves(); }
      syncNagButtons();
    });
    const ed=$('analysisNoteEditor');
    if(ed) ed.querySelectorAll('[data-nag]').forEach(btn=>{
      btn.addEventListener('click',()=>{
        const nag=btn.dataset.nag;
        analysisDraftNag=analysisDraftNag===nag?'':nag;
        const node=analysisCurrent();
        if(node&&node.id!=='root'){ node.nag=analysisDraftNag; renderLiveMoves(); }
        syncNagButtons();
      });
    });
    on('analysisPgnImportBtn','click',importAnalysisPGN);
    on('analysisPgnExportBtn','click',exportAnalysisPGN);
    const blindToggle=$('analysisBlindfoldToggle');
    if(blindToggle) blindToggle.addEventListener('change',()=>{
      if(window.GS&&window.GS.syncBlindfoldUI) window.GS.syncBlindfoldUI();
      renderAnalysisBlindfoldMoves();
    });
    const peekBtn=$('analysisPeekBtn');
    if(peekBtn) peekBtn.addEventListener('click',()=>{
      if(window.GS&&window.GS.peekBlindfold) window.GS.peekBlindfold();
      renderAnalysisBlindfoldMoves();
      setTimeout(renderAnalysisBlindfoldMoves,1600);
    });
  }
  async function initAnalysis(){
    if(!document.body||document.body.dataset.page!=='analysis') return;
    GS.mode='analysis';
    const main=$('game'); if(main) main.hidden=false;
    const panel=$('analysisView'); if(panel) panel.hidden=false;
    const menu=$('menuView'); if(menu) menu.hidden=true;
    const cycle=$('analysisArrowsCycleBtn'); if(cycle) cycle.textContent='Oklar: '+analysisArrows;
    bindAnalysisControls();
    await resetLiveAnalysis('standard');
    let handoff=null;
    try{ handoff=JSON.parse(sessionStorage.getItem('pendingAnalysisGame')||'null'); }catch(e){}
    if(handoff){
      const moves=(handoff.moves||[]).slice();
      if(moves.length||handoff.pgn||handoff.startFen||handoff.fen){
        const loaded=await loadLiveFromMoves(moves,handoff.variant||'standard',handoff.startFen||handoff.fen||'',handoff.pgn||'',null,null,null,null,handoff);
        if(loaded!==false){
          if(Number.isInteger(handoff.currentPly)) setAnalysisIndex(handoff.currentPly);
          else analysisStepEnd();
        }
      }
      try{ sessionStorage.removeItem('pendingAnalysisGame'); }catch(e){}
    }
    void buildEvalGraph();
  }
  function coachOutput(){ return $('coachOutput'); }
  function currentFen(){
    const snap=analysisSnap(); return snap&&snap.fen||'';
  }
  function showCoachPanel(text){
    const panel=$('coachPanel'), out=coachOutput();
    if(panel) panel.hidden=false;
    if(out) out.textContent=text||'Tahmini analiz sonucu yok.';
  }
  let coachWired=false;
  function wireCoach(){
    // initAnalysis and LiveAnalysis.start both enter here on some journeys;
    // binding once prevents duplicate requests from a single button click.
    if(coachWired) return;
    coachWired=true;
    on('coachThreatsBtn','click',async()=>{
      try{
        const d=await api('/api/coach/threats',{fen:currentFen(),variant:(analysis&&analysis.variant)||'standard'});
        showCoachPanel(d&&d.ok?((d.arrows||[]).map(a=>a.from+' → '+a.to+' ('+a.san+')').join(' · ')||d.noteTr):'Tehditler alınamadı');
        if(d&&d.ok&&window.GSBoard&&window.GSBoard.drawArrows){
          const svg=$('coachArrows');
          if(svg) window.GSBoard.drawArrows(svg,(d.arrows||[]).map(a=>({from:a.from,to:a.to,color:'#e8b04b'})));
        }
      }catch(e){ showCoachPanel('Sunucuya ulaşılamadı'); }
    });
    on('coachRefutationBtn','click',async()=>{
      try{
        const d=await api('/api/coach/refutation',{fen:currentFen(),variant:(analysis&&analysis.variant)||'standard'});
        showCoachPanel(d&&d.ok?((d.bestLine||[]).join(' · ')||d.noteTr):'Karşılık alınamadı');
      }catch(e){ showCoachPanel('Sunucuya ulaşılamadı'); }
    });
    on('coachTurningBtn','click',async()=>{
      try{
        const points=(evalGraphData||[]).map(p=>({ply:p.ply||0,evalCp:p.evalCp||0,mateIn:p.mateIn||0,depth:p.depth||0,san:p.san||'',color:p.color||''}));
        const d=await api('/api/coach/turning-points',{points:points});
        showCoachPanel(d&&d.ok?((d.estimates||[]).join(' · ')||d.noteTr):'Dönüm noktaları alınamadı');
      }catch(e){ showCoachPanel('Sunucuya ulaşılamadı'); }
    });
  }
  wireCoach();
  window.LiveAnalysis={start:()=>{ wireCoach(); void buildEvalGraph(); },
    current:analysisSnap,
    playUCI:(uci)=>analysisMove(String(uci).slice(0,2),String(uci).slice(2,4),String(uci).slice(4,5))};
  initAnalysis();
})();
