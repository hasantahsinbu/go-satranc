const fs=require('fs');
const path=require('path');
const vm=require('vm');
const assert=require('assert');

const root=path.resolve(__dirname,'..');
const calls=[], events=[], listeners={}, reloads=[];
function element(id){
  return {
    id, hidden:false, textContent:'', innerHTML:'', value:'', title:'',
    style:{}, children:[],
    addEventListener(type,fn){ (listeners[id]=listeners[id]||{})[type]=fn; },
    appendChild(child){ this.children.push(child); },
    append(...children){ this.children.push(...children); },
    setAttribute(name,value){ this[name]=value; },
    querySelectorAll(){ return []; },
    dispatchEvent(){ return true; }
  };
}
const elements={};
function byId(id){ if(!elements[id]) elements[id]=element(id); return elements[id]; }
const store=new Map();
const storage={
  getItem:k=>store.has(k)?store.get(k):null,
  setItem:(k,v)=>store.set(k,String(v)),
  removeItem:k=>store.delete(k)
};
store.set('satranc-auth-token','token123');

class CustomEvent{
  constructor(type,init){ this.type=type; this.detail=(init&&init.detail)||null; }
}
const window={
  GS:{
    $:byId,
    api:(url,body,opts)=>fetch(url,Object.assign({method:body?'POST':'GET'},opts||{})),
    toast:()=>{},
    safeStorageGet:k=>storage.getItem(k),
    safeStorageSet:(k,v)=>storage.setItem(k,v),
    safeStorageRemove:k=>storage.removeItem(k),
    updateAccountBadge:user=>{ byId('accountBadge').textContent=(user&&user.username)||'Misafir'; },
    setAccountState:(user,ratings)=>{ window.GS.user=user; window.GS.accountUser=user; },
    clearAccountState:()=>{ window.GS.user=null; window.GS.session=null; window.GS.accountUser=null; }
  },
  location:{href:'/account',reload:()=>reloads.push(true)},
  addEventListener(type,fn){ (listeners.window=listeners.window||{})[type]=fn; },
  dispatchEvent(ev){ events.push(ev); const fn=listeners.window&&listeners.window[ev.type]; if(fn) fn(ev); return true; }
};
window.window=window;
window.GSAccount={};

function delayed(value,ms){
  return new Promise(resolve=>setTimeout(()=>resolve(value),ms));
}
function fetchStub(url,opts){
  calls.push({url,opts:opts||{}});
  if(url==='/api/me') return delayed({ok:true,json:()=>Promise.resolve({ok:true,authenticated:true,user:{id:'u1',username:'tester'}})},10);
  if(url==='/api/ratings/me') return Promise.resolve({ok:true,json:()=>Promise.resolve({ok:true,ratings:[{variant:'standard',rating:1500,deviation:350}]})});
  if(url==='/api/logout') return delayed({ok:true,json:()=>Promise.resolve({ok:true})},30);
  return Promise.resolve({ok:true,json:()=>Promise.resolve({ok:true})});
}
const document={
  body:{dataset:{page:'account'}},
  getElementById:byId,
  createElement:()=>element('dynamic'),
  querySelector:()=>null,
  querySelectorAll:()=>[]
};
const sandbox={window,document,localStorage:storage,sessionStorage:storage,
  fetch:fetchStub,CustomEvent,console,setTimeout,clearTimeout};
sandbox.globalThis=sandbox;
vm.createContext(sandbox);
vm.runInContext(fs.readFileSync(path.join(root,'web/account.js'),'utf8'),sandbox,{filename:'web/account.js'});

