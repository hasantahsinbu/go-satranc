(function(){
  const gs=()=>window.GS||{};
  const core=window.GSCore||{};
  let ids={list:'',share:''};
  function el(id){ return id?document.getElementById(id):null; }
  function configure(next){ ids=Object.assign({},ids,next||{}); }
  function api(){ return gs().api; }

  async function load(){
    if(!api()) return [];
    try{
      const d=await api('/api/study');
      const studies=(d&&d.studies)||[];
      const host=el(ids.list);
      if(host){
        host.innerHTML='';
        studies.forEach(s=>{
          const row=document.createElement('div'); row.className='hrow';
          row.textContent=(s.name||'Çalışma')+' · '+((s.chapters||[]).length)+' bölüm';
          host.appendChild(row);
        });
      }
      return studies;
    }catch(e){ return []; }
  }

  async function save(name,chapters,id){
    if(!api()) return null;
    try{
      const d=await api('/api/study',{id:id||'',name:name,chapters:chapters||[]});
      if(d&&d.ok) await load();
      return d;
    }catch(e){ return null; }
  }

  async function share(id){
    if(!api()) return '';
    try{
      const d=await api('/api/study/share',{id:id});
      const token=(d&&d.shareToken)||'';
      const node=el(ids.share);
      // Only the opaque token is displayed; owner id and private fields never
      // appear in a shared link.
      if(node) node.textContent=token?('/api/study/shared?token='+token):'';
      if(token&&core.storage&&core.storage.study) await core.storage.study.cacheShared(token,{id:id,shareToken:token});
      return token;
    }catch(e){ return ''; }
  }

  async function openShared(token){
    if(!api()) return null;
    try{
      const d=await api('/api/study/shared?token='+encodeURIComponent(token));
      return d&&d.ok?d.study:null;
    }catch(e){ return null; }
  }

  window.GSStudy={configure:configure,load:load,save:save,share:share,openShared:openShared};
})();
