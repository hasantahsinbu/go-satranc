(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.explorer=function(){
    const $=id=>document.getElementById(id);
    async function load(){
      const fen=(($('explorerFen')&&$('explorerFen').value)||'').trim();
      const suffix=fen?('?fen='+encodeURIComponent(fen)):'';
      const api=GS.api?GS.api:(()=>Promise.resolve({ok:false}));
      const d=await api('/api/opening/explorer'+suffix);
      if(!d||!d.ok) return d;
      const meta=$('explorerMeta');
      if(meta) meta.textContent=(d.code?(d.code+' · '+d.name+' · '):'')+d.sampleSize+' oyun · tahmini istatistik';
      const body=$('explorerTable')&&$('explorerTable').querySelector('tbody');
      if(body){
        body.innerHTML='';
        (d.moves||[]).forEach(m=>{
          const row=document.createElement('tr');
          [m.san||m.uci,m.games,m.white,m.draw,m.black].forEach(v=>{
            const cell=document.createElement('td'); cell.textContent=String(v); row.appendChild(cell);
          });
          row.tabIndex=0;
          row.addEventListener('click',()=>showContinuations(m));
          row.addEventListener('keydown',e=>{ if(e.key==='Enter') showContinuations(m); });
          body.appendChild(row);
        });
      }
      return d;
    }
    function showContinuations(move){
      const host=$('explorerContinuations'); if(!host) return;
      host.hidden=false; host.innerHTML='';
      const h=document.createElement('h2'); h.textContent=(move.san||move.uci)+' devamları'; host.appendChild(h);
      (move.continuations||[]).forEach(c=>{
        const p=document.createElement('p'); p.textContent=(c.san||c.uci)+' · '+c.games+' oyun'; host.appendChild(p);
      });
    }
    const btn=$('explorerLoadBtn'); if(btn) btn.addEventListener('click',load);
    load().catch(()=>{});
    return {load:load,showContinuations:showContinuations};
  };
  if((document.body&&document.body.dataset.page)==='explorer') pages.explorer();
})();
