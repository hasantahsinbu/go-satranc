(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.explorer=function(){
    const $=id=>document.getElementById(id);
    let sequence=0,controller=null;
    function rate(value,label,color){
      const wrap=document.createElement("span");wrap.className="opening-rate";
      wrap.style.flexGrow=String(Math.max(Number(value)||0,0.001));
      const bar=document.createElement("span");bar.className="opening-rate-bar";bar.style.width=(value||0)+"%";bar.style.background=color;
      const text=document.createElement("span");text.className="opening-rate-text";
      if((Number(value)||0)>=18) text.textContent=label+" "+Number(value||0).toFixed(1)+"%";
      else wrap.title=label+" "+Number(value||0).toFixed(1)+"%";
      wrap.append(bar,text);return wrap;
    }
    async function load(){
      const fen=(($('explorerFen')&&$('explorerFen').value)||'').trim();
      const suffix=fen?('?fen='+encodeURIComponent(fen)):'';
      const token=++sequence;if(controller)controller.abort();controller=new AbortController();
      try{
        const d=await GS.api('/api/openings/lookup'+suffix,null,{signal:controller.signal});
        if(token!==sequence)return null;
        const meta=$('explorerMeta');
        if(!d||!d.ok){if(meta)meta.textContent=d&&d.error||'Pozisyon yüklenemedi';return d;}
        if(meta)meta.textContent=d.found?(d.ecoCode+' · '+d.name+' · '+d.games+' referans oyun'):'ECO · Kitap dışı';
        const body=$('explorerTable')&&$('explorerTable').querySelector('tbody');
        if(body){
          body.textContent='';
          (d.continuations||[]).forEach(m=>{
            const row=document.createElement('tr');row.tabIndex=0;
            const move=document.createElement('td');move.textContent=m.san||m.uci;row.appendChild(move);
            [m.games,m.white,m.draw,m.black].forEach(v=>{const cell=document.createElement('td');cell.textContent=String(v);row.appendChild(cell);});
            const rates=document.createElement('td');rates.className='opening-rates';
            const ratesFlex=document.createElement('span');ratesFlex.className='opening-rates-flex';
            ratesFlex.append(rate(m.rates.white,'B','#e9edf3'),rate(m.rates.draw,'B+','#8c95a3'),rate(m.rates.black,'S','#3f699e'));
            rates.appendChild(ratesFlex);row.appendChild(rates);
            row.setAttribute('aria-label',(m.san||m.uci)+' · '+m.games+' oyun · kaynak '+m.sourceKey);
            row.addEventListener('click',()=>showContinuations(m));
            row.addEventListener('keydown',e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();showContinuations(m);}});
            body.appendChild(row);
          });
        }
        return d;
      }catch(e){if(token===sequence)$('explorerMeta').textContent='Çevrimdışı: tekrar deneyin';return null;}
    }
    function showContinuations(move){
      const host=$('explorerContinuations');if(!host)return;
      host.hidden=false;host.textContent='';
      const h=document.createElement('h2');h.textContent=(move.san||move.uci)+' konum anahtarı';host.appendChild(h);
      const p=document.createElement('p');p.textContent=move.sourceKey;host.appendChild(p);
      const note=document.createElement('p');note.className='muted';note.textContent=(move.ecoCode||'ECO')+' · '+(move.name||'Devam')+' · özel oyun kaydı içermez';host.appendChild(note);
    }
    const btn=$('explorerLoadBtn');if(btn)btn.addEventListener('click',load);
    const input=$('explorerFen');if(input)input.addEventListener('keydown',e=>{if(e.key==='Enter')load();});
    load().catch(()=>{});
    return {load:load,showContinuations:showContinuations};
  };
  if((document.body&&document.body.dataset.page)==='explorer')pages.explorer();
})();
