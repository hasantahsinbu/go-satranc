(function(){
  const GS=window.GS;
  if(!GS) return;
  const {$,api,toast,on,parseFENBoard,makePieceEl}=GS;
  const formatSanTR=(window.GSCore&&window.GSCore.formatSanTR)||GS.formatSanTR||(san=>String(san==null?'':san));
  const boardHost=$('endgameBoard');
  if(!boardHost||!window.GSBoard) return;
  let drills=[], drill=null, fen='', plays=[], legal=[], selected=null, lastMove=null;
  let orientation='w';

  function idxOf(sq){ return (sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8; }
  function goalLabel(goal){
    return {mate:'Şah Mat',promote:'Terfi',reachCenter:'Merkeze Ulaş',explode:'Patlama',thirdCheck:'Üçüncü Şah'}[goal]||goal;
  }
  function render(){
    const board=parseFENBoard(fen);
    const targets=selected?legal.filter(m=>m.from===selected).map(m=>m.to):[];
    window.GSBoard.renderSquares(boardHost,board,{
      orientation:orientation,selected:selected,targets:targets,lastMove:lastMove
    },makePieceEl);
    if(window.GSBoard.drawArrows) window.GSBoard.drawArrows($('endgameOverlay'),[],orientation);
    const top=$('endgameTopLabel'),bottom=$('endgameBottomLabel');
    if(top) top.textContent=orientation==='b'?'Beyaz':'Siyah';
    if(bottom) bottom.textContent=orientation==='b'?'Siyah':'Beyaz';
    const host=$('endgameMoves');
    if(host){
      host.innerHTML='';
      plays.forEach((m,i)=>{
        const cell=document.createElement('span'); cell.className='move-cell';
        cell.textContent=(i%2===0?Math.floor(i/2)+1+'. ':'')+formatSanTR(m.san||m.uci||'');
        host.appendChild(cell);
      });
    }
  }
  function startDrill(index){
    if(!drills.length) return;
    drill=drills[index%drills.length];
    fen=drill.fen||''; plays=[]; legal=[]; selected=null; lastMove=null;
    const goal=$('endgameGoal'); if(goal) goal.textContent=goalLabel(drill.goal);
    const hint=$('endgameHint'); if(hint) hint.textContent=drill.hint||'';
    const status=$('endgameStatus'); if(status) status.textContent=(drill.variant||'standard')+' · '+(drill.rating||'');
    const result=$('endgameResult'); if(result) result.textContent='';
    render();
    probeTablebase(fen);
  }
  function tablebaseLabel(tb){
    if(!tb||!tb.supported) return '';
    if(!tb.proven) return 'Tablebase: hesaplanıyor…';
    const wdl=tb.wdl>0?'Kazanır':tb.wdl<0?'Kaybeder':'Berabere';
    return 'Tablebase: '+wdl+(tb.wdl!==0&&tb.dtmMoves?' · Mat '+tb.dtmMoves:'');
  }
  let tbToken=0;
  async function probeTablebase(fenNow){
    if(!fenNow||drill.variant!=='standard') return;
    const token=++tbToken;
    try{
      const d=await api('/api/tablebase/probe',{fen:fenNow,timeoutMs:600});
      if(token!==tbToken) return;
      const hint=$('endgameHint'); if(hint&&d&&d.supported) hint.textContent=(drill.hint||'')+' · '+tablebaseLabel(d);
    }catch(e){}
  }
  async function loadDrills(){
    const select=$('endgameVariant');
    const variant=select?select.value:'standard';
    try{
      const data=await api('/api/endgame/drills?variant='+encodeURIComponent(variant));
      drills=(data&&data.drills)||[];
      if(drills.length) startDrill(0);
      else{
        const result=$('endgameResult'); if(result) result.textContent='Bu varyant için ders yok';
        fen=''; render();
      }
    }catch(e){ toast('Dersler yüklenemedi'); }
  }
  async function ensureLegal(){
    try{
      const d=await api('/api/analysis/move',{fen:fen,from:'',to:'',variant:drill.variant});
      legal=(d&&d.legalMoves)||[];
    }catch(e){ legal=[]; }
    return legal;
  }
  async function submitMove(from,to){
    const rank=parseInt(to[1],10);
    const src=parseFENBoard(fen)[idxOf(from)]||0;
    const promo=Math.abs(src)===1&&(rank===1||rank===8)?'q':'';
    try{
      const d=await api('/api/analysis/move',{
        fen:fen,from:from,to:to,promo:promo,variant:drill.variant
      });
      if(!d||!d.ok){ toast('Geçersiz hamle'); selected=null; render(); return; }
      plays.push({uci:d.uci||'',san:d.san||''});
      fen=d.fen; lastMove={from:from,to:to}; selected=null; legal=[]; render();
    }catch(e){ toast('Hamle uygulanamadı'); selected=null; render(); }
  }
  async function tap(sq){
    if(!drill||!fen) return;
    if(selected===null){
      const pc=parseFENBoard(fen)[idxOf(sq)]||0;
      const turn=(fen.split(' ')[1]||'w');
      if((turn==='w')!==(pc>0)) return;
      await ensureLegal();
      if(!legal.some(m=>m.from===sq)) return;
      selected=sq; render(); return;
    }
    if(sq===selected){ selected=null; render(); return; }
    const target=legal.find(m=>m.from===selected&&m.to===sq);
    if(!target){ selected=null; render(); return; }
    const from=selected;
    selected=null;
    await submitMove(from,sq);
  }
  async function checkSolution(){
    if(!drill) return;
    try{
      const d=await api('/api/endgame/verify',{id:drill.id,moves:plays.map(p=>p.uci)});
      const result=$('endgameResult');
      const text=d&&d.solved?'Çözüldü ✓':((d&&d.message||'Kontrol edilemedi')+(d&&d.solution?' · '+d.solution:''));
      if(result) result.textContent=text;
      if(d&&d.solved) toast('Ders tamamlandı');
    }catch(e){ toast('Kontrol başarısız'); }
  }
  boardHost.addEventListener('click',e=>{
    const cell=e.target.closest('.sq');
    if(cell&&cell.dataset.sq) tap(cell.dataset.sq).catch(err=>toast((err&&err.message)||'Hamle hatası'));
  });
  if(window.GSBoard&&window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(boardHost,sq=>tap(sq).catch(err=>toast((err&&err.message)||'Hamle hatası')));
  if(window.GSBoard&&window.GSBoard.enableDragDrop){
    window.GSBoard.enableDragDrop(boardHost,{
      canDrag:sq=>{
        if(!drill||!fen) return false;
        const pc=parseFENBoard(fen)[idxOf(sq)]||0;
        const turn=(fen.split(' ')[1]||'w');
        return (turn==='w')===(pc>0);
      },
      makeGhost:sq=>{
        const pc=parseFENBoard(fen)[idxOf(sq)]||0;
        return pc?makePieceEl(pc):null;
      },
      onDragStart:from=>{
        selected=from;
        ensureLegal().then(()=>render()).catch(()=>{});
      },
      onDrop:(from,to)=>{
        if(from===to){ selected=null; render(); return Promise.resolve(); }
        selected=null;
        return submitMove(from,to);
      },
      onCancel:()=>{ selected=null; render(); }
    });
  }
  on('endgameNextBtn','click',()=>startDrill(Math.floor(Math.random()*drills.length)));
  on('endgameResetBtn','click',()=>startDrill(Math.max(0,drills.indexOf(drill))));
  on('endgameCheckBtn','click',checkSolution);
  on('endgameVariant','change',loadDrills);
  loadDrills();
})();
