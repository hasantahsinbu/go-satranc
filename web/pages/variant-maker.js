(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const state={width:8,height:8,rows:[],selected:'',erase:false,shareCode:'',gameId:'',gameRows:[],gameFrom:null,legal:[]};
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
      selected:null,onSquare:(f,r)=>{
        if(state.erase){ state.rows[r][f]=''; }
        else if(state.selected){ state.rows[r][f]=state.selected; }
        else return;
        $('variantFen').value=window.GSBoardCustom.toFEN(state.rows,state.width,state.height,restOfFEN());
        renderEditor();
      }});
  }
  function restOfFEN(){ const parts=($('variantFen').value||'').trim().split(/\s+/); return parts.length>=2?parts.slice(1).join(' '):'w - - 0 1'; }
  function renderPalette(){
    const host=$('variantPalette'); if(!host)return; host.textContent='';
    ['K','Q','R','B','N','P','A','C','M','H'].forEach(code=>{
      const b=document.createElement('button'); b.type='button'; b.className='palette-piece small secondary';
      const NAMES={K:'Beyaz şah',Q:'Beyaz vezir',R:'Beyaz kale',B:'Beyaz fil',N:'Beyaz at',P:'Beyaz piyon',A:'Beyaz başpiskopos',C:'Beyaz şansölye',M:'Beyaz amazon',H:'Beyaz gece binicisi'};
      b.textContent=code; b.setAttribute('aria-label',(NAMES[code]||code)+' taşı seç');
      b.addEventListener('click',()=>{ state.selected=code; state.erase=false; host.querySelectorAll('.palette-piece').forEach(x=>x.classList.remove('active')); b.classList.add('active'); });
      host.appendChild(b);
    });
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
    state.gameRows=rows; state.gameId=st.gameId||state.gameId; state.legal=st.legalMoves||[];
    $('variantTurn').textContent=(st.status==='finished'?'Oyun bitti: '+(st.resultReason||'sonuç'):(st.turn==='white'?'Sıra beyazda':'Sıra siyahta'))+' · '+state.legal.length+' yasal hamle';
    window.GSBoardCustom.render($('variantGameBoard'),{width:w,height:h,board:rows,onSquare:(f,r)=>{
      if(state.gameId&&st.status==='finished')return;
      const name=String.fromCharCode(97+f)+(r+1);
      if(!state.gameFrom){ state.gameFrom=name; return; }
      const from=state.gameFrom; state.gameFrom=null;
      const promo='q';
      window.GS.api('/api/variant-game/move',{gameId:state.gameId,from,to:name,promo}).then(res=>{
        if(res&&res.ok){ renderGame(res); if(res.pgn) $('variantMoveList').textContent=res.pgn; }
        else setStatus((res&&res.error)||'Hamle reddedildi',true);
      }).catch(()=>setStatus('Hamle gönderilemedi',true));
    }});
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
    $('variantEraseBtn').addEventListener('click',()=>{ state.erase=true; state.selected=''; });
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
    $('variantNewBtn').addEventListener('click',()=>{ state.gameId='';state.gameFrom=null;state.legal=[]; $('variantGameBoard').textContent=''; $('variantTurn').textContent='Yeni oyun bekleniyor.'; $('variantMoveList').textContent=''; });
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
      $('variantFen').value=defaultFEN(8,8); loadFEN($('variantFen').value);
    }
  }
  pages.variantMaker=init; pages['variant-maker']=init;
  if(document.body&&document.body.dataset.page==='variant-maker') init();
})();
