(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.puzzles=function(){
    return GS.initPuzzlesPage&&GS.initPuzzlesPage();
  };
  if(page=== 'puzzles' && typeof pages.puzzles==='function') pages.puzzles();
  function loadQuests(){
    const host=document.getElementById('questList'); if(!host) return;
    window.GS.api('/api/quests/today').then(res=>{
      const status=document.getElementById('questStatus');
      if(!res||!res.ok){ if(status) status.textContent='Görevler için giriş yapın.'; return; }
      if(status) status.textContent='UTC gece yarısında yenilenir.';
      host.textContent='';
      (res.quests||[]).forEach(q=>{
        const card=document.createElement('div'); card.className='quest-card';
        const title=document.createElement('strong'); title.textContent=q.title||q.id;
        const progress=document.createElement('span'); progress.className='muted';
        progress.textContent=' · '+q.progress+'/'+q.target+' · '+q.reward+' puan';
        const bar=document.createElement('progress'); bar.max=q.target||1; bar.value=q.progress||0;
        const btn=document.createElement('button'); btn.type='button'; btn.className='small';
        btn.textContent=q.claimed?'Alındı':'Tamamla';
        btn.disabled=q.claimed||(q.progress||0)<(q.target||1);
        btn.addEventListener('click',()=>{
          window.GS.api('/api/quests/claim',{questId:q.id}).then(r=>{
            if(r&&r.ok){ btn.textContent='Alındı'; btn.disabled=true; if(status) status.textContent='Görev tamamlandı.'; }
            else if(status) status.textContent=(r&&r.error)||'Görev alınamadı.';
          }).catch(()=>{ if(status) status.textContent='Görev isteği başarısız.'; });
        });
        card.append(title,progress,bar,btn); host.appendChild(card);
      });
    }).catch(()=>{ const status=document.getElementById('questStatus'); if(status) status.textContent='Görevler yüklenemedi.'; });
  }
  loadQuests();
})();
