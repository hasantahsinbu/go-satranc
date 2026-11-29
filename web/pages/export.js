(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  let ids={status:'',result:''};

  function configure(next){ ids=Object.assign({},ids,next||{}); }
  function el(id){ return id?document.getElementById(id):null; }

  async function download(format){
    const status=el(ids.status);
    if(status) status.textContent='Dışa aktarılıyor…';
    try{
      const d=await GS.api('/api/export?format='+encodeURIComponent(format||'json'));
      if(!d||!d.ok){ if(status) status.textContent=d&&d.error||'Dışa aktarma başarısız'; return null; }
      const text=format==='pgn'?d.pgn:JSON.stringify(d,null,2);
      const host=el(ids.result);
      if(host) host.textContent=text;
      if(status) status.textContent=(d.games||[]).length+' oyun · '+(d.repertoires||[]).length+' açılış · '+(d.analyses||[]).length+' analiz';
      return d;
    }catch(e){ if(status) status.textContent='Dışa aktarma başarısız'; return null; }
  }

  pages.export=function(){ return {configure:configure,download:download}; };
  GS.exportData={configure:configure,download:download};
  if((document.body&&document.body.dataset.page)==='export') pages.export();
})();
