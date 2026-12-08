(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  function status(t){ const el=$('leagueStatus'); if(el) el.textContent=t; }
  function nextMondayUTC(){
    const now=new Date(); const d=new Date(Date.UTC(now.getUTCFullYear(),now.getUTCMonth(),now.getUTCDate()));
    const day=(d.getUTCDay()+6)%7; d.setUTCDate(d.getUTCDate()+(7-day)); d.setUTCHours(0,0,0,0);
    if(d<=now) d.setUTCDate(d.getUTCDate()+7); return d;
  }
  function tick(){
    const el=$('leagueCountdown'); if(!el)return;
    const ms=nextMondayUTC()-new Date();
    if(ms<=0){ el.textContent='Hafta kapanıyor…'; return; }
    const s=Math.floor(ms/1000), d=Math.floor(s/86400), h=Math.floor((s%86400)/3600), m=Math.floor((s%3600)/60);
    el.textContent='Sıfırlanmaya '+d+'g '+h+'s '+m+'dk';
  }
  function row(st){
    const card=document.createElement('div'); card.className='league-row '+(st.zone||'');
    const rank=document.createElement('span'); rank.className='league-rank'; rank.textContent=st.rank||'';
    const name=document.createElement('span'); name.className='league-name'; name.textContent=st.username||st.userId||'';
    const tier=document.createElement('span'); tier.className='muted'; tier.textContent=st.tierName||'';
    const pts=document.createElement('strong'); pts.textContent=(st.points||0)+' p';
    const zone=document.createElement('span'); zone.className='league-zone'; zone.textContent=st.zone==='promote'?'terfi':(st.zone==='demote'?'düşme':'kalır');
    card.append(rank,name,tier,pts,zone); return card;
  }
  function loadStandings(){
    const tier=parseInt($('leagueTier').value,10)||0;
    window.GS.api('/api/leagues/standings?tier='+tier+'&limit=50').then(res=>{
      const host=$('leagueStandings'); if(!host)return; host.textContent='';
      if(!res||!res.ok){ host.textContent='Puan durumu yüklenemedi.'; return; }
      (res.standings||[]).forEach(st=>host.appendChild(row(st)));
      if(!(res.standings||[]).length) host.textContent='Bu kademede henüz oyuncu yok.';
    }).catch(()=>{ $('leagueStandings').textContent='Puan durumu isteği başarısız.'; });
  }
  function loadMe(){
    window.GS.api('/api/leagues/me').then(res=>{
      if(!res||!res.ok){ status('Lig için giriş yapın.'); return; }
      if(!res.joined){ status('Lige henüz katılmadın. Katıl düğmesiyle Bronz kademeden başla.'); return; }
      const m=res.membership||{};
      status('Kademe: '+(res.tierNames&&res.tierNames[m.tier]||m.tier)+' · '+ (m.points||0)+' puan · sıra '+(res.rank||'—'));
      $('leagueJoinBtn').textContent='Katıldın';
      $('leagueJoinBtn').disabled=true;
    }).catch(()=>status('Lig bilgisi alınamadı.'));
  }
  function loadHistory(){
    window.GS.api('/api/leagues/history').then(res=>{
      const host=$('leagueHistory'); if(!host)return;
      if(!res||!res.ok||!(res.history||[]).length){ host.textContent='Henüz yerleşmiş hafta yok.'; return; }
      host.textContent='';
      res.history.slice(0,12).forEach(w=>{ const p=document.createElement('p');
        const mine=(w.entries||[])[0]; p.textContent=w.weekKey+' · kademe '+w.tier+(mine?(' · '+mine.points+' puan · sıra '+mine.rank):''); host.appendChild(p); });
    }).catch(()=>{ $('leagueHistory').textContent='Geçmiş alınamadı.'; });
  }
  function init(){
    $('leagueJoinBtn').addEventListener('click',()=>{
      window.GS.api('/api/leagues/join',{}).then(res=>{
        if(res&&res.ok){ status('Lige katıldın.'); loadMe(); loadStandings(); }
        else status('Katılım başarısız; giriş yapmış bir hesap gerekli.');
      }).catch(()=>status('Katılım isteği başarısız.'));
    });
    $('leagueTier').addEventListener('change',loadStandings);
    $('leagueRefreshBtn').addEventListener('click',()=>{loadMe();loadStandings();loadHistory();});
    tick(); const leagueTimer=setInterval(tick,30000); if(leagueTimer&&leagueTimer.unref) leagueTimer.unref();
    if(window.GS&&window.GS.setAccountState){} // shell handles account UI
    loadMe(); loadStandings(); loadHistory();
    window.GS.api('/api/leagues/config').then(cfg=>{ if(cfg&&cfg.ok&&cfg.tiers&&$('leagueRules')){
      const p=document.createElement('p'); p.className='muted'; p.textContent='Kademeler: '+cfg.tiers.join(' → ')+' · saat dilimi '+cfg.timezone; $('leagueRules').appendChild(p); } }).catch(()=>{});
  }
  pages.leagues=init; pages['leagues']=init;
  if(document.body&&document.body.dataset.page==='leagues') init();
})();
