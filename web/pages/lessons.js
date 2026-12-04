(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.lessons=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    let current=null, step=0, attempted=false;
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
      current=lesson; step=0; attempted=false;
      const panel=$('lessonPanel'), title=$('lessonTitle');
      if(panel) panel.hidden=false;
      if(title) title.textContent=lesson.titleTr;
      renderStep();
    }
    function renderStep(){
      if(!current) return;
      const s=current.steps[step]; if(!s) return;
      const host=$('lessonBoard');
      if(host&&GS.makePieceEl&&GS.parseFENBoard&&window.GSBoard&&window.GSBoard.renderSquares){
        const flat=GS.parseFENBoard(s.fen);
        window.GSBoard.renderSquares(host,flat,{},piece=>GS.makePieceEl(piece));
      }
      const narration=$('lessonNarration'); if(narration) narration.textContent=s.narrationTr||'';
      const status=$('lessonStatus'); if(status) status.textContent='Adım '+(step+1)+' / '+current.steps.length;
    }
    async function check(){
      if(!current) return;
      attempted=true;
      const from=(($('lessonFrom')&&$('lessonFrom').value)||'').trim().toLowerCase();
      const to=(($('lessonTo')&&$('lessonTo').value)||'').trim().toLowerCase();
      const d=await api('/api/lesson/step',{lessonId:current.id,stepIndex:step,from:from,to:to});
      if(!d||!d.ok) return;
      const status=$('lessonStatus');
      if(d.stepIndex>step){
        step=d.stepIndex;
        if(d.completed){
          if(status) status.textContent='Ders tamamlandı!';
          api('/api/badges/evaluate',{events:[{id:current.id+'-done',userId:'',type:'lesson.complete',verified:true}]}).catch(()=>{});
        }else{ renderStep(); }
      }else if(status){ status.textContent='Hamle geçersiz, tekrar deneyin.'; }
    }
    async function hint(){
      if(!current) return;
      const d=await api('/api/lesson/hint',{lessonId:current.id,stepIndex:step,attempted:attempted});
      const status=$('lessonStatus');
      if(status&&d&&d.ok) status.textContent=d.hintTo?(d.hintFrom+' → '+d.hintTo):(d.hintFrom+' · önce bir hamle deneyin');
    }
    const moveBtn=$('lessonMoveBtn'), hintBtn=$('lessonHintBtn');
    if(moveBtn) moveBtn.addEventListener('click',check);
    if(hintBtn) hintBtn.addEventListener('click',hint);
    api('/api/lessons').then(d=>{ if(d&&d.ok) renderLessons(d.lessons||[]); }).catch(()=>{});
    return {open:open,check:check,hint:hint};
  };
  if((document.body&&document.body.dataset.page)==='lessons') pages.lessons();
})();
