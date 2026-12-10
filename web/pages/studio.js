(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.studio=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS&&GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    const initialFen='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
    const state={tree:[],node:null,nodeIndex:-1,fen:initialFen,arrows:[],highlights:[],startFen:initialFen,variant:'standard',loadGeneration:0,boardSelected:null,boardLegal:[],boardLegalFen:''};
    const status=text=>{const el=$('studioStatus'); if(el) el.textContent=text||'';};
    function idxOf(sq){ return (sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8; }
    function renderBoard(fen){
      const host=$('studioBoard');
      if(!host||!GS.parseFENBoard||!GS.makePieceEl||!window.GSBoard||!window.GSBoard.renderSquares) return;
      const flat=GS.parseFENBoard(fen||state.fen||'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1');
      const targets=state.boardSelected?(state.boardLegal||[]).filter(m=>m.from===state.boardSelected).map(m=>m.to):[];
      window.GSBoard.renderSquares(host,flat,{selected:state.boardSelected||null,targets:targets},p=>GS.makePieceEl(p));
      if(window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(host,sq=>{ handleBoardSquare(sq).catch(()=>{}); });
      renderOverlays();
    }
    async function ensureBoardLegal(){
      if(state.boardLegalFen===state.fen&&(state.boardLegal||[]).length) return state.boardLegal;
      try{
        const d=await api('/api/analysis/move',{fen:state.fen,from:'',to:'',variant:state.variant||'standard'});
        if(d&&d.ok){ state.boardLegal=d.legalMoves||[]; state.boardLegalFen=state.fen; }
      }catch(e){ state.boardLegal=[]; }
      return state.boardLegal;
    }
    async function handleBoardSquare(sq){
      if(!sq) return;
      const flat=GS.parseFENBoard?GS.parseFENBoard(state.fen):[];
      const pc=flat[idxOf(sq)]||0;
      const turn=(String(state.fen||'').split(' ')[1]||'w');
      const mine=turn==='w'?pc>0:pc<0;
      if(state.boardSelected===null){
        if(!mine){ status(sq+' · taş yok veya rakibin taşı'); return; }
        await ensureBoardLegal();
        if(!(state.boardLegal||[]).some(m=>m.from===sq)){ status(sq+' · bu taşın hamlesi yok'); return; }
        state.boardSelected=sq; renderBoard(state.fen); return;
      }
      if(sq===state.boardSelected){ state.boardSelected=null; renderBoard(state.fen); return; }
      const from=state.boardSelected;
      if((state.boardLegal||[]).some(m=>m.from===from&&m.to===sq)){
        await playBoardMove(from,sq);
        return;
      }
      if(mine&&(state.boardLegal||[]).some(m=>m.from===sq)){ state.boardSelected=sq; renderBoard(state.fen); return; }
      state.boardSelected=null; renderBoard(state.fen);
    }
    function mainlineIndexOf(target){
      let node=state.tree[0], index=-1;
      while(node){ index++; if(node===target) return index; node=node.variations&&node.variations[0]; }
      return -1;
    }
    async function playBoardMove(from,to){
      if(!from||!to||from===to) return null;
      const flat=GS.parseFENBoard?GS.parseFENBoard(state.fen):[];
      const src=flat[idxOf(from)]||0;
      const rank=parseInt(String(to).slice(1),10);
      const promo=Math.abs(src)===1&&(rank===1||rank===8)?'q':'';
      let d=null;
      try{ d=await api('/api/analysis/move',{fen:state.fen,from:from,to:to,promo:promo,variant:state.variant||'standard'}); }
      catch(e){ status('Sunucuya ulaşılamadı'); return null; }
      if(!d||!d.ok){ status('Geçersiz hamle'); state.boardSelected=null; renderBoard(state.fen); return null; }
      const parent=state.node||null;
      let node={san:d.san||'',variations:[],nodeId:''};
      let isMainline=false;
      if(!parent){
        if(!state.tree.length){ state.tree.push(node); isMainline=true; }
        else if(state.tree[0]&&state.tree[0].san===node.san){ node=state.tree[0]; isMainline=true; }
        else{ state.tree.push(node); }
      }else if(parent.variations&&parent.variations[0]&&parent.variations[0].san===node.san){
        node=parent.variations[0]; isMainline=true;
      }else if(!parent.variations||!parent.variations.length){
        parent.variations=[node]; isMainline=true;
      }else{
        parent.sideVariations=parent.sideVariations||[];
        parent.sideVariations.push(node);
      }
      state.boardSelected=null; state.boardLegal=d.legalMoves||[]; state.boardLegalFen=d.fen||'';
      state.fen=d.fen;
      const fenEl=$('studioFen'); if(fenEl) fenEl.value=d.fen;
      const pgnEl=$('studioPgn');
      if(pgnEl&&isMainline) pgnEl.value=chainSAN(999).join(' ');
      renderTree();
      const index=mainlineIndexOf(node);
      if(isMainline&&index>=0){
        await selectNode(node,index);
      }else{
        renderBoard(d.fen);
        status('Yan varyant eklendi: '+(d.san||''));
        return d;
      }
      status('Hamle eklendi: '+(d.san||''));
      return d;
    }
    function renderOverlays(){
      const svg=$('studioArrowsOverlay');
      if(svg&&window.GSBoard&&window.GSBoard.drawArrows) window.GSBoard.drawArrows(svg,state.arrows);
      hostSquares().forEach(el=>{
        const sq=el.dataset.sq;
        el.classList.toggle('highlight',!!sq&&state.highlights.includes(sq));
      });
    }
    function hostSquares(){ const host=$('studioBoard'); return host?Array.from(host.querySelectorAll('[data-sq]')):[]; }
    function renderTree(){
      const host=$('studioTree'); if(!host) return;
      host.innerHTML='';
      const chain=[];
      let node=state.tree[0];
      while(node){ chain.push(node); node=node.variations&&node.variations[0]; }
      chain.forEach((n,index)=>{
        const el=document.createElement('button');
        el.type='button'; el.className=index===chain.length-1?'small':'secondary small';
        el.textContent=n.san||'?';
        el.addEventListener('click',()=>selectNode(n,index));
        host.appendChild(el);
      });
    }
    async function selectNode(node,index){
      const generation=++state.loadGeneration;
      state.boardSelected=null; state.boardLegal=[]; state.boardLegalFen='';
      state.node=node;state.nodeIndex=index;
      try{
        const d=await api('/api/analysis/move',{fen:state.startFen||state.fen,moves:chainSAN(index),variant:state.variant||'standard'});
        if(generation!==state.loadGeneration)return null;
        if(!d||!d.ok){status(d&&d.error||'Hamle uygulanamadı');return d;}
        state.fen=d.fen;state.variant=d.variant||state.variant;
        if($('studioFen'))$('studioFen').value=d.fen;
        renderBoard(d.fen);if(window.GSOpenings)window.GSOpenings.onStudioPosition(state);
        status('Düğüm: '+(node.nodeId||(index+1))+' · Sıra: '+(d.turn==='b'?'Siyah':'Beyaz'));
        return d;
      }catch(e){if(generation===state.loadGeneration)status('Sunucuya ulaşılamadı');}
      return null;
    }
    function chainSAN(index){
      const out=[]; let node=state.tree[0];
      for(let i=0;node&&i<=index;i++){ if(node.san) out.push(node.san); node=node.variations&&node.variations[0]; }
      return out;
    }
    async function load(){
      const generation=++state.loadGeneration;
      const fen=($('studioFen')&&$('studioFen').value||'').trim();
      const pgn=($('studioPgn')&&$('studioPgn').value||'').trim();
      try{
        const d=await api('/api/studio/parse',{fen:fen,pgn:pgn});
        if(generation!==state.loadGeneration)return null;
        if(!d||!d.ok){ status(d&&d.error||'İçe aktarma başarısız'); return d; }
        state.fen=d.fen;state.startFen=d.fen;state.tree=d.tree||[];state.arrows=[];state.highlights=[];
        state.boardSelected=null;state.boardLegal=[];state.boardLegalFen='';
        state.node=null;state.nodeIndex=-1;state.variant=d.variant||(d.info&&d.info.variant)||'standard';
        if($('studioFen'))$('studioFen').value=d.fen;
        renderBoard(d.fen);renderTree();status('Ağaç yüklendi · '+chainSAN(999).length+' hamle · Sıra: '+(d.fen.split(' ')[1]==='b'?'Siyah':'Beyaz'));
        if(window.GSOpenings)window.GSOpenings.onStudioPosition(state);
        return d;
      }catch(e){if(generation===state.loadGeneration)status('Sunucuya ulaşılamadı');}
      return null;
    }
    function addArrow(){
      const from=(($('studioArrowFrom')&&$('studioArrowFrom').value)||'').trim().toLowerCase();
      const to=(($('studioArrowTo')&&$('studioArrowTo').value)||'').trim().toLowerCase();
      if(!/^[a-h][1-8]$/.test(from)||!/^[a-h][1-8]$/.test(to)){ status('Geçersiz kare'); return; }
      state.arrows.push({from:from,to:to,color:'#e8b04b'}); renderOverlays(); status('Ok eklendi');
    }
    function addHighlight(){
      const sq=(($('studioHighlight')&&$('studioHighlight').value)||'').trim().toLowerCase();
      if(!/^[a-h][1-8]$/.test(sq)){ status('Geçersiz kare'); return; }
      if(!state.highlights.includes(sq)) state.highlights.push(sq);
      renderOverlays(); status('Kare vurgulandı');
    }
    function drawPNG(){
      const canvas=$('studioCanvas'); if(!canvas) return null;
      const ctx=canvas.getContext('2d');
      if(!ctx) return null;
      ctx.clearRect(0,0,800,800);ctx.fillStyle='#eeeed2';ctx.fillRect(0,0,800,800);
      for(let r=7;r>=0;r--)for(let f=0;f<8;f++){
        const x=f*100,y=(7-r)*100,sq=String.fromCharCode(97+f)+(r+1);
        if((r+f)%2===1){ctx.fillStyle='#769656';ctx.fillRect(x,y,100,100);}
        if(state.highlights.includes(sq)){ctx.fillStyle='rgba(246,246,105,.72)';ctx.fillRect(x,y,100,100);}
      }
      const flat=GS.parseFENBoard(state.fen||state.startFen),symbols={1:'♙',2:'♘',3:'♗',4:'♖',5:'♕',6:'♔','-1':'♟','-2':'♞','-3':'♝','-4':'♜','-5':'♛','-6':'♚'};
      ctx.textAlign='center';ctx.textBaseline='middle';ctx.font='76px "DejaVu Sans",sans-serif';ctx.lineWidth=3;
      for(let r=7;r>=0;r--)for(let f=0;f<8;f++){
        const pc=flat[r*8+f]||0;if(!pc)continue;
        const x=f*100+50,y=(7-r)*100+53,text=symbols[pc];
        ctx.strokeStyle=pc>0?'#171b23':'#f4f4f4';ctx.fillStyle=pc>0?'#fafafa':'#20242c';
        ctx.strokeText(text,x,y);ctx.fillText(text,x,y);
      }
      const point=sq=>({x:(sq.charCodeAt(0)-97)*100+50,y:(8-parseInt(sq[1],10))*100+50});
      state.arrows.forEach(a=>{
        if(!/^[a-h][1-8]$/.test(a.from)||!/^[a-h][1-8]$/.test(a.to))return;
        const from=point(a.from),to=point(a.to),angle=Math.atan2(to.y-from.y,to.x-from.x);
        ctx.strokeStyle=a.color||'#e8b04b';ctx.fillStyle=ctx.strokeStyle;ctx.lineWidth=12;ctx.globalAlpha=.82;ctx.beginPath();ctx.moveTo(from.x,from.y);ctx.lineTo(to.x,to.y);ctx.stroke();
        ctx.beginPath();ctx.moveTo(to.x,to.y);ctx.lineTo(to.x-28*Math.cos(angle-.55),to.y-28*Math.sin(angle-.55));ctx.lineTo(to.x-28*Math.cos(angle+.55),to.y-28*Math.sin(angle+.55));ctx.closePath();ctx.fill();ctx.globalAlpha=1;
      });
      ctx.fillStyle='rgba(14,16,21,.78)';ctx.fillRect(0,770,800,30);ctx.fillStyle='#f2f4f7';ctx.font='16px sans-serif';ctx.textAlign='left';
      ctx.fillText('go-satranc · Sıra: '+((state.fen.split(' ')[1]||'w')==='b'?'Siyah':'Beyaz'),12,786);
      return canvas;
    }
    async function downloadPNG(){
      const canvas=drawPNG(); if(!canvas){ status('Canvas kullanılamıyor'); return; }
      const blob=await new Promise(resolve=>canvas.toBlob(resolve,'image/png'));
      if(!blob){ status('PNG üretilemedi'); return; }
      const url=URL.createObjectURL(blob);
      const a=document.createElement('a'); a.href=url; a.download='satranc-diagram.png'; a.click();
      setTimeout(()=>URL.revokeObjectURL(url),1000);
      status('PNG indirildi');
    }
    async function copyPNG(){
      const canvas=drawPNG(); if(!canvas||!navigator.clipboard||!window.ClipboardItem){ status('Pano görseli desteklenmiyor'); return; }
      try{
        const blob=await new Promise(resolve=>canvas.toBlob(resolve,'image/png'));
        await navigator.clipboard.write([new ClipboardItem({'image/png':blob})]);
        status('Görsel panoya kopyalandı');
      }catch(e){ status('Pano izni yok'); }
    }
    async function copyText(value,label){
      try{ await navigator.clipboard.writeText(value||''); status(label+' kopyalandı'); }
      catch(e){ status('Kopyalama başarısız'); }
    }
    function openInAnalysis(){
      try{
        const moves=chainSAN(999);
        sessionStorage.setItem('pendingAnalysisGame',JSON.stringify({
          moves:moves,variant:state.variant||'standard',startFen:state.startFen||state.fen||'',pgn:($('studioPgn')&&$('studioPgn').value)||'',
          currentPly:state.nodeIndex>=0?state.nodeIndex+1:0,whiteName:'Beyaz',blackName:'Siyah'
        }));
        window.location.href='/analysis';
      }catch(e){ status('Analize aktarılamadı'); }
    }
    function playPosition(){
      try{
        sessionStorage.setItem('pendingPlayGame',JSON.stringify({fen:state.fen||state.startFen,variant:state.variant||'standard',side:(state.fen.split(' ')[1]||'w')}));
        window.location.href='/';
      }catch(e){status('Oyuna aktarılamadı');}
    }
    const studioBoardEl=$('studioBoard');
    if(studioBoardEl){
      studioBoardEl.addEventListener('click',e=>{
        const cell=e.target&&e.target.closest?e.target.closest('[data-sq]'):null;
        if(cell&&studioBoardEl.contains(cell)) handleBoardSquare(cell.dataset.sq).catch(()=>{});
      });
      if(window.GSBoard&&window.GSBoard.enableDragDrop){
        window.GSBoard.enableDragDrop(studioBoardEl,{
          canDrag:sq=>{
            const flat=GS.parseFENBoard?GS.parseFENBoard(state.fen):[];
            const pc=flat[idxOf(sq)]||0;
            const turn=(String(state.fen||'').split(' ')[1]||'w');
            return turn==='w'?pc>0:pc<0;
          },
          makeGhost:sq=>{
            const flat=GS.parseFENBoard?GS.parseFENBoard(state.fen):[];
            const pc=flat[idxOf(sq)]||0;
            return pc&&GS.makePieceEl?GS.makePieceEl(pc):null;
          },
          onDragStart:from=>{
            state.boardSelected=from;
            ensureBoardLegal().then(()=>renderBoard(state.fen)).catch(()=>{});
          },
          onDrop:(from,to)=>playBoardMove(from,to),
          onCancel:()=>{ state.boardSelected=null; renderBoard(state.fen); }
        });
      }
    }
    const wire=(id,fn)=>{const el=$(id); if(el) el.addEventListener('click',fn);};
    wire('studioImportBtn',load);
    wire('studioArrowBtn',addArrow);
    wire('studioHighlightBtn',addHighlight);
    wire('studioPngBtn',downloadPNG);
    wire('studioClipboardPngBtn',copyPNG);
    wire('studioAnalyzeBtn',openInAnalysis);
    wire('studioPlayBtn',playPosition);
    wire('studioCopyPgnBtn',()=>copyText($('studioPgn')&&$('studioPgn').value,'PGN'));
    wire('studioCopyFenBtn',()=>copyText(state.fen,'FEN'));
    const result={load:load,selectNode:selectNode,addArrow:addArrow,addHighlight:addHighlight,drawPNG:drawPNG,openInAnalysis:openInAnalysis,playPosition:playPosition,handleBoardSquare:handleBoardSquare,playBoardMove:playBoardMove,state:state};
    window.GSStudio=result;
    renderBoard(state.fen);
    if(window.GSOpenings)window.GSOpenings.onStudioPosition(state);
    return result;
  };
  if((document.body&&document.body.dataset.page)==='studio') pages.studio();
})();
