(function(){
  const GS=window.GS;
  if(!GS) return;
  const {$,api,toast,safeStorageGet,safeStorageSet,safeStorageRemove}=GS;
  const TOKEN_KEY='satranc-auth-token';
  let currentUser=null;
  const account=window.GSAccount={
    token:()=>safeStorageGet(TOKEN_KEY)||'',
    user:()=>currentUser,
    authenticated:()=>!!currentUser
  };
  function render(){
    const status=$('accountStatus'), guest=$('accountGuestControls'), signed=$('accountSignedInControls');
    if(status) status.textContent=currentUser?('Giriş yapıldı: '+currentUser.username):'Misafir olarak oynuyorsunuz';
    if(guest) guest.hidden=!!currentUser;
    if(signed) signed.hidden=!currentUser;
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
  async function refresh(){
    const token=account.token();
    if(!token){ currentUser=null; render(); return; }
    try{
      const d=await api('/api/auth/me',{token:token});
      if(d&&d.ok&&d.user){ currentUser=d.user; }
      else{ currentUser=null; safeStorageRemove(TOKEN_KEY); }
    }catch(e){ currentUser=null; }
    render();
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
        currentUser=data.user||null; render();
        const pw=$('accountPassword'); if(pw) pw.value='';
        toast(path.indexOf('register')>=0?'Hesap oluşturuldu':'Giriş yapıldı');
      });
    }catch(e){ toast('İşlem başarısız'); }
  }
  async function logout(){
    const token=account.token();
    try{ await api('/api/auth/logout',{token:token}); }catch(e){}
    safeStorageRemove(TOKEN_KEY); currentUser=null; render(); toast('Çıkış yapıldı');
  }
  const reg=$('accountRegisterBtn'), login=$('accountLoginBtn'), out=$('accountLogoutBtn');
  if(reg) reg.addEventListener('click',()=>submit('/api/auth/register'));
  if(login) login.addEventListener('click',()=>submit('/api/auth/login'));
  if(out) out.addEventListener('click',logout);
  refresh();
})();
