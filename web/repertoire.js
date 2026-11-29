(function(){
  const core=window.GSCore||{};
  const gs=()=>window.GS||{};
  const maxMistakeQueue=20;
  let current=null, attempts=0, hintVisible=false, mistakeQueue=[];
  let ids={interval:'',hint:'',queue:''};

  function el(id){ return id?document.getElementById(id):null; }
  function api(){ return gs().api; }
  function setText(id,text){ const node=el(id); if(node) node.textContent=text; }
  function configure(next){ ids=Object.assign({},ids,next||{}); }

  // A practice attempt is recorded before any hint is requested. Wrong
  // attempts enter a bounded mistake queue; correct ones only reschedule.
  function recordAttempt(correct){
    attempts++;
    if(!correct){
      mistakeQueue.push({moveUci:current&&current.moveUci||'',at:Date.now()});
      if(mistakeQueue.length>maxMistakeQueue) mistakeQueue.shift();
    }
    return attempts;
  }

  async function submitGrade(grade){
    if(!current||!api()) return null;
    try{
      const d=await api('/api/repertoire/review',{
        repertoireId:current.repertoireId,moveUci:current.moveUci,grade:grade
      });
      if(d&&d.ok&&d.card){
        current=d.card;
        setText(ids.interval,'Sonraki tekrar: '+d.card.intervalDays+' gün');
      }
      return d;
    }catch(e){ setText(ids.interval,'Kayıt güncellenemedi'); return null; }
  }

  // The hint arrow is rendered only after at least one attempt. Server state
  // is authoritative: the endpoint returns an empty hint before an attempt.
  async function requestHint(){
    if(attempts===0){ setText(ids.hint,'İpucu için önce bir hamle deneyin'); return ''; }
    if(!current||!api()) return '';
    try{
      const d=await api('/api/repertoire/hint?repertoireId='+encodeURIComponent(current.repertoireId)+'&moveUci='+encodeURIComponent(current.moveUci));
      const hint=(d&&d.hint)||'';
      hintVisible=!!hint;
      setText(ids.hint,hintVisible?('İpucu: '+hint):'Bu pozisyon için ipucu yok');
      return hint;
    }catch(e){ setText(ids.hint,'İpucu yüklenemedi'); return ''; }
  }

  async function loadDue(){
    if(!api()) return [];
    try{
      const d=await api('/api/repertoire/review');
      const cards=(d&&d.cards)||[];
      const host=el(ids.queue);
      if(host){
        host.innerHTML='';
        cards.forEach(c=>{
          const row=document.createElement('div'); row.className='hrow';
          row.textContent=c.moveUci+' · '+c.intervalDays+' gün';
          host.appendChild(row);
        });
      }
      return cards;
    }catch(e){ setText(ids.queue,'Tekrar kuyruğu yüklenemedi'); return []; }
  }

  function begin(card){ current=card||null; attempts=0; hintVisible=false; return current; }
  function state(){ return {card:current,attempts:attempts,hintVisible:hintVisible,mistakes:mistakeQueue.length}; }

  // IndexedDB is a cache for offline display; the server remains authoritative.
  async function cacheCard(card){
    if(card&&core.storage&&core.storage.repertoire) await core.storage.repertoire.setCached(card.id,card);
  }

  window.GSRepertoirePractice={
    configure:configure, begin:begin, recordAttempt:recordAttempt, submitGrade:submitGrade,
    requestHint:requestHint, loadDue:loadDue, state:state, cacheCard:cacheCard,
    mistakeQueue:()=>mistakeQueue.slice()
  };
})();
