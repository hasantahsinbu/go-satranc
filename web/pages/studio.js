(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.studio=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS&&GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    const state={tree:[],node:null,fen:'',arrows:[],highlights:[],startFen:''};
    const status=text=>{const el=$('studioStatus'); if(el) el.textContent=text||'';};
    function renderBoard(fen){
      const host=$('studioBoard');
      if(!host||!GS.parseFENBoard||!GS.makePieceEl||!window.GSBoard||!window.GSBoard.renderSquares) return;
      const flat=GS.parseFENBoard(fen||state.fen||'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1');
      window.GSBoard.renderSquares(host,flat,{},p=>GS.makePieceEl(p));
      renderOverlays();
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
      state.node=node;
      try{
        const d=await api('/api/analysis/move',{fen:state.startFen||state.fen,moves:chainSAN(index)});
        if(d&&d.ok&&d.fen){ state.fen=d.fen; renderBoard(d.fen); if(window.GSOpenings) window.GSOpenings.onStudioPosition(state); }
      }catch(e){}
      status('Düğüm: '+(node.nodeId||(index+1)));
    }
    function chainSAN(index){
      const out=[]; let node=state.tree[0];
      for(let i=0;node&&i<=index;i++){ if(node.san) out.push(node.san); node=node.variations&&node.variations[0]; }
      return out;
    }
    async function load(){
      const fen=($('studioFen')&&$('studioFen').value||'').trim();
      const pgn=($('studioPgn')&&$('studioPgn').value||'').trim();
      try{
        const d=await api('/api/studio/parse',{fen:fen,pgn:pgn});
        if(!d||!d.ok){ status(d&&d.error||'İçe aktarma başarısız'); return d; }
        state.fen=d.fen; state.startFen=d.fen; state.tree=d.tree||[]; state.arrows=[]; state.highlights=[];
        if($('studioFen')) $('studioFen').value=d.fen;
        renderBoard(d.fen); renderTree(); status('Ağaç yüklendi · '+chainSAN(999).length+' hamle');
        if(window.GSOpenings) window.GSOpenings.onStudioPosition(state);
      }catch(e){ status('Sunucuya ulaşılamadı'); }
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
      ctx.fillStyle='#eeeed2'; ctx.fillRect(0,0,800,800);
      ctx.fillStyle='#769656';
      for(let r=0;r<8;r++) for(let f=0;f<8;f++) if((r+f)%2===1) ctx.fillRect(f*100,r*100,100,100);
      ctx.fillStyle='#1b1b1b'; ctx.font='20px sans-serif';
      ctx.fillText('go-satranc · '+(state.fen||'').slice(0,48),16,790);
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
        sessionStorage.setItem('pendingAnalysisGame',JSON.stringify({
          moves:[],variant:'standard',startFen:state.fen||'',pgn:($('studioPgn')&&$('studioPgn').value)||'',
          whiteName:'Beyaz',blackName:'Siyah',nodeId:state.node&&state.node.NodeID||''
        }));
        window.location.href='/analysis';
      }catch(e){ status('Analize aktarılamadı'); }
    }
    const wire=(id,fn)=>{const el=$(id); if(el) el.addEventListener('click',fn);};
    wire('studioImportBtn',load);
    wire('studioArrowBtn',addArrow);
    wire('studioHighlightBtn',addHighlight);
    wire('studioPngBtn',downloadPNG);
    wire('studioClipboardPngBtn',copyPNG);
    wire('studioAnalyzeBtn',openInAnalysis);
    wire('studioCopyPgnBtn',()=>copyText($('studioPgn')&&$('studioPgn').value,'PGN'));
    wire('studioCopyFenBtn',()=>copyText(state.fen,'FEN'));
    const result={load:load,addArrow:addArrow,addHighlight:addHighlight,drawPNG:drawPNG,openInAnalysis:openInAnalysis,state:state};
    window.GSStudio=result;
    return result;
  };
  if((document.body&&document.body.dataset.page)==='studio') pages.studio();
})();