(async()=>{
  await new Promise(r=>setTimeout(r,40));
  assert.strictEqual(byId('accountSignedInControls').hidden,false,'signed-in panel should be visible before logout');
  assert.strictEqual(byId('accountGuestControls').hidden,true,'guest panel should be hidden before logout');

  let prevented=0, stopped=0;
  const logout=listeners.accountLogoutBtn&&listeners.accountLogoutBtn.click;
  assert.strictEqual(typeof logout,'function','logout click listener not bound');
  // Start a second refresh that is still in flight when logout is clicked;
  // it must not re-apply the logged-in state afterwards.
  window.GS.initAccountPage();
  const pending=logout({preventDefault:()=>{prevented++;},stopPropagation:()=>{stopped++;}});
  assert.strictEqual(byId('accountSignedInControls').hidden,true,'DOM must swap before the fetch resolves');
  assert.strictEqual(byId('accountGuestControls').hidden,false,'guest form must show synchronously');
  await pending;
  await new Promise(r=>setTimeout(r,40));

  const ajax=calls.find(c=>c.url==='/api/logout');
  assert(ajax,'no AJAX request to /api/logout');
  assert.strictEqual(ajax.opts.method,'POST');
  assert.strictEqual(ajax.opts.credentials,'same-origin');
  assert.strictEqual(ajax.opts.cache,'no-store');
  assert.strictEqual(ajax.opts.headers['X-Requested-With'],'XMLHttpRequest');
  assert(prevented>0&&stopped>0,'click event not prevented/stopped');
  assert.strictEqual(byId('accountSignedInControls').hidden,true,'signed-in panel not hidden');
  assert.strictEqual(byId('accountSignedInControls').style.display,'none');
  assert.strictEqual(byId('accountGuestControls').hidden,false,'guest panel not shown');
  assert.strictEqual(byId('accountGuestControls').style.display,'');
  assert.strictEqual(byId('accountRatings').hidden,true,'ratings panel not hidden');
  assert.strictEqual(byId('accountStatus').textContent,'','status not cleared');
  assert(['Misafir','Giriş Yap'].includes(byId('accountBadge').textContent),'header badge not reset to guest');
  assert(events.some(e=>e.type==='gs:auth-changed'&&e.detail&&e.detail.user===null),'gs:auth-changed not dispatched');
  assert.strictEqual(storage.getItem('satranc-auth-token'),null,'auth token still in storage');
  assert.strictEqual(window.GS.user,null,'GS.user not cleared');
  assert.strictEqual(window.GS.session,null,'GS.session not cleared');
  assert.strictEqual(reloads.length,0,'logout triggered a page reload');

  const meCall=calls.find(c=>c.url==='/api/me');
  assert(meCall,'GET /api/me not called');
  assert.strictEqual(meCall.opts.credentials,'same-origin');
  assert.strictEqual(meCall.opts.cache,'no-store');

  console.log('logout DOM smoke: PASS');
})().catch(err=>{ console.error('logout DOM smoke: FAIL',err.message); process.exit(1); });

// Cross-tab invalidation is wired in web/shared.js: BroadcastChannel is the
// fast path and the localStorage 'storage' event is the fallback. Run the real
// wiring block in a VM to prove both paths call clearAccountState.
{
  const shared=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
  const start=shared.indexOf('  // A logout on any tab');
  const end=shared.indexOf("  window.addEventListener('gsaccount:changed'",start);
  assert(start>=0&&end>start,'cross-tab logout wiring not found in web/shared.js');
  const wiring=shared.slice(start,end);
  const prelude=`
    let accountState={user:{username:'tester'},ratings:[]};
    function updateAccountBadge(){}
    function $(id){ return elements[id]||(elements[id]={id,hidden:false,textContent:'',style:{}}); }
    function clearAccountState(){
      accountState={user:null,ratings:[]};
      if(window.GS){ window.GS.user=null; window.GS.session=null; }
      updateAccountBadge(null);
      const lobby=$('accountRatingLobby'); if(lobby){ lobby.hidden=true; lobby.textContent=''; }
      const bottom=$('accountRatingBottom'); if(bottom) bottom.textContent='';
    }
  `;

  function runWiring(withChannel){
    const elements={};
    const handlers={};
    const posted=[];
    const window={
      GS:{user:{username:'tester'},session:'s1'},
      addEventListener(type,fn){ (handlers[type]=handlers[type]||[]).push(fn); },
    };
    const channel={
      addEventListener(type,fn){ handlers['channel:'+type]=fn; },
      postMessage(data){ posted.push(data); if(handlers['channel:message']) handlers['channel:message']({data}); },
      close(){}
    };
    const sandbox={
      window, elements,
      BroadcastChannel: withChannel?function(name){ assert.strictEqual(name,'go-satranc-auth'); return channel; }:undefined,
    };
    sandbox.globalThis=sandbox;
    vm.createContext(sandbox);
    vm.runInContext(prelude+wiring+'\nstate=()=>accountState;',sandbox);
    return {state:sandbox.state,handlers,posted,window,channel};
  }

  const fast=runWiring(true);
  assert.strictEqual(typeof fast.handlers['channel:message'],'function','BroadcastChannel listener not installed');
  assert.strictEqual(typeof fast.handlers.storage[0],'function','storage fallback listener not installed');
  assert.strictEqual(fast.state().user.username,'tester');
  fast.channel.postMessage({type:'logout'});
  assert.strictEqual(fast.state().user,null,'BroadcastChannel logout did not clear account state');
  assert.strictEqual(fast.window.GS.session,null,'BroadcastChannel logout did not clear the session');
  assert.deepStrictEqual(fast.posted,[{type:'logout'}],'logout message was not posted');

  const fallback=runWiring(true);
  fallback.handlers.storage[0]({key:'go-satranc-logout'});
  assert.strictEqual(fallback.state().user,null,'storage-event logout did not clear account state');
  fallback.handlers.storage[0]({key:'unrelated'});
  assert.strictEqual(fallback.state().user,null,'unrelated storage key must not restore state');

  const noChannel=runWiring(false);
  assert.strictEqual(typeof noChannel.handlers.storage[0],'function','storage fallback missing without BroadcastChannel');
  noChannel.handlers.storage[0]({key:'go-satranc-logout'});
  assert.strictEqual(noChannel.state().user,null,'storage fallback failed without BroadcastChannel');

  console.log('logout cross-tab fallback smoke: PASS');
}
