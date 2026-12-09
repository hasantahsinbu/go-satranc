(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const privateV4=/^(10\.|127\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|169\.254\.)/;
  function isPrivateHost(host){
    if(!host) return false;
    if(host==='::1'||host==='localhost') return true;
    if(/^[0-9.]+$/.test(host)) return privateV4.test(host);
    if(host.indexOf(':')>=0) return /^(fc|fd|fe80)/i.test(host);
    return false;
  }
  function safeURL(scheme,host,port){
    if(scheme!=='http'&&scheme!=='https') return '';
    if(!isPrivateHost(host)) return '';
    const p=parseInt(port,10);
    if(!(p>0&&p<65536)) return '';
    const h=host.indexOf(':')>=0?'['+host+']':host;
    return scheme+'://'+h+':'+p;
  }
  function setWarn(text){ const el=$('lanWarning'); if(el) el.textContent=text||''; }
  function copyText(text){
    if(navigator.clipboard&&navigator.clipboard.writeText) return navigator.clipboard.writeText(text);
    return Promise.reject(new Error('clipboard unavailable'));
  }
  function peerCard(p){
    const card=document.createElement('article'); card.className='lan-peer';
    const title=document.createElement('h3'); title.textContent=p.name||'Cihaz'; card.appendChild(title);
    const meta=document.createElement('p'); meta.className='muted';
    meta.textContent=(p.addr||'')+':'+(p.port||'')+(p.tournament?' · turnuva':'')+(p.verified?' · doğrulandı':' · doğrulanmamış');
    card.appendChild(meta);
    const row=document.createElement('div'); row.className='row';
    const open=document.createElement('button'); open.type='button'; open.className='small'; open.textContent='Aç';
    const url=safeURL(p.scheme,p.addr,p.port);
    open.disabled=!url;
    open.addEventListener('click',()=>{ if(url) location.href=url; });
    const join=document.createElement('button'); join.type='button'; join.className='secondary small'; join.textContent='Katıl';
    join.disabled=!url;
    join.addEventListener('click',()=>{ if(url) location.href=url+(url.endsWith('/')?'':'/')+'?join=1'; });
    const copy=document.createElement('button'); copy.type='button'; copy.className='secondary small'; copy.textContent='Adresi kopyala';
    copy.addEventListener('click',()=>{ if(url) copyText(url).then(()=>setWarn('Adres kopyalandı.')).catch(()=>setWarn(url)); });
    row.append(open,join,copy); card.appendChild(row);
    return card;
  }
  function syncToggle(enabled){
    const cb=$('lanEnabled'); if(!cb) return;
    cb.checked=!!enabled; cb.disabled=!enabled;
    cb.title=enabled?'':'Sunucuda yerel ağ keşfi kapalı';
    const lab=$('lanEnabledLabel'); if(lab) lab.textContent=enabled?'Keşif açık':'Keşif kapalı (sunucu)';
  }
  function render(data){
    if(data&&('enabled' in data)) syncToggle(!!data.enabled);
    const host=$('lanPeers'); if(!host) return; host.textContent='';
    const peers=(data&&data.peers)||[];
    if(!(data&&data.enabled)){ $('lanStatus').textContent='Keşif kapalı. Manuel adres girebilirsin.'; return; }
    $('lanStatus').textContent=peers.length?peers.length+' cihaz bulundu.':'Aynı ağda cihaz bekleniyor…';
    peers.forEach(p=>host.appendChild(peerCard(p)));
    if(data.warnings&&data.warnings.length) setWarn(data.warnings.join(' · '));
  }
  function refresh(){
    window.GS.api('/api/lan/peers').then(render).catch(()=>{ $('lanStatus').textContent='Yerel ağ API’sine ulaşılamadı.'; });
    window.GS.api('/api/lan/status').then(st=>{
      if(st&&st.status&&st.status.nodeId){ syncToggle(!!st.status.enabled); $('lanStatus').textContent=(st.status.enabled?'Keşif açık':'Keşif kapalı')+' · düğüm '+st.status.nodeId.slice(0,10); }
    }).catch(()=>{});
  }
  function init(){
    $('lanRefreshBtn').addEventListener('click',refresh);
    $('lanEnabled').addEventListener('change',()=>setWarn($('lanEnabled').checked?'Keşif açık.':'Keşif kapalı; yayın durduruldu.'));
    $('lanOpenBtn').addEventListener('click',()=>{
      let raw=($('lanManualAddr').value||'').trim();
      if(!raw) { setWarn('Bir adres girin.'); return; }
      if(!/^https?:\/\//i.test(raw)) raw='http://'+raw;
      try{
        const u=new URL(raw);
        if(u.username||u.password||!isPrivateHost(u.hostname)){ setWarn('Yalnızca özel ağ IP adresleri ve http(s) kabul edilir.'); return; }
        const port=u.port||(u.protocol==='https:'?'443':'80');
        const safe=safeURL(u.protocol.replace(':',''),u.hostname,port);
        if(!safe){ setWarn('Adres güvenli değil.'); return; }
        location.href=safe+u.pathname+u.search;
      }catch(e){ setWarn('Geçersiz adres.'); }
    });
    const saved=window.GS&&window.GS.safeStorageGet?window.GS.safeStorageGet('gsLanName'):null;
    if(saved) $('lanName').value=saved;
    $('lanName').addEventListener('change',()=>{ if(window.GS&&window.GS.safeStorageSet) window.GS.safeStorageSet('gsLanName',$('lanName').value); });
    refresh();
  }
  pages.lan=init; pages['lan']=init;
  if(document.body&&document.body.dataset.page==='lan') init();
})();
