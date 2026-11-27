(function(){
  const GS=window.GS;
  if(!GS) return;
  const {$,api,toast,safeStorageGet,safeStorageSet,safeStorageRemove}=GS;
  const TOKEN_KEY='satranc-auth-token';
  const AUTH_KEYS=[TOKEN_KEY,'gs_session','satranc-user','satranc-account'];
  const VARIANT_TR={standard:'Standart',chess960:'Chess960',threecheck:'Üç Şah',koth:'KOTH (Tepe Kralı)',atomic:'Atomik'};
  let currentUser=null, ratings=[];
  const account=window.GSAccount={
    token:()=>safeStorageGet(TOKEN_KEY)||'',
    user:()=>currentUser,
    authenticated:()=>!!currentUser,
    ratings:()=>ratings.slice(),
    ratingFor:variant=>ratings.find(r=>r.variant===variant)||null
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
      table.innerHTML='';
      ratings.forEach(r=>{
        const row=document.createElement('div'); row.className='hrow';
        row.style.gridTemplateColumns='1fr auto';
        const name=document.createElement('span'); name.textContent=VARIANT_TR[r.variant]||r.variant;
        const value=document.createElement('span'); value.textContent=r.rating+' ± '+r.deviation;
        row.append(name,value); table.appendChild(row);
      });
      if(!ratings.length) table.textContent='Misafir oyunları derecelendirilmez';
    }
    const lobby=$('accountRatingLobby');
    if(lobby){
      const r=account.ratingFor(activeVariant());
      lobby.hidden=!currentUser||!r;
      lobby.textContent=r?(currentUser.username+' · '+r.variant+' '+r.rating):'';
    }
    if(GS&&GS.updateAccountBadge) GS.updateAccountBadge(currentUser);
    const bottom=$('accountRatingBottom');
    if(bottom){
      const r=account.ratingFor(activeVariant());
      bottom.textContent=currentUser&&r?(r.rating+' ± '+r.deviation):'';
    }
  }
  function accept(data,onOK){
    if(!data){ toast('Sunucuya ulaşılamadı'); return; }
    if(!data.ok){ toast(data.error||'İşlem başarısız'); return; }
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
  async function loadRatings(){
    ratings=[];
    if(!account.token()) return;
    try{
      const d=await api('/api/ratings/me',{token:account.token()});
      if(d&&d.ok&&d.ratings) ratings=d.ratings;
    }catch(e){ ratings=[]; }
  }
  function notifyAccountChanged(){
    try{ window.dispatchEvent(new CustomEvent('gsaccount:changed',{detail:{user:currentUser,ratings:ratings}})); }catch(e){}
    if(GS&&GS.setAccountState) GS.setAccountState(currentUser,ratings);
  }
  function clearClientAuth(){
    AUTH_KEYS.forEach(key=>{
      try{ localStorage.removeItem(key); }catch(e){}
      try{ sessionStorage.removeItem(key); }catch(e){}
    });
    try{ if(GS) GS.accountUser=null; }catch(e){}
    currentUser=null; ratings=[];
    if(GS&&GS.clearAccountState) GS.clearAccountState();
    render();
    notifyAccountChanged();
  }
  async function refresh(){
    const token=account.token();
    if(!token){ clearClientAuth(); return; }
    try{
      const d=await api('/api/auth/me',{token:token});
      if(d&&d.ok&&d.user){ currentUser=d.user; }
      else{ currentUser=null; safeStorageRemove(TOKEN_KEY); }
    }catch(e){ currentUser=null; }
    if(currentUser) await loadRatings(); else ratings=[];
    render();
    notifyAccountChanged();
  }
  async function submit(path){
    const req=fields();
    if(!req.username||!req.password){ toast('Kullanıcı adı ve şifre gerekli'); return; }
    try{
      const d=await api(path,path.indexOf('register')>=0
        ?{username:req.username,password:req.password,email:req.email}
        :{username:req.username,password:req.password});
      accept(d,data=>{
        if(!data.token) return;
        safeStorageSet(TOKEN_KEY,data.token);
        currentUser=data.user||null;
        loadRatings().then(()=>{ render(); notifyAccountChanged(); }); render(); notifyAccountChanged();
        const pw=$('accountPassword'); if(pw) pw.value='';
        toast(path.indexOf('register')>=0?'Hesap oluşturuldu':'Giriş yapıldı');
      });
    }catch(e){ toast('İşlem başarısız'); }
  }
  async function logout(){
    const token=account.token();
    try{
      await api('/api/auth/logout',{token:token});
    }catch(e){
      // The local session is cleared even when the server is unreachable or
      // the session had already expired.
    }finally{
      clearClientAuth();
      const u=$('accountUsername'), e=$('accountEmail'), p=$('accountPassword');
      if(u) u.value=''; if(e) e.value=''; if(p) p.value='';
      toast('Çıkış yapıldı');
    }
  }
  const variantSelect=$('variant');
  if(variantSelect) variantSelect.addEventListener('change',render);
  const reg=$('accountRegisterBtn'), login=$('accountLoginBtn'), out=$('accountLogoutBtn');
  if(reg) reg.addEventListener('click',()=>submit('/api/auth/register'));
  if(login) login.addEventListener('click',()=>submit('/api/auth/login'));
  if(out) out.addEventListener('click',logout);
  const settings=$('accountSettingsBtn');
  if(settings) settings.addEventListener('click',()=>{ window.location.href='/settings'; });
  if(GS) GS.initAccountPage=()=>account.refresh();
  refresh();
})();
