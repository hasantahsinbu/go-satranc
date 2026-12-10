(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.lessons=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    let current=null, step=0, attempted=false, boardSelected='', completed=false;
    function renderLessons(list){
      const host=$('lessonList'); if(!host) return;
      host.innerHTML='';
      list.forEach(lesson=>{
        const b=document.createElement('button');
        b.type='button'; b.textContent=lesson.titleTr;
        b.addEventListener('click',()=>open(lesson));
        host.appendChild(b);
      });
    }
    function open(lesson){
      current=lesson; step=0; attempted=false; boardSelected=''; completed=false;
      const panel=$('lessonPanel'), title=$('lessonTitle');
      if(panel) panel.hidden=false;
      if(title) title.textContent=lesson.titleTr;
      renderStep();
    }
    function currentStep(){ return current?current.steps[step]:null; }
    function renderStep(){
      if(!current) return;
      const s=currentStep(); if(!s) return;
      boardSelected='';
      const host=$('lessonBoard');
      if(host&&GS.makePieceEl&&GS.parseFENBoard&&window.GSBoard&&window.GSBoard.renderSquares){
        const flat=GS.parseFENBoard(s.fen);
        window.GSBoard.renderSquares(host,flat,{selected:null},piece=>GS.makePieceEl(piece));
      }
      const narration=$('lessonNarration'); if(narration) narration.textContent=s.narrationTr||'';
      const status=$('lessonStatus'); if(status) status.textContent='Adım '+(step+1)+' / '+current.steps.length;
    }
    function renderSelection(){
      const s=currentStep(); const host=$('lessonBoard');
      if(!host||!s||!GS.makePieceEl||!GS.parseFENBoard||!window.GSBoard) return;
      window.GSBoard.renderSquares(host,GS.parseFENBoard(s.fen),{selected:boardSelected||null},piece=>GS.makePieceEl(piece));
    }
    async function check(fromArg,toArg){
      if(!current||completed) return;
      attempted=true;
      const from=String(fromArg==null?(($('lessonFrom')&&$('lessonFrom').value)||''):fromArg).trim().toLowerCase();
      const to=String(toArg==null?(($('lessonTo')&&$('lessonTo').value)||''):toArg).trim().toLowerCase();
      const fromEl=$('lessonFrom'), toEl=$('lessonTo');
      if(fromEl) fromEl.value=from;
      if(toEl) toEl.value=to;
      const d=await api('/api/lesson/step',{lessonId:current.id,stepIndex:step,from:from,to:to});
      if(!d||!d.ok) return;
      const status=$('lessonStatus');
      if(d.stepIndex>step){
        step=d.stepIndex;
        if(d.completed){
          completed=true;
          if(status) status.textContent='Ders tamamlandı!';
          api('/api/badges/evaluate',{events:[{id:current.id+'-done',userId:'',type:'lesson.complete',verified:true}]}).catch(()=>{});
        }else{ renderStep(); }
      }else if(status){ status.textContent='Hamle geçersiz, tekrar deneyin.'; }
    }
    async function submitBoardMove(from,to){
      if(!current||completed||!from||!to||from===to) return;
      boardSelected='';
      await check(from,to);
    }
    async function boardSquare(sq){
      if(!current||completed||!sq) return;
      if(!boardSelected){
        boardSelected=sq;
        const fromEl=$('lessonFrom'); if(fromEl) fromEl.value=sq;
        renderSelection();
        return;
      }
      if(sq===boardSelected){ boardSelected=''; renderSelection(); return; }
      await submitBoardMove(boardSelected,sq);
    }
    async function hint(){
      if(!current) return;
      const d=await api('/api/lesson/hint',{lessonId:current.id,stepIndex:step,attempted:attempted});
      const status=$('lessonStatus');
      if(status&&d&&d.ok) status.textContent=d.hintTo?(d.hintFrom+' → '+d.hintTo):(d.hintFrom+' · önce bir hamle deneyin');
    }
    const moveBtn=$('lessonMoveBtn'), hintBtn=$('lessonHintBtn');
    if(moveBtn) moveBtn.addEventListener('click',()=>check());
    if(hintBtn) hintBtn.addEventListener('click',hint);
    const board=$('lessonBoard');
    if(board){
      board.addEventListener('click',e=>{
        const cell=e.target&&e.target.closest?e.target.closest('[data-sq]'):null;
        if(cell&&board.contains(cell)) boardSquare(cell.dataset.sq).catch(()=>{});
      });
      if(window.GSBoard&&window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(board,sq=>{ boardSquare(sq).catch(()=>{}); });
      if(window.GSBoard&&window.GSBoard.enableDragDrop){
        window.GSBoard.enableDragDrop(board,{
          canDrag:sq=>{
            const s=currentStep(); if(!s||completed) return false;
            const flat=GS.parseFENBoard?GS.parseFENBoard(s.fen):null; if(!flat) return false;
            const idx=(sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8;
            return !!flat[idx];
          },
          makeGhost:sq=>{
            const s=currentStep(); if(!s||!GS.makePieceEl||!GS.parseFENBoard) return null;
            const flat=GS.parseFENBoard(s.fen);
            const idx=(sq.charCodeAt(0)-97)+(parseInt(sq[1],10)-1)*8;
            return flat[idx]?GS.makePieceEl(flat[idx]):null;
          },
          onDragStart:from=>{ boardSelected=from; renderSelection(); },
          onDrop:(from,to)=>submitBoardMove(from,to),
          onCancel:()=>{ boardSelected=''; renderSelection(); }
        });
      }
    }
    api('/api/lessons').then(d=>{ if(d&&d.ok) renderLessons(d.lessons||[]); }).catch(()=>{});
    return {open:open,check:check,hint:hint,boardSquare:boardSquare,submitBoardMove:submitBoardMove};
  };
  if((document.body&&document.body.dataset.page)==='lessons') pages.lessons();
})();
