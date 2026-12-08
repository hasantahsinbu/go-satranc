(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const glyphs={K:'♔',Q:'♕',R:'♖',B:'♗',N:'♘',P:'♙',k:'♚',q:'♛',r:'♜',b:'♝',n:'♞',p:'♟'};
  function status(t,err){ const el=$('studioStatus'); if(!el)return; el.textContent=t; el.classList.toggle('error',!!err); }
  function preview(){
    const host=$('studioPreview'); if(!host)return; host.textContent='';
    const fen=($('studioFen').value||'').trim(); if(!fen)return;
    const raw=fen.split(' ')[0].split('/');
    for(let r=7;r>=0;r--){ const text=raw[7-r]||''; let row=[]; for(let i=0;i<text.length;){const ch=text[i];
      if(ch>='1'&&ch<='9'){for(let k=0;k<parseInt(ch,10);k++)row.push('');i++;continue;} row.push(ch);i++; }
      while(row.length<8)row.push('');
      for(let f=0;f<8;f++){ const sq=document.createElement('span'); sq.className='studio-square '+(((f+r)&1)?'dark':'light');
        sq.textContent=glyphs[row[f]]||''; host.appendChild(sq); } }
  }
  function body(){
    return {fen:($('studioFen').value||'').trim(),
      solution:($('studioSolution').value||'').trim().split(/\s+/).filter(Boolean),
      title:($('studioTitle').value||'').trim(), theme:($('studioTheme').value||'').trim(),
      tags:($('studioTags').value||'').split(',').map(s=>s.trim()).filter(Boolean),
      public:$('studioPublic').checked, variant:'standard'};
  }
  function loadMine(){
    window.GS.api('/api/puzzle-studio/mine').then(res=>{
      const host=$('studioMine'); if(!host)return; host.textContent='';
      if(!res||!res.ok){ host.textContent='Bulmacalar yüklenemedi; giriş gerekli olabilir.'; return; }
      if(!(res.puzzles||[]).length){ host.textContent='Henüz bulmaca yok.'; return; }
      (res.puzzles||[]).forEach(p=>{
        const card=document.createElement('div'); card.className='studio-item';
        const h=document.createElement('strong'); h.textContent=p.title||p.id;
        const meta=document.createElement('span'); meta.className='muted'; meta.textContent=' · '+(p.public?'herkese açık':'özel')+(p.verified?' · doğrulandı':'');
        const code=document.createElement('span'); code.className='muted'; code.textContent=' · '+p.shareCode;
        card.append(h,meta,code); host.appendChild(card);
      });
    }).catch(()=>{ $('studioMine').textContent='Bulmaca isteği başarısız.'; });
  }
  function init(){
    $('studioFen').addEventListener('input',preview);
    $('studioValidateBtn').addEventListener('click',()=>{
      status('Doğrulanıyor…');
      window.GS.api('/api/puzzle-studio/validate',body()).then(res=>{
        if(res&&res.ok){ status('Tek çözüm doğrulandı. Kanıt: '+(res.proof||'—')); $('studioCode').value=res.code||''; }
        else status((res&&res.error)||'Doğrulanamadı; çözüm tek veya yasal değil.',true);
      }).catch(()=>status('Doğrulama isteği başarısız.',true));
    });
    $('studioPublishBtn').addEventListener('click',()=>{
      status('Yayınlanıyor…');
      window.GS.api('/api/puzzle-studio/publish',body()).then(res=>{
        if(res&&res.ok){ status('Bulmaca yayınlandı.'); $('studioCode').value=res.shareCode||''; loadMine(); }
        else status((res&&res.error)||'Yayınlanamadı.',true);
      }).catch(()=>status('Yayın isteği başarısız.',true));
    });
    $('studioClearBtn').addEventListener('click',()=>{ ['studioFen','studioSolution','studioTitle','studioTheme','studioTags','studioCode'].forEach(id=>$(id).value=''); $('studioPreview').textContent=''; status(''); });
    loadMine(); preview();
  }
  pages.puzzleStudio=init; pages['puzzle-studio']=init;
  if(document.body&&document.body.dataset.page==='puzzle-studio') init();
})();
