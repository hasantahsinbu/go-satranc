(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.leaderboard=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS&&GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    const social=window.GSCore&&window.GSCore.storage&&window.GSCore.storage.social;
    async function load(){
      const variant=(($('leaderboardVariant')&&$('leaderboardVariant').value)||'standard');
      const d=await api('/api/leaderboard?variant='+encodeURIComponent(variant));
      if(!d||!d.ok) return d;
      if(social&&social.setCached) await social.setCached('leaderboard:'+variant,d);
      const body=$('leaderboardTable')&&$('leaderboardTable').querySelector('tbody');
      if(body){
        body.innerHTML='';
        (d.entries||[]).forEach(e=>{
          const row=document.createElement('tr');
          const values=[String(e.rank),e.username||e.userId,String(Math.round(e.rating)),String(Math.round(e.deviation)),e.provisional?'Az örneklem':'Yerleşik'];
          values.forEach(v=>{ const cell=document.createElement('td'); cell.textContent=v; row.appendChild(cell); });
          body.appendChild(row);
        });
      }
      return d;
    }
    async function loadSocial(userId){
      const panel=$('accountSocial'); if(panel) panel.hidden=false;
      if(userId&&social&&social.scope) social.scope(userId);
      const badges=await api('/api/badges');
      const host=$('accountBadges');
      if(host) host.textContent=((badges&&badges.badges)||[]).map(b=>b.nameTr).join(' · ')||'Rozet yok';
      if(userId){
        const h2h=await api('/api/h2h?playerA='+encodeURIComponent(userId));
        const hhost=$('accountH2H');
        if(hhost) hhost.textContent=((h2h&&h2h.all)||[]).map(c=>c.playerA+' - '+c.playerB+': '+c.winsA+'-'+c.winsB+'-'+c.draws).join(' · ')||'Kayıtlı karşılaşma yok';
      }
    }
    const select=$('leaderboardVariant'); if(select) select.addEventListener('change',load);
    load().catch(()=>{});
    if(window.GSCharts) window.GSCharts.load();
    return {load:load,loadSocial:loadSocial};
  };
  if((document.body&&document.body.dataset.page)==='leaderboard') pages.leaderboard();
})();
