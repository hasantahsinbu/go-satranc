(function(){
  const GS=window.GS;
  if(!GS) return;
  const {$,api,toast,safeStorageGet,safeStorageSet,safeStorageRemove}=GS;
  const TOKEN_KEY='satranc-auth-token';
  const AUTH_KEYS=[TOKEN_KEY,'gs_session','satranc-user','satranc-account'];
  const VARIANT_TR={standard:'Standart',chess960:'Chess960',threecheck:'Üç Şah',koth:'KOTH (Tepe Kralı)',atomic:'Atomik'};
  let currentUser=null, ratings=[], analytics=null, authGeneration=0;
  const account=window.GSAccount={
    // V21-22: the session credential lives only in an HttpOnly cookie.
    token:()=>'',
    user:()=>currentUser,
    authenticated:()=>!!currentUser,
    ratings:()=>ratings.slice(),
    ratingFor:variant=>ratings.find(r=>r.variant===variant)||null,
    analytics:()=>analytics
  };
  function activeVariant(){
    const select=$('variant');
    return (select&&select.value)||'standard';
  }
  function render(){
    const status=$('accountStatus'), guest=$('accountGuestControls'), signed=$('accountSignedInControls');
    if(status) status.textContent=currentUser?('Giriş yapıldı: '+currentUser.username):'Misafir olarak oynuyorsunuz';
    if(guest) guest.hidden=!!currentUser;
    if(signed) signed.hidden=!currentUser;
    const table=$('accountRatings');
    if(table){
      table.hidden=!currentUser;
      table.style.display=currentUser?'':'none';
      table.innerHTML='';
      ratings.forEach(r=>{
        const row=document.createElement('div'); row.className='hrow';
        row.style.gridTemplateColumns='1fr auto';
        const name=document.createElement('span'); name.textContent=VARIANT_TR[r.variant]||r.variant;
        const value=document.createElement('span'); value.textContent=r.rating+' ± '+r.deviation;
        row.append(name,value); table.appendChild(row);
      });
      if(analytics&&analytics.overall&&analytics.overall.sampleSize>0){
        const note=document.createElement('div'); note.className='muted';
        const o=analytics.overall;
        note.textContent='G-M-Y '+o.wins+'-'+o.draws+'-'+o.losses+' · örneklem '+o.sampleSize+' · tahmini istatistik';
        table.appendChild(note);
      }
      if(!ratings.length) table.textContent='Misafir oyunları derecelendirilmez';
    }
    const lobby=$('accountRatingLobby');
    if(lobby){
      const r=account.ratingFor(activeVariant());
      lobby.hidden=!currentUser||!r;
      lobby.textContent=r?(currentUser.username+' · '+r.variant+' '+r.rating):'';
    }
    if(GS&&GS.updateAccountBadge) GS.updateAccountBadge(currentUser);
    // V30-31: social cache is keyed by the active account and cleared on swap.
    try{
      const social=window.GSCore&&window.GSCore.storage&&window.GSCore.storage.social;
      if(social&&social.scope) social.scope(currentUser?currentUser.id:'guest');
    }catch(e){}
    const bottom=$('accountRatingBottom');
    if(bottom){
      const r=account.ratingFor(activeVariant());
      bottom.textContent=currentUser&&r?(r.rating+' ± '+r.deviation):'';
    }
  }
  function markInvalid(){
    ['accountUsername','accountPassword'].forEach(id=>{ const el=$(id); if(el) el.setAttribute('aria-invalid','true'); });
  }
  function clearInvalid(){
    ['accountUsername','accountPassword'].forEach(id=>{ const el=$(id); if(el) el.removeAttribute('aria-invalid'); });
  }
  function accept(data,onOK){
    if(!data){ toast('Sunucuya ulaşılamadı'); return; }
    if(!data.ok){ markInvalid(); toast(data.error||'İşlem başarısız'); return; }
    clearInvalid();
    onOK(data);
  }
  function fields(){
    const u=$('accountUsername'), e=$('accountEmail'), p=$('accountPassword');
    return {
      username:(u&&u.value||'').trim(),
      email:(e&&e.value||'').trim(),
      password:(p&&p.value||'')
    };
  }
  async function loadRatings(gen){
    ratings=[];
    try{
      const d=await api('/api/ratings/me',{});
      if(gen!==undefined&&gen!==authGeneration) return;
      if(d&&d.ok&&d.ratings) ratings=d.ratings;
    }catch(e){ ratings=[]; }
  }
  async function loadAnalytics(gen){
    analytics=null;
    try{
      const d=await api('/api/analytics');
      if(gen!==undefined&&gen!==authGeneration) return;
      if(d&&d.ok) analytics=d;
    }catch(e){ analytics=null; }
  }
  function notifyAccountChanged(){
    try{ window.dispatchEvent(new CustomEvent('gs:auth-changed',{detail:{user:currentUser}})); }catch(e){}
    try{ window.dispatchEvent(new CustomEvent('gsaccount:changed',{detail:{user:currentUser,ratings:ratings}})); }catch(e){}
    if(GS&&GS.setAccountState) GS.setAccountState(currentUser,ratings);
  }
  function swapToGuestDOM(){
    const signed=$('accountSignedInControls'), guest=$('accountGuestControls'), table=$('accountRatings');
    if(signed){ signed.hidden=true; signed.style.display='none'; }
    if(guest){ guest.hidden=false; guest.style.display=''; }
    if(table){ table.hidden=true; table.style.display='none'; table.innerHTML=''; }
    const status=$('accountStatus'); if(status) status.textContent='';
    const badge=$('accountBadge');
    if(badge){ badge.textContent='Misafir'; badge.setAttribute('aria-label','Giriş Yap'); badge.title='Giriş Yap'; }
  }
  function clearClientAuth(){
    authGeneration++;
    AUTH_KEYS.forEach(key=>{
      try{ localStorage.removeItem(key); }catch(e){}
      try{ sessionStorage.removeItem(key); }catch(e){}
    });
    currentUser=null; ratings=[];
    if(GS){
      GS.user=null; GS.session=null; GS.accountUser=null; GS.accountRatings=[];
      if(GS.clearAccountState) GS.clearAccountState();
    }
    render();
    swapToGuestDOM();
    notifyAccountChanged();
  }
  async function refresh(){
    const gen=++authGeneration;
    let fromMe=null;
    try{
      const r=await fetch('/api/me',{credentials:'same-origin',cache:'no-store'});
      const state=await r.json();
      if(state&&state.ok&&state.authenticated&&state.user) fromMe=state.user;
    }catch(e){}
    if(gen!==authGeneration) return;
    currentUser=fromMe||null;
    if(currentUser){ await loadRatings(gen); await loadAnalytics(gen); } else { ratings=[]; analytics=null; }
    if(gen!==authGeneration) return;
    render();
    notifyAccountChanged();
  }
  async function submit(path){
    const gen=++authGeneration;
    const req=fields();
    if(!req.username||!req.password){ markInvalid(); toast('Kullanıcı adı ve şifre gerekli'); return; }
    try{
      const d=await api(path,path.indexOf('register')>=0
        ?{username:req.username,password:req.password,email:req.email}
        :{username:req.username,password:req.password});
      accept(d,data=>{
        currentUser=data.user||null;
        refresh();
        const pw=$('accountPassword'); if(pw) pw.value='';
        toast(path.indexOf('register')>=0?'Hesap oluşturuldu':'Giriş yapıldı');
      });
    }catch(e){ toast('İşlem başarısız'); }
  }
  async function logout(e){
    if(e){ e.preventDefault(); e.stopPropagation(); }
    // Swap to the guest view synchronously, before the network request, so
    // the UI never waits on the server (or a stalled request).
    clearClientAuth();
    const u=$('accountUsername'), em=$('accountEmail'), p=$('accountPassword');
    if(u) u.value=''; if(em) em.value=''; if(p) p.value='';
    toast('Çıkış yapıldı');
    try{
      await fetch('/api/logout',{
        method:'POST', credentials:'same-origin', cache:'no-store',
        headers:{'X-Requested-With':'XMLHttpRequest'}
      });
    }catch(err){
      // Already signed out locally; the server may be unreachable.
    }finally{
      if(currentUser) clearClientAuth();
      try{
        if(typeof BroadcastChannel!=='undefined'){
          const ch=new BroadcastChannel('go-satranc-auth');
          ch.postMessage({type:'logout'}); ch.close();
        }
        localStorage.setItem('go-satranc-logout',String(Date.now()));
      }catch(err){ /* storage may be unavailable in private mode */ }
    }
  }
  const variantSelect=$('variant');
  if(variantSelect) variantSelect.addEventListener('change',render);
  ['accountUsername','accountPassword','accountEmail'].forEach(id=>{ const el=$(id); if(el) el.addEventListener('input',clearInvalid); });
  const reg=$('accountRegisterBtn'), login=$('accountLoginBtn'), out=$('accountLogoutBtn');
  if(reg) reg.addEventListener('click',()=>submit('/api/auth/register'));
  if(login) login.addEventListener('click',()=>submit('/api/auth/login'));
  if(out) out.addEventListener('click',logout);
  window.GSAccount.logout=logout;
  window.GSAccount.ready=true;
  if(GS) GS.initAccountPage=()=>refresh();
  refresh();
})();
