(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const state={width:8,height:8,rows:[],selected:'',erase:false,shareCode:'',gameId:'',gameRows:[],gameFrom:null,legal:[],turnSide:'white',lastStatus:'',gameWidth:8,gameHeight:8,lastPaintSq:''};
  const fairyPieces=[
    {code:'A',name:'Başpiskopos',value:760,movement:[{kind:'rider',dirs:['diag']},{kind:'leaper',offsets:[[1,2],[2,1],[2,-1],[1,-2],[-1,-2],[-2,-1],[-2,1],[-1,2]]}]},
    {code:'C',name:'Şansölye',value:860,movement:[{kind:'rider',dirs:['ortho']},{kind:'leaper',offsets:[[1,2],[2,1],[2,-1],[1,-2],[-1,-2],[-2,-1],[-2,1],[-1,2]]}]},
    {code:'M',name:'Amazon',value:1300,movement:[{kind:'rider',dirs:['all']},{kind:'leaper',offsets:[[1,2],[2,1],[2,-1],[1,-2],[-1,-2],[-2,-1],[-2,1],[-1,2]]}]},
    {code:'H',name:'Gece Binicisi',value:520,movement:[{kind:'nightrider'}]}
  ];
  function setStatus(text,isError){ const el=$('variantStatus'); if(!el)return; el.textContent=text; el.classList.toggle('error',!!isError); }
  function dims(){ return [parseInt($('variantWidth').value,10)||8,parseInt($('variantHeight').value,10)||8]; }
  function defaultFEN(w,h){
    const empty=()=>Array(w).fill('');
    const rows=Array.from({length:h},empty);
    const back=w===6?['r','','','','k','r']:w===10?['r','','','k','','','','r','','']:['r','n','b','q','k','b','n','r'];
    // A symmetric 10-wide back rank keeps both rooks and the king legal.
    if(w===10) back.splice(0,w,'r','n','b','q','k','b','n','r','r','r');
    if(w===6) back.splice(0,w,'r','n','b','q','k','r');
    rows[h-1]=back.slice(0,w);
    rows[0]=back.slice(0,w).map(c=>c?c.toUpperCase():'');
    for(let f=0;f<w;f++){ rows[h-2][f]='p'; rows[1][f]='P'; }
    return window.GSBoardCustom.toFEN(rows,w,h,'w - - 0 1');
  }
  function loadFEN(fen){
    const [w,h]=dims();
    state.width=w; state.height=h;
    state.rows=window.GSBoardCustom.parseFEN(fen,w,h);
    renderEditor();
  }
  function renderEditor(){
    window.GSBoardCustom.render($('variantBoard'),{width:state.width,height:state.height,board:state.rows,
      selected:null,onSquare:(f,r)=>{ state.lastPaintSq=''; placeEditorAt(f,r); }});
  }
  function restOfFEN(){ const parts=($('variantFen').value||'').trim().split(/\s+/); return parts.length>=2?parts.slice(1).join(' '):'w - - 0 1'; }
  function renderPalette(){
    const host=$('variantPalette'); if(!host)return; host.textContent='';
    ['K','Q','R','B','N','P','A','C','M','H'].forEach(code=>{
      const b=document.createElement('button'); b.type='button'; b.className='palette-piece small secondary';
      const NAMES={K:'Beyaz şah',Q:'Beyaz vezir',R:'Beyaz kale',B:'Beyaz fil',N:'Beyaz at',P:'Beyaz piyon',A:'Beyaz başpiskopos',C:'Beyaz şansölye',M:'Beyaz amazon',H:'Beyaz gece binicisi'};
      b.textContent=code; b.setAttribute('aria-label',(NAMES[code]||code)+' taşı seç');
      b.setAttribute('aria-pressed','false');
      b.addEventListener('click',()=>{ state.selected=code; state.erase=false; state.lastPaintSq='';
        host.querySelectorAll('.palette-piece').forEach(x=>{ x.classList.remove('active'); x.setAttribute('aria-pressed','false'); });
        b.classList.add('active'); b.setAttribute('aria-pressed','true');
        const eraseBtn=$('variantEraseBtn'); if(eraseBtn) eraseBtn.setAttribute('aria-pressed','false');
      });
      host.appendChild(b);
    });
  }
  function sqNameOf(f,r){ return String.fromCharCode(97+f)+(r+1); }
  function parseSqName(name){ return {file:name.charCodeAt(0)-97, rank:parseInt(name.slice(1),10)-1}; }
  function placeEditorAt(f,r){
    if(!state.selected&&!state.erase) return;
    const key=sqNameOf(f,r);
    if(state.lastPaintSq===key) return;
    state.lastPaintSq=key;
    state.rows[r][f]=state.erase?'':state.selected;
    $('variantFen').value=window.GSBoardCustom.toFEN(state.rows,state.width,state.height,restOfFEN());
    renderEditor();
  }
  function ghostText(code){
    const span=document.createElement('span');
    span.textContent=code||'×';
    span.style.cssText='font-size:34px;line-height:52px;text-align:center;display:block';
    return span;
  }
  function spec(){
    const [w,h]=dims();
    return {schemaVersion:1,name:($('variantName').value||'Özel Varyant').trim(),
      board:{width:w,height:h},pieces:fairyPieces,startFEN:($('variantFen').value||'').trim(),
      winConditions:[{type:'checkmate'}],
      drawConditions:[{type:'stalemate'},{type:'insufficientMaterial'},{type:'fiftyMove'},{type:'threefoldRepetition'}],
      castling:{enabled:false},promotion:{enabled:true,ranks:[h],pieces:['Q','R','B','N','A','C','M','H']},drop:false};
  }
  function renderGame(st){
    if(!st||!st.board)return;
    const w=st.width||8,h=st.height||8;
    const rows=Array.from({length:h},()=>Array(w).fill(''));
    const glyphInv={1:'P',2:'N',3:'B',4:'R',5:'Q',6:'K',7:'A',8:'C',9:'M',10:'H'};
    st.board.forEach((v,i)=>{ const f=i%w,r=Math.floor(i/w); if(!v)return; const letter=glyphInv[Math.abs(v)]||''; rows[r][f]=v>0?letter:letter.toLowerCase(); });
    state.gameRows=rows; state.gameWidth=w; state.gameHeight=h;
    state.gameId=st.gameId||state.gameId; state.legal=st.legalMoves||[];
    state.turnSide=st.turn==='black'?'black':'white'; state.lastStatus=st.status||'';
    $('variantTurn').textContent=(st.status==='finished'?'Oyun bitti: '+(st.resultReason||'sonuç'):(st.turn==='white'?'Sıra beyazda':'Sıra siyahta'))+' · '+state.legal.length+' yasal hamle';
    const selected=state.gameFrom?parseSqName(state.gameFrom):null;
    window.GSBoardCustom.render($('variantGameBoard'),{width:w,height:h,board:rows,selected:selected,onSquare:(f,r)=>gameSquare(sqNameOf(f,r))});
  }
  function rerenderGame(){
    const host=$('variantGameBoard');
    if(!host||!state.gameRows.length) return;
    const selected=state.gameFrom?parseSqName(state.gameFrom):null;
    window.GSBoardCustom.render(host,{width:state.gameWidth,height:state.gameHeight,board:state.gameRows,selected:selected,onSquare:(f,r)=>gameSquare(sqNameOf(f,r))});
  }
  function legalUci(move){
    if(typeof move==='string') return move;
    if(move&&move.from&&move.to) return move.from+move.to+(move.promo||move.promotion||'');
    return '';
  }
  function gameSquare(name){
    if(!state.gameId||state.lastStatus==='finished') return;
    const legalFromHere=state.legal.some(m=>legalUci(m).slice(0,2)===name);
    if(!state.gameFrom){
      if(legalFromHere){ state.gameFrom=name; rerenderGame(); }
      else setStatus('Bu kareden yasal hamle yok. Sırası gelen taşın karesini seçin.',true);
      return;
    }
    if(name===state.gameFrom){ state.gameFrom=null; rerenderGame(); return; }
    const from=state.gameFrom;
    const moveUci=legalUci(state.legal.find(m=>legalUci(m).slice(0,4)===from+name));
    if(!moveUci){
      if(legalFromHere){ state.gameFrom=name; }
      else{ state.gameFrom=null; setStatus('Yasal olmayan hamle. Önce bir taş, sonra varış karesi seçin.',true); }
      rerenderGame();
      return;
    }
    state.gameFrom=null;
    const promo=moveUci.length>4?moveUci[4]:'q';
    window.GS.api('/api/variant-game/move',{gameId:state.gameId,from:from,to:name,promo:promo}).then(res=>{
      if(res&&res.ok){ renderGame(res); if(res.pgn) $('variantMoveList').textContent=res.pgn; }
      else setStatus((res&&res.error)||'Hamle reddedildi',true);
    }).catch(()=>setStatus('Hamle gönderilemedi',true));
  }
  function saveVariant(){
    return window.GS.api('/api/variant/create',{spec:spec(),public:true}).then(res=>{
      if(!res||!res.ok) throw new Error((res&&res.error)||'Kaydedilemedi');
      state.shareCode=res.shareCode||''; $('variantFenOut').value=state.shareCode;
      setStatus('Varyant kaydedildi.',false); return res;
    });
  }
  function init(){
    renderPalette();
    $('variantEraseBtn').setAttribute('aria-pressed','false');
    $('variantEraseBtn').addEventListener('click',()=>{
      state.erase=true; state.selected=''; state.lastPaintSq='';
      const host=$('variantPalette');
      if(host) host.querySelectorAll('.palette-piece').forEach(x=>{ x.classList.remove('active'); x.setAttribute('aria-pressed','false'); });
      $('variantEraseBtn').setAttribute('aria-pressed','true');
    });
    if(window.GSBoard&&window.GSBoard.enableDragDrop){
      window.GSBoard.enableDragDrop($('variantBoard'),{
        canDrag:()=>!!(state.selected||state.erase),
        makeGhost:()=>ghostText(state.erase?'':state.selected),
        onDrop:(from,to)=>{ const p=parseSqName(to); placeEditorAt(p.file,p.rank); },
        onDragMove:sq=>{ const p=parseSqName(sq); placeEditorAt(p.file,p.rank); },
        onCancel:()=>{ state.lastPaintSq=''; }
      });
      window.GSBoard.enableDragDrop($('variantGameBoard'),{
        canDrag:sq=>{
          if(!state.gameId||state.lastStatus==='finished') return false;
          const p=parseSqName(sq);
          const code=state.gameRows[p.rank]&&state.gameRows[p.rank][p.file];
          if(!code) return false;
          return state.turnSide==='white'?code===code.toUpperCase():code===code.toLowerCase();
        },
        makeGhost:sq=>{
          const p=parseSqName(sq);
          const code=state.gameRows[p.rank]&&state.gameRows[p.rank][p.file];
          return ghostText(code||'');
        },
        onDragStart:from=>{ state.gameFrom=from; rerenderGame(); },
        onDrop:(from,to)=>{ state.gameFrom=from; gameSquare(to); },
        onCancel:()=>{ if(state.gameFrom){ state.gameFrom=null; rerenderGame(); } }
      });
    }
    ['variantWidth','variantHeight'].forEach(id=>$(id).addEventListener('change',()=>{ const [w,h]=dims(); $('variantFen').value=defaultFEN(w,h); loadFEN($('variantFen').value); }));
    $('variantFen').addEventListener('change',()=>loadFEN($('variantFen').value));
    $('variantValidateBtn').addEventListener('click',()=>{
      window.GS.api('/api/variant/validate',{spec:spec()}).then(res=>{
        if(res&&res.ok){ setStatus('FEN ve hareket tanımları geçerli.',false); if(res.normalized)$('variantFenOut').value=res.normalized; }
        else setStatus(((res&&res.errors)||['Doğrulanamadı']).join(' · '),true);
      }).catch(()=>setStatus('Doğrulama isteği başarısız',true));
    });
    $('variantSaveBtn').addEventListener('click',()=>saveVariant().catch(e=>setStatus(e.message,true)));
    $('variantShareBtn').addEventListener('click',()=>{
      window.GS.api('/api/variant/encode',{spec:spec()}).then(res=>{
        if(res&&res.ok){ state.shareCode=res.shareCode; $('variantFenOut').value=res.shareCode; setStatus('Paylaşım kodu hazır.',false); }
        else setStatus('Kod üretilemedi',true);
      }).catch(()=>setStatus('Kod isteği başarısız',true));
    });
    $('variantCopyBtn').addEventListener('click',()=>{
      const code=state.shareCode||$('variantFenOut').value;
      if(!code){ setStatus('Önce paylaşım kodu üretin.',true); return; }
      const url=location.origin+'/variant-maker?code='+encodeURIComponent(code);
      if(navigator.clipboard&&navigator.clipboard.writeText) navigator.clipboard.writeText(url).then(()=>setStatus('Bağlantı kopyalandı.',false)).catch(()=>setStatus(url,false));
      else setStatus(url,false);
    });
    $('variantPlayBtn').addEventListener('click',()=>{
      const start=state.shareCode?Promise.resolve({shareCode:state.shareCode}):saveVariant();
      start.then(res=>{
        const body={shareCode:res.shareCode||state.shareCode,side:$('variantSide').value,difficulty:$('variantDifficulty').value,timeControl:'unlimited'};
        return window.GS.api('/api/variant-game/new',body);
      }).then(res=>{
        if(res&&res.ok){ renderGame(res); setStatus('Oyun başladı. Taşlara tıklayarak hamle yapın.',false); }
        else setStatus((res&&res.error)||'Oyun başlatılamadı',true);
      }).catch(e=>setStatus(e.message||'Oyun isteği başarısız',true));
    });
    $('variantNewBtn').addEventListener('click',()=>{ state.gameId='';state.gameFrom=null;state.legal=[];state.lastStatus='';state.gameRows=[]; $('variantGameBoard').textContent=''; $('variantTurn').textContent='Yeni oyun bekleniyor.'; $('variantMoveList').textContent=''; });
    $('variantReportBtn').addEventListener('click',()=>{
      if(!state.gameId){ setStatus('Önce bir oyun başlatın.',true); return; }
      location.href='/report?variantGameId='+encodeURIComponent(state.gameId);
    });
    const params=new URLSearchParams(location.search);
    const code=params.get('code');
    if(code){
      window.GS.api('/api/variant/decode',{code}).then(res=>{
        if(res&&res.ok&&res.normalized){
          try{ const obj=JSON.parse(res.normalized); $('variantName').value=obj.name||'Varyant'; $('variantWidth').value=String(obj.board.width); $('variantHeight').value=String(obj.board.height); $('variantFen').value=obj.startFEN; state.shareCode=code; $('variantFenOut').value=code; loadFEN(obj.startFEN); setStatus('Paylaşılan varyant yüklendi.',false); return; }catch(e){}
        }
        setStatus('Paylaşım kodu açılamadı',true);
      }).catch(()=>setStatus('Paylaşım kodu isteği başarısız',true));
    }else{
      // The "10x8 Fairy War" preset is 10 files by 8 ranks: keep the name,
      // the selectors and the generated FEN in sync from the first paint.
      $('variantWidth').value='10'; $('variantHeight').value='8';
      $('variantFen').value=defaultFEN(10,8); loadFEN($('variantFen').value);
    }
  }
  pages.variantMaker=init; pages['variant-maker']=init;
  if(document.body&&document.body.dataset.page==='variant-maker') init();
})();
