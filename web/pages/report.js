(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const glyphs={K:'♔',Q:'♕',R:'♖',B:'♗',N:'♘',P:'♙',k:'♚',q:'♛',r:'♜',b:'♝',n:'♞',p:'♟'};
  function parseFEN(fen){
    const rows=[]; const placement=(fen||'').split(' ')[0]; const raw=placement.split('/');
    for(let r=7;r>=0;r--){ const row=[]; const text=raw[7-r]||''; for(let i=0;i<text.length;){ const ch=text[i];
      if(ch>='1'&&ch<='9'){const n=parseInt(ch,10);for(let k=0;k<n;k++)row.push('');i++;continue;} row.push(ch);i++; }
      while(row.length<8)row.push(''); rows[r]=row; }
    return rows;
  }
  function boardEl(fen){
    const board=document.createElement('div'); board.className='report-board'; board.setAttribute('role','img');
    board.setAttribute('aria-label','Kritik an konumu');
    const rows=parseFEN(fen);
    for(let r=7;r>=0;r--) for(let f=0;f<8;f++){
      const sq=document.createElement('span'); sq.className='report-square '+(((f+r)&1)?'dark':'light');
      const ch=rows[r][f]||''; sq.textContent=glyphs[ch]||''; board.appendChild(sq);
    }
    return board;
  }
  function section(title){
    const h=document.createElement('h2'); h.textContent=title; return h;
  }
  function render(rep){
    $('reportEmpty').hidden=true;
    $('reportError').hidden=true;
    $('reportTitle').textContent='Maç Raporu: '+(rep.players&&rep.players.white?rep.players.white:'Beyaz')+' - '+(rep.players&&rep.players.black?rep.players.black:'Siyah');
    $('reportMeta').textContent=(rep.result||'*')+' · '+(rep.opening&&rep.opening.name?rep.opening.name:'')+' · '+(rep.opening&&rep.opening.eco?rep.opening.eco:'');
    if(rep.version==='custom-1'){
      $('reportAccuracy').textContent='Özel varyant · standart 8x8 doğruluk çıkarımı uygulanmaz';
    }else{
      $('reportAccuracy').textContent='Doğruluk: Beyaz '+(rep.accuracy?rep.accuracy.white:'—')+' · Siyah '+(rep.accuracy?rep.accuracy.black:'—')+(rep.truncated?' · rapor 400 hamlede kısaltıldı':'');
    }
    const sum=$('reportSummary'); sum.textContent=''; sum.appendChild(section('Özet'));
    const ul=document.createElement('ul');
    (rep.summary||[]).forEach(text=>{const li=document.createElement('li');li.textContent=text;ul.appendChild(li);});
    sum.appendChild(ul);
    const moments=$('reportMoments'); moments.textContent=''; moments.appendChild(section('Kritik Anlar'));
    const list=(rep.keyMoments||[]);
    if(!list.length){const p=document.createElement('p');p.className='muted';p.textContent='Kritik an işaretlenmedi.';moments.appendChild(p);}
    list.forEach(note=>{
      const card=document.createElement('article'); card.className='report-moment';
      const h=document.createElement('h3'); h.textContent=(note.ply||'')+'. hamle · '+(note.san||'')+' · '+((window.GS&&GS.classificationLabelTr)?GS.classificationLabelTr(note.classification||''):(note.classification||''));
      card.appendChild(h);
      if(note.fen) card.appendChild(boardEl(note.fen));
      const p=document.createElement('p'); p.textContent=note.text||''; card.appendChild(p);
      moments.appendChild(card);
    });
    const feats=$('reportFeatures'); feats.textContent=''; feats.appendChild(section('Yapısal Özellikler'));
    const fl=(rep.features||[]).slice(0,40);
    if(!fl.length){const p=document.createElement('p');p.className='muted';p.textContent='Belirgin yapısal özellik yok.';feats.appendChild(p);}
    fl.forEach(f=>{const p=document.createElement('p');p.textContent=f.text||'';feats.appendChild(p);});
  }
  function empty(text){
    $('reportEmpty').hidden=false; $('reportEmpty').textContent=text;
    $('reportTitle').textContent='Maç Raporu'; $('reportMeta').textContent=''; $('reportAccuracy').textContent='';
    $('reportSummary').textContent=''; $('reportMoments').textContent=''; $('reportFeatures').textContent='';
  }
  function init(){
    $('reportPrintBtn').addEventListener('click',()=>window.print());
    const params=new URLSearchParams(location.search);
    const variantGameId=params.get('variantGameId')||'';
    const gameId=params.get('gameId')||sessionStorage.getItem('gsReportGameId')||'';
    if(!gameId&&!variantGameId){ empty('Rapor için bir oyun kimliği gerekli. Oyun bittikten sonra rapor bağlantısını açın.'); return; }
    const payload=variantGameId?{variantGameId,locale:'tr'}:{gameId,locale:'tr'};
    fetch('/api/coach/report',{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)})
      .then(r=>r.json()).then(data=>{
        if(!data||!data.ok){ const msg=(data&&data.error)||'Rapor üretilemedi.'; $('reportError').hidden=false; $('reportError').textContent=msg; empty('Rapor üretilemedi.'); return; }
        render(data);
      }).catch(()=>{ $('reportError').hidden=false; $('reportError').textContent='Rapor isteği başarısız.'; empty('Rapor üretilemedi.'); });
  }
  pages.report=init;
  if(typeof document!=='undefined' && document.readyState==='loading') document.addEventListener('DOMContentLoaded',init); else init();
})();
