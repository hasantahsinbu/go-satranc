(function(){
  const gs=()=>window.GS||{};
  let ids={list:'',meta:'',progress:''};

  function el(id){ return id?document.getElementById(id):null; }
  function configure(next){ ids=Object.assign({},ids,next||{}); }
  function label(key){
    const labels={
      fork:'Çatal', pin:'Açmaz', skewer:'Şiş', discoveredCheck:'Ara şah',
      smotheredMate:'Boğmaca matı', corridorMate:'Koridor matı', sacrificialMate:'Fedalı mat'
    };
    return labels[key]||key||'';
  }

  async function loadMotifs(){
    const api=gs().api;
    if(!api) return [];
    try{
      const d=await api('/api/tactics/motifs');
      return (d&&d.motifs)||[];
    }catch(e){ return []; }
  }

  async function loadPuzzles(motif){
    const api=gs().api;
    if(!api) return [];
    try{
      const url='/api/tactics/puzzles'+(motif?'?motif='+encodeURIComponent(motif):'');
      const d=await api(url);
      const puzzles=(d&&d.puzzles)||[];
      const host=el(ids.list);
      if(host){
        host.innerHTML='';
        puzzles.forEach(p=>{
          const row=document.createElement('div'); row.className='hrow';
          row.textContent=(p.id||'')+' · '+(label(p.motif)||p.theme||'')+' · '+(p.rating||0);
          host.appendChild(row);
        });
      }
      const meta=el(ids.meta);
      if(meta) meta.textContent=puzzles.length+' görev';
      return puzzles;
    }catch(e){
      const meta=el(ids.meta); if(meta) meta.textContent='Görevler yüklenemedi';
      return [];
    }
  }

  async function submitResult(puzzleId,correct,evidence){
    const api=gs().api;
    if(!api) return null;
    try{
      const d=await api('/api/tactics/result',Object.assign({puzzleId:puzzleId},evidence||{}));
      if(d&&d.ok) await loadProgress();
      return d;
    }catch(e){ return null; }
  }

  async function loadProgress(){
    const api=gs().api;
    if(!api) return null;
    try{
      const d=await api('/api/tactics/progress');
      const p=d&&d.progress;
      const node=el(ids.progress);
      if(node&&p) node.textContent='Puan '+Math.round(p.rating)+' · Seri '+p.streak+' · Tekrar kuyruğu '+((p.reviewQueue||[]).length);
      return p;
    }catch(e){ return null; }
  }

  window.GSTactics={configure:configure, label:label, loadMotifs:loadMotifs, loadPuzzles:loadPuzzles,
    submitResult:submitResult, loadProgress:loadProgress};
})();
