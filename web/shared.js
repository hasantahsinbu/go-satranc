(function(){
  "use strict";
  const CONFIG={
    timers:{toast:1800,float:2200,floatDedup:1500,idbOpen:1500,saveDebounce:120,
            clock:100,suppressClick:50,expiredNotice:5000,ping:8000,
            pollEval:3000,pollAI:350,pollRoom:400},
    ui:{dragThreshold:6,boardMaxWidth:420,evalWidth:26,ghostSize:52,
        lowClockMs:10000,tenSecondTenths:20000},
    review:{best:-10,good:-50,inaccuracy:-120,mistake:-250},
    eval:{divisor:400,minPct:2,maxPct:98,mateCp:10000}
  };
  const $ = id => document.getElementById(id);
  const formatSanTR = (window.GSCore && window.GSCore.formatSanTR) || (san => String(san == null ? '' : san));
  const PAGE = document.body && document.body.dataset.page || 'play';
  function on(id,type,fn,opts){ const el=$(id); if(el) el.addEventListener(type,fn,opts); return el; }
  const boardEl=$('board'), historyEl=$('history'), statusPill=$('statusPill');
  const clockTop=$('clockTop'), clockBottom=$('clockBottom');
  const menuView=$('menuView'), gameView=$('game'), roomPanel=$('roomPanel');
  const promoModal=$('promoModal'), drawModal=$('drawModal');
  const PIECE={1:'wp',2:'wn',3:'wb',4:'wr',5:'wq',6:'wk','-1':'bp','-2':'bn','-3':'bb','-4':'br','-5':'bq','-6':'bk'};

  let gameId=null, state=null, selected=null, orientation='w';
  let queuedPremove=null, premoveFrom=null, premoveBusy=false;
  let premoveQueue=[]; // ordered FIFO of up to three queued moves
  let pocketSelected=null; // Crazyhouse drop piece letter (Q/R/B/N/P)
  let clockRef={white:180000,black:180000,active:'w',t:performance.now(),frozen:true};
  let clockTimer=null, lastLowSecond=-1;
  let lastSoundMoves=0, lastStatus='playing', pendingPromo=null, toastTimer=null, audioCtx=null;
  let audioMaster=null, audioUnlocked=false;
  let dragState=null, suppressClick=false, moveInFlight=false, annotationCompletedAt=0;

  // Review & multiplayer session state.
  let viewState=null, reviewSnapshots=[], reviewIndex=-1, seatToken=null;
  const SESSION_KEY='satranc-seat-session';
  function safeStorageGet(key){ try{ return localStorage.getItem(key); }catch(e){ return null; } }
  function safeStorageSet(key,value){ try{ localStorage.setItem(key,value); }catch(e){} }
  function safeStorageRemove(key){ try{ localStorage.removeItem(key); }catch(e){} }

  // -------------------------------------------------------------------------
  // Blindfold play: the persisted device setting hides piece glyphs while the
  // square nodes, coordinates, move targets and pointer/keyboard input remain
  // untouched. Peek is a bounded 3-use reveal per game (1.5s, then cooldown).
  // -------------------------------------------------------------------------
  const blindfold = (window.GSCore && window.GSCore.blindfold)
    ? window.GSCore.blindfold.create({
        document: document,
        key: 'blindfoldMode',
        get: safeStorageGet,
        set: safeStorageSet,
        onChange: () => syncBlindfoldUI(),
        onRevealEnd: () => syncBlindfoldUI(),
        onReset: () => syncBlindfoldUI()
      })
    : null;
  window.GSBlindfold = blindfold;
  let blindfoldSyncTimer=null;
  if(blindfold) blindfold.init();
  function setBlindfoldText(id, text){ const el=$(id); if(el) el.textContent=text; }
  function syncBlindfoldUI(){
    const enabled = !!(blindfold && blindfold.enabled);
    const remaining = blindfold ? blindfold.remaining : 0;
    const revealing = !!(blindfold && blindfold.revealing);
    const cooling = !!(blindfold && blindfold.cooldownUntil > Date.now());
    if(cooling && !blindfoldSyncTimer){
      blindfoldSyncTimer=setTimeout(()=>{ blindfoldSyncTimer=null; syncBlindfoldUI(); },
        Math.max(40, blindfold.cooldownUntil-Date.now()+40));
    }else if(!cooling && blindfoldSyncTimer){
      clearTimeout(blindfoldSyncTimer); blindfoldSyncTimer=null;
    }
    ['playBlindfoldToggle','playBlindfoldSetupToggle','analysisBlindfoldToggle','blindfoldToggle'].forEach(id=>{
      const el=$(id); if(el) el.checked=enabled;
    });
    const msg = blindfold ? blindfold.statusText() : 'Kör mod kapalı';
    setBlindfoldText('blindfoldStatus', msg);
    setBlindfoldText('analysisBlindfoldStatus', msg);
    ['playPeekBtn','analysisPeekBtn'].forEach(id=>{
      const el=$(id); if(!el) return;
      el.textContent = enabled ? ('Göz at (' + remaining + ')') : 'Göz at';
      el.disabled = !enabled || remaining <= 0 || revealing || cooling;
      el.title = enabled ? 'Taşları 1,5 saniye göster' : 'Önce kör modu açın';
    });
    const moves = $('blindfoldMoves');
    if(moves) moves.hidden = !enabled;
    const historyPanel = $('historyPanel');
    if(historyPanel) historyPanel.hidden = enabled;
    if(enabled) renderBlindfoldMoves();
  }
  function peekBlindfold(){
    if(!blindfold) return;
    const result = blindfold.peek();
    if(!result.ok && result.reason === 'cooldown' && result.wait){
      setTimeout(syncBlindfoldUI, result.wait + 40);
    }
    if(!result.ok && result.reason === 'empty') toast('Göz atma hakkı bitti');
    syncBlindfoldUI();
  }
  ['playBlindfoldToggle','playBlindfoldSetupToggle','analysisBlindfoldToggle','blindfoldToggle'].forEach(id=>{
    on(id,'change',event=>{ if(blindfold) blindfold.setEnabled(!!(event.target&&event.target.checked)); });
  });
  on('playPeekBtn','click',peekBlindfold);
  on('analysisPeekBtn','click',peekBlindfold);
  let accountState={user:null,ratings:[]};
  function updateAccountBadge(user){
    const badge=$('accountBadge'); if(!badge) return;
    badge.textContent=(user&&user.username)||'Misafir';
    badge.setAttribute('aria-label',user?('Hesap: '+user.username):'Giriş Yap');
    badge.title=user?('Hesap: '+user.username):'Giriş Yap';
  }
  function setAccountState(user,ratings){
    config.registered=!!user;
    accountState={user:user||null,ratings:Array.isArray(ratings)?ratings.slice():[]};
    updateAccountBadge(accountState.user);
  }
  function clearAccountState(){
    config.registered=false;
    accountState={user:null,ratings:[]};
    if(window.GS){ window.GS.user=null; window.GS.session=null; }
    updateAccountBadge(null);
    const lobby=$('accountRatingLobby'); if(lobby){ lobby.hidden=true; lobby.textContent=''; }
    const bottom=$('accountRatingBottom'); if(bottom) bottom.textContent='';
  }
  // A logout on any tab or device invalidates this tab too. BroadcastChannel
  // is the fast path; the localStorage event is the fallback.
  try{
    if(typeof BroadcastChannel!=='undefined'){
      const authChannel=new BroadcastChannel('go-satranc-auth');
      authChannel.addEventListener('message',e=>{
        if(e.data&&e.data.type==='logout') clearAccountState();
      });
    }
  }catch(e){}
  window.addEventListener('storage',e=>{
    if(e.key==='go-satranc-logout') clearAccountState();
  });
  window.addEventListener('gsaccount:changed',e=>{
    const detail=(e&&e.detail)||{};
    setAccountState(detail.user,detail.ratings);
  });
  window.addEventListener('gs:auth-changed',e=>{
    const user=(e&&e.detail&&e.detail.user)||null;
    if(user) setAccountState(user,[]); else clearAccountState();
  });
  function saveSeatSession(room,token,role){
    safeStorageSet(SESSION_KEY,JSON.stringify({roomId:room,role:role,seatToken:token}));
  }
  function loadSeatSession(){
    try{ return JSON.parse(safeStorageGet(SESSION_KEY)||'null'); }catch(e){ return null; }
  }
  function clearSeatSession(){ safeStorageRemove(SESSION_KEY); }
  let mode='ai', roomId=null, clientId=null, seat=null, roomState=null, transport=null;
  let directStream=null, lastAppliedVersion=0, lastEventSeq=0, spectatorId=null;
  let config={transportMode:'ably',ablyKeyConfigured:false};
  let lastDrawOffer='', bannerShownForRoom=null, pingTimer=null;
  let gameInitialFen='', finishedGameCapture=null;
  let lastRenderedMoveCount=-1;

  // Centralised application store. Accessors keep the existing functions
  // working while giving every domain a single, explicit reset boundary.
  const APP={
    game:{
      get id(){return gameId;}, set id(v){gameId=v;},
      get state(){return state;}, set state(v){state=v;},
      get selected(){return selected;}, set selected(v){selected=v;},
      get orientation(){return orientation;}, set orientation(v){orientation=v;},
      get queuedPremove(){return premoveQueue[0]||null;},
      set queuedPremove(v){ premoveQueue=v?[v]:[]; queuedPremove=premoveQueue[0]||null; },
      get premoveQueue(){return premoveQueue;}, set premoveQueue(v){premoveQueue=v||[]; queuedPremove=premoveQueue[0]||null;},
      get pendingPromo(){return pendingPromo;}, set pendingPromo(v){pendingPromo=v;},
      reset(){
        selected=null; queuedPremove=null; premoveQueue=[]; premoveFrom=null; premoveBusy=false;
        moveInFlight=false; pendingPromo=null; orientation='w';
        lastSoundMoves=0; lastStatus='playing'; lastLowSecond=-1;
        dragState=null; suppressClick=false;
        APP.annotations.reset();
      }
    },
    session:{
      get mode(){return mode;}, set mode(v){mode=v;},
      get roomId(){return roomId;}, set roomId(v){roomId=v;},
      get clientId(){return clientId;}, set clientId(v){clientId=v;},
      get seat(){return seat;}, set seat(v){seat=v;},
      get token(){return seatToken;}, set token(v){seatToken=v;},
      reset(){
        clearSeatSession(); seatToken=null; mode='ai'; roomId=null;
        clientId=null; seat=null; spectatorId=null; roomState=null; lastAppliedVersion=0; lastEventSeq=0;
        lastDrawOffer=''; bannerShownForRoom=null;
      }
    },
    transport:{
      get current(){return transport;}, set current(v){transport=v;},
      get stream(){return directStream;}, set stream(v){directStream=v;},
      reset(){
        if(directStream){ directStream.close(); directStream=null; }
        if(transport){ transport.close(); transport=null; }
        if(pingTimer){ clearInterval(pingTimer); pingTimer=null; }
      }
    },
    review:{
      get index(){return reviewIndex;}, set index(v){reviewIndex=v;},
      get snapshots(){return reviewSnapshots;}, set snapshots(v){reviewSnapshots=v;},
      get view(){return viewState;}, set view(v){viewState=v;},
      reset(){ viewState=null; reviewSnapshots=[]; reviewIndex=-1; }
    },
    clock:{
      get ref(){return clockRef;}, get timer(){return clockTimer;},
      reset(){ freezeClocks(); lastLowSecond=-1; }
    },
    audio:{ get ctx(){return audioCtx;}, set ctx(v){audioCtx=v;} },
    // Stable facade: mutating GS.appearance must reach the live object even
    // after IndexedDB asynchronously replaces the internal appearance value.
    appearance:new Proxy({},{
      get(_,key){return appearance[key];},
      set(_,key,value){appearance[key]=value; return true;}
    }),
    theme:{ get value(){return appearance;}, set value(v){appearance=v;} },
    annotations:{
      squares:[], arrows:[], arrowMode:false, drawing:null,
      reset(){ this.squares=[]; this.arrows=[]; this.drawing=null; renderAnnotations(); }
    }
  };

  // -------------------------------------------------------------------------
  // Realtime transport abstraction. Both implementations deliver normalised
  // events to the same handler; only the wiring differs.
  // -------------------------------------------------------------------------
  class RealtimeTransport {
    constructor(opts){ this.opts=opts; this.handlers=[]; this.closed=false; }
    onEvent(fn){ this.handlers.push(fn); return () => { this.handlers=this.handlers.filter(h=>h!==fn); }; }
    emit(ev){ if(!this.closed) this.handlers.forEach(fn=>{ try{fn(ev);}catch(e){console.error(e);} }); }
    connect(){}
    close(){ this.closed=true; }
  }

  // Built-in transport: Server-Sent Events pushed by the Go hub. All actions
  // still go through authoritative HTTP POST endpoints.
  class InternalTransport extends RealtimeTransport {
    connect(){
      if(typeof EventSource==='undefined') return; // fall back to HTTP polling
      const q='roomId='+encodeURIComponent(this.opts.roomId)+'&clientId='+encodeURIComponent(this.opts.clientId||'')+
        '&spectatorId='+encodeURIComponent(spectatorId||'');
      this.es=new EventSource('/api/room/events?'+q);
      ['hello','state','reaction','chat','signal'].forEach(name=>{
        this.es.addEventListener(name,e=>{
          try{ this.emit({type:name,data:JSON.parse(e.data)}); }
          catch(err){ console.warn('bad SSE payload',err); }
        });
      });
      this.es.addEventListener('presence',e=>{ try{ this.emit({type:'presence',data:JSON.parse(e.data)}); }catch(err){} });
      this.es.onerror=()=>{ /* EventSource reconnects automatically */ };
    }
    send(type,data){
      api('/api/room/signal',{roomId:this.opts.roomId,clientId:seatToken||this.opts.clientId,type:type,data:data}).catch(()=>{});
    }
    close(){ super.close(); if(this.es) this.es.close(); }
  }

  // Ably transport: pub/sub + Presence via the Ably JS SDK, authenticated by
  // our standard-library HMAC token endpoint.
  class AblyTransport extends RealtimeTransport {
    connect(){
      if(typeof Ably==='undefined') throw new Error('Ably SDK not loaded');
      if(!config.ablyKeyConfigured) throw new Error('Sunucuda Ably API anahtarı yapılandırılmadı');
      const authUrl='/api/ably-token?clientId='+encodeURIComponent(this.opts.clientId||'')
        +'&roomId='+encodeURIComponent(this.opts.roomId||'')
        +(this.opts.spectatorId?'&spectatorId='+encodeURIComponent(this.opts.spectatorId):'');
      this.ably=new Ably.Realtime({authUrl:authUrl,clientId:this.opts.clientId||undefined});
      this.channel=this.ably.channels.get('room:'+this.opts.roomId);
      this.channel.subscribe(msg=>this.emit({type:msg.name||'state',data:msg.data}));
      try{
        this.channel.presence.subscribe('enter',m=>this.emit({type:'presence',data:{action:'enter',member:m}}));
        this.channel.presence.subscribe('leave',m=>this.emit({type:'presence',data:{action:'leave',member:m}}));
        this.channel.presence.enter({clientId:this.opts.clientId,seat:this.opts.seat});
      }catch(e){ /* presence is best-effort; server state remains authoritative */ }
      this.ably.connection.on('failed',()=>this.emit({type:'transport_failed'}));
    }
    send(type,data){ try{ if(this.channel) this.channel.publish(type,data); }catch(e){} }
    close(){
      super.close();
      try{ if(this.channel) this.channel.presence.leave(); }catch(e){}
      try{ if(this.ably) this.ably.close(); }catch(e){}
    }
  }

  const RealtimeManager={
    create(opts){
      if(config.transportMode==='ably'){
        try{ const t=new AblyTransport(opts); t.connect(); return t; }
        catch(e){ console.warn('Ably unavailable, using built-in transport:',e.message); }
      }
      const t=new InternalTransport(opts); t.connect(); return t;
    }
  };

  // -------------------------------------------------------------------------
  // Generic helpers
  // -------------------------------------------------------------------------
  function trErrorText(msg){
    let t=String(msg==null?'':msg);
    if(t==='Failed to fetch'||t==='Load failed'||t.indexOf('NetworkError when attempting to fetch resource')>=0)
      return 'Sunucuya ulaşılamadı. Bağlantınızı kontrol edip tekrar deneyin.';
    if(t==='invalid credentials') return 'Geçersiz kimlik bilgileri';
    if(t.indexOf('authentication required')>=0) return 'Bu işlem için giriş yapılmalı';
    if(t.indexOf('unsupported or corrupt image')>=0) return 'Desteklenmeyen veya bozuk görsel';
    if(t.indexOf('invalid FEN:')===0){
      let rest=t.slice('invalid FEN:'.length).trim();
      rest=rest.replace(/FEN must have 6 or 7 fields, got (\d+)/,'FEN 6 veya 7 alan içermeli, bulunan $1')
        .replace(/FEN must have exactly 6 fields, got (\d+)/,'FEN tam 6 alan içermeli, bulunan $1')
        .replace(/^invalid FEN board dimensions$/,'tahta boyutları geçersiz')
        .replace(/^invalid FEN board$/,'tahta düzeni geçersiz')
        .replace(/invalid FEN piece "(.)"/,'geçersiz taş: $1')
        .replace(/invalid FEN side "(.)"/,'geçersiz sıra: $1')
        .replace(/invalid FEN en passant "(.*)"/,'geçersiz en passant karesi: $1');
      return 'Geçersiz FEN: '+rest;
    }
    return t;
  }
  function toast(msg){
    let el=$('toast');
    if(!el){
      el=document.createElement('div'); el.id='toast'; el.className='toast'; el.hidden=true;
      document.body.appendChild(el);
    }
    el.setAttribute('role','status'); el.setAttribute('aria-live','polite');
    el.textContent=trErrorText(msg); el.hidden=false;
    clearTimeout(toastTimer); toastTimer=setTimeout(()=>el.hidden=true,CONFIG.timers.toast);
  }
  function floatEvent(payload,type){
    if(!payload||!state) return;
    const text=type==='chat'?payload.text:(payload.emoji||payload.text||'');
    if(!text) return;
    // Ably and the direct SSE stream can both deliver the same reaction.
    const key=type+'|'+text+'|'+Math.floor(Date.now()/CONFIG.timers.floatDedup);
    if(floatSeen.has(key)) return;
    floatSeen.set(key,Date.now());
    if(floatSeen.size>64) floatSeen.clear();
    const layer=$('floatLayer');
    const el=document.createElement('div');
    el.className='float-item'+(type==='chat'?' float-chat':'');
    el.textContent=text;
    const board=boardEl.getBoundingClientRect();
    el.style.left=Math.max(8,board.left+board.width*(0.15+Math.random()*0.6))+'px';
    el.style.top=Math.max(8,board.top+board.height*(0.25+Math.random()*0.45))+'px';
    layer.appendChild(el);
    setTimeout(()=>el.remove(),CONFIG.timers.float);
  }
  const floatSeen=new Map();
  function sendReaction(emoji){
    if(mode!=='online'||!transport) return;
    transport.send('reaction',{emoji:emoji,by:seat||'player'});
  }
  function escapeHTML(s){
    return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  }
  const chatSeen=new Map();
  function appendChatMessage(m){
    const log=$('chatLog'); if(!log||!m) return;
    // The POST acknowledgement, direct SSE and the optional realtime mirror
    // can all deliver the same server message. Its server-issued id (or the
    // immutable legacy tuple) is the event identity, so render it exactly once.
    const identity=m.id?'id:'+m.id:[m.from,m.at,m.role,m.emoji,m.text].join('|');
    const key=roomId+'|'+identity;
    if(chatSeen.has(key)) return;
    chatSeen.set(key,true);
    if(chatSeen.size>200) chatSeen.delete(chatSeen.keys().next().value);
    if(window.GSChatPrefs&&m.from&&window.GSChatPrefs.muted(m.from)) return;
    if(m.from) window.GS.lastChatFrom=m.from;
    // Keep the reader's place when older messages are being reviewed; only
    // follow new chat when the log was already near the bottom.
    const follow=log.scrollHeight-log.scrollTop-log.clientHeight<48;
    const row=document.createElement('div'); row.className='chat-msg';
    const role=m.role||'player';
    row.innerHTML='<span class="chat-role '+escapeHTML(role)+'">'+escapeHTML(role)+'</span>'
      +(m.emoji?escapeHTML(m.emoji)+' ':'')+escapeHTML(m.text||'');
    log.appendChild(row);
    while(log.childElementCount>50) log.removeChild(log.firstChild);
    if(follow) log.scrollTop=log.scrollHeight;
  }
  async function sendChat(text,emoji){
    if(mode!=='online'||!roomId) return false;
    const prefs=window.GSChatPrefs;
    if(text&&prefs&&prefs.quickOnly()&&!prefs.isQuickText(text)){
      toast('Sadece hızlı mesajlara izin verilir');
      return false;
    }
    const credential=spectatorId||seatToken||clientId;
    try{
      const d=await api('/api/rooms/'+encodeURIComponent(roomId)+'/chat',
        {clientId:credential,text:text||'',emoji:emoji||''});
      if(d&&d.error){ toast(d.error); return false; }
      if(d&&d.ok){ appendChatMessage(d); return true; }
    }catch(e){ toast(e&&e.message?e.message:'Mesaj gönderilemedi'); }
    return false;
  }
  function fmt(ms){
    if(!isFinite(ms)||ms<0) ms=0;
    const total=Math.floor(ms/1000), m=Math.floor(total/60), s=total%60;
    if(ms<CONFIG.ui.tenSecondTenths){ return m+':'+String(s).padStart(2,'0')+'.'+Math.floor((ms%1000)/100); }
    return m+':'+String(s).padStart(2,'0');
  }
  const TIME_PRESETS={
    '1+0':[60,0], '3+0':[180,0], '3+2':[180,2], '10+0':[600,0],
    'bullet1':[60,0], 'blitz3':[180,0], 'rapid10':[600,0], 'casual':[0,0], 'unlimited':[0,0]
  };
  function timeControl(){
    // Pages that create games (editor, tournaments) may not render the lobby
    // time-control select; fall back to the standard 3+0 default instead of
    // throwing on a missing element.
    const select=$('timeControl');
    const id=select?select.value:'3+0';
    if(id==='custom'){
      const baseEl=$('baseSeconds'), incEl=$('incrementSeconds');
      const base=Math.min(86400,Math.max(1,parseInt(baseEl&&baseEl.value,10)||180));
      const inc=Math.min(600,Math.max(0,parseInt(incEl&&incEl.value,10)||0));
      return {timeControl:'custom',baseSeconds:base,incrementSeconds:inc};
    }
    const [baseSeconds,incrementSeconds]=TIME_PRESETS[id]||[180,0];
    return {timeControl:id,baseSeconds:baseSeconds,incrementSeconds:incrementSeconds};
  }
  function settings(){
    return Object.assign(timeControl(),{side:$('side').value,difficulty:$('difficulty').value,
      persona:$('persona')?$('persona').value:'balanced',variant:$('variant')?$('variant').value:'standard'});
  }
  const personaControl=$('persona');
  if(personaControl){
    const savedPersona=safeStorageGet('satranc-persona');
    if(savedPersona&&Array.from(personaControl.options).some(o=>o.value===savedPersona)) personaControl.value=savedPersona;
    personaControl.addEventListener('change',()=>safeStorageSet('satranc-persona',personaControl.value));
  }
   async function api(path,body,opts){
      const opt=body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{};
      opt.cache='no-store'; opt.credentials='same-origin';
      if(opts&&opts.method) opt.method=opts.method;
      if(opts&&opts.signal) opt.signal=opts.signal;
      if(opts&&opts.cache) opt.cache=opts.cache;
     const r=await fetch(path,opt);
    let data=null;
    try{ data=await r.json(); }
    catch(e){ throw new Error('Invalid response from server ('+r.status+')'); }
    if(!r.ok){
      // Backend errors carry {ok:false,error}; keep that shape so every
      // existing caller can show the same message and roll back cleanly.
      if(data&&typeof data==='object'&&data.error!==undefined) return data;
      throw new Error('Request failed ('+r.status+')');
    }
    return data;
  }
  // In-flight locking: rapid repeated clicks cannot start duplicate requests.
  // The button is always restored, including on failure, and stays accessible
  // to assistive technology through aria-busy.
  const inFlight=new Set();
  async function guardedButton(el,task){
    if(!el||el.disabled||inFlight.has(el)) return;
    inFlight.add(el);
    el.disabled=true; el.setAttribute('aria-busy','true');
    try{ return await task(); }
    catch(err){ toast(err&&err.message?err.message:'İşlem başarısız oldu'); }
    finally{ inFlight.delete(el); el.disabled=false; el.removeAttribute('aria-busy'); }
  }
  function renderOpeningBadge(sv){
    if(window.GSOpenings&&window.GSOpenings.renderBadge){ window.GSOpenings.renderBadge(sv); return; }
    const badge=$('openingBadge'); if(!badge) return;
    const code=sv&&sv.ecoCode||'', name=sv&&sv.openingName||'';
    badge.textContent=code||name?((code?code+' • ':'')+name):'ECO · Kitap dışı';
    badge.hidden=!sv;
  }
  function renderCheckPips(sv){
    const top=$('checkPipsTop'), bottom=$('checkPipsBottom');
    if(!top||!bottom) return;
    const is3=(sv&&sv.variant)==='threecheck';
    top.hidden=bottom.hidden=!is3;
    if(!is3) return;
    const wc=sv.whiteChecks||0, bc=sv.blackChecks||0;
    const pips=(n)=>[0,1,2].map(i=>'<i class="'+(i<n?'on':'')+'"></i>').join('');
    const topIsWhite=orientation==='b';
    const topCount=topIsWhite?wc:bc, botCount=topIsWhite?bc:wc;
    top.setAttribute('role','img'); top.setAttribute('aria-label',(topIsWhite?'Beyaz':'Siyah')+' şahları: '+topCount+'/3');
    bottom.setAttribute('role','img'); bottom.setAttribute('aria-label',(topIsWhite?'Siyah':'Beyaz')+' şahları: '+botCount+'/3');
    top.innerHTML=pips(topCount);
    bottom.innerHTML=pips(botCount);
  }
  function setConn(mode,text){
    $('connPill').hidden=false;
    $('connText').removeAttribute('data-network-lost');
    $('connText').textContent=text;
    $('connDot').className='dot '+(mode==='on'?'on':mode==='off'?'off':'');
  }

  // -------------------------------------------------------------------------
  // Appearance & theme customisation. Settings and uploaded binary assets are
  // stored in IndexedDB so large audio/image files never touch localStorage.
  // -------------------------------------------------------------------------
  const PIECE_KEYS=['wp','wn','wb','wr','wq','wk','bp','bn','bb','br','bq','bk'];
  const PIECE_TYPES={p:1,n:2,b:3,r:4,q:5,k:6};
  function svgTexture(bg,detail){
    const svg='<svg xmlns="http://www.w3.org/2000/svg" width="120" height="120"><rect width="120" height="120" fill="'+bg+'"/>'+detail+'</svg>';
    return 'data:image/svg+xml,'+encodeURIComponent(svg);
  }
  const BOARD_PRESETS={
    classic:{name:'Lichess Classic Brown Wood',light:'#f0d9b5',dark:'#b58863',
      texture:svgTexture('#ffffff','<g stroke="#8b6a48" stroke-width="1" opacity=".18"><path d="M0 18Q30 14 60 18T120 18"/><path d="M0 52Q30 48 60 52T120 52"/><path d="M0 88Q30 84 60 88T120 88"/></g>')},
    green:{name:'Tournament Green & Cream',light:'#eeeed2',dark:'#769656',
      texture:svgTexture('#ffffff','<g fill="#4f7942" opacity=".10"><circle cx="20" cy="20" r="3"/><circle cx="80" cy="60" r="2"/><circle cx="45" cy="95" r="3"/></g>')},
    marble:{name:'Blue Marble',light:'#d7e6ef',dark:'#4a6f8c',
      texture:svgTexture('#ffffff','<g stroke="#5b86a8" fill="none" opacity=".28"><path d="M-10 70Q35 30 70 72T130 55"/><path d="M-10 95Q40 55 85 98T130 82"/></g>')},
    walnut:{name:'Walnut Wood Grain',light:'#d6b48c',dark:'#6b4429',
      texture:svgTexture('#ffffff','<g stroke="#4a2f1b" fill="none" opacity=".30"><path d="M0 12Q40 4 80 14T120 10"/><path d="M0 62Q40 54 80 64T120 60"/><path d="M0 104Q40 96 80 106T120 102"/></g>')},
    ice:{name:'Ice & Slate',light:'#dbe7ef',dark:'#566c82',
      texture:svgTexture('#ffffff','<g stroke="#7fa0b8" stroke-width="1" opacity=".25"><path d="M0 0h120M0 40h120M0 80h120M0 0v120M40 0v120M80 0v120"/></g>')},
    newspaper:{name:'Newspaper High-Contrast',light:'#f4f1e8',dark:'#20242b',
      texture:svgTexture('#ffffff','<g stroke="#111" stroke-width="1" opacity=".10"><path d="M0 10h120M0 30h120M0 50h120M0 70h120M0 90h120M0 110h120"/></g>')},
    ocean:{name:'Ocean Slate (legacy)',light:'#cbd7e0',dark:'#4a6b82',texture:''},
    midnight:{name:'Midnight Dark (legacy)',light:'#4a4f5e',dark:'#1c2029',texture:''}
  };
  const BOARD_ORDER=['classic','green','marble','walnut','ice','newspaper'];
  const BG_PRESETS={deep:'#0e1015',slate:'linear-gradient(160deg,#1b2230,#0e1015)',oled:'#000000'};
  // V30-34: six zero-asset sound kinds are synthesized with Web Audio only.
  const SOUND_KINDS=['move','capture','check','castle','end','tick'];
  const SOUND_SLOTS=[{key:'move',label:'Hamle'},{key:'capture',label:'Yeme'},
                     {key:'check',label:'Şah'},{key:'end',label:'Oyun bitti'}];
  const ALLOWED={
    image:{extensions:['.png','.jpg','.jpeg','.webp','.svg','.ico'],maxBytes:8*1024*1024},
    audio:{extensions:['.mp3','.wav','.ogg'],maxBytes:12*1024*1024}
  };
  const acceptOf=kind=>ALLOWED[kind].extensions.join(',');

  // Each pack combines a filtered noise transient with a resonant wooden,
  // metallic or synthetic body — no samples and no external dependencies.
  const SOUND_PACKS=[
    {id:'classic',name:'Wood',tones:[180,260],type:'triangle',noiseFreq:1500,noiseQ:0.8,noiseGain:.13,bodyGain:.16,decay:.14,tick:[520,.04]},
    {id:'clack',name:'Tournament Clack',tones:[140,210,310],type:'square',noiseFreq:2600,noiseQ:1.3,noiseGain:.18,bodyGain:.20,decay:.11,tick:[620,.035]},
    {id:'marble',name:'Marble & Stone',tones:[900,1350],type:'sine',noiseFreq:5200,noiseQ:2.4,noiseGain:.14,bodyGain:.12,decay:.09,tick:[1400,.03]},
    {id:'felt',name:'Minimal',tones:[110,165],type:'sine',noiseFreq:700,noiseQ:0.5,noiseGain:.06,bodyGain:.08,decay:.18,tick:[330,.05]},
    {id:'mech',name:'Mechanical',tones:[420,640],type:'square',noiseFreq:3400,noiseQ:3.2,noiseGain:.12,bodyGain:.09,decay:.045,tick:[900,.025]},
    {id:'arcade',name:'Retro 8-Bit Arcade',tones:[660,880],type:'square',noiseFreq:1800,noiseQ:1.0,noiseGain:.05,bodyGain:.13,decay:.10,tick:[1200,.04]},
    {id:'silent',name:'Silent',tones:[],type:'sine',noiseFreq:0,noiseQ:0,noiseGain:0,bodyGain:0,decay:0,tick:[0,0]}
  ];
  // Single declarative source of truth for every selectable library. UI
  // controls are generated from these arrays; lookup maps are derived.
  // Built-in piece sets. `staunton` and `modern` use the inline Unicode
  // symbols above; the remaining sets are generated as real SVG geometry.
  function piecePalette(color){
    return color==='w'
      ? {fill:'#fafafa',stroke:'#1b1e24',accent:'#cfd4dc'}
      : {fill:'#242832',stroke:'#f2f2f2',accent:'#7b8696'};
  }
  function renderNeo(type,color){
    const p=piecePalette(color);
    const parts={
      p:'<circle cx="22.5" cy="13" r="5.5"/><path d="M17 19 Q22.5 23 28 19 L30 33 Q22.5 37 15 33 Z"/><rect x="13" y="34" width="19" height="4.5" rx="1.5"/>',
      n:'<path d="M14 35 Q11 24 18 18 L16 10 L23 15 Q29 13 31 20 L27 24 L32 29 L31 35 Z"/><circle cx="26.5" cy="19" r="1.3" fill="'+p.stroke+'"/>',
      b:'<circle cx="22.5" cy="12" r="4"/><path d="M19 17 Q14 25 18 33 L27 33 Q31 25 26 17 Z"/><rect x="14" y="34" width="17" height="4.5" rx="1.5"/><path d="M19.5 24h6" stroke="'+p.stroke+'" stroke-width="1.6"/>',
      r:'<path d="M13 13h4v4h3v-4h5v4h3v-4h4v20H13Z"/><rect x="11" y="34" width="23" height="4.5" rx="1.5"/><rect x="20" y="20" width="5" height="8" rx="1" fill="'+p.stroke+'"/>',
      q:'<path d="M12 18 L16 9 L22.5 16 L29 9 L33 18 L29 31 Q22.5 35 16 31 Z"/><circle cx="16" cy="8" r="2.4"/><circle cx="22.5" cy="7" r="2.4"/><circle cx="29" cy="8" r="2.4"/><rect x="13" y="34" width="19" height="4.5" rx="1.5"/>',
      k:'<path d="M14 19 Q22.5 13 31 19 L29 31 Q22.5 35 16 31 Z"/><rect x="20.5" y="5" width="4" height="13" rx="1"/><rect x="16.5" y="9" width="12" height="3.5" rx="1"/><rect x="13" y="34" width="19" height="4.5" rx="1.5"/>'
    };
    return '<g fill="'+p.fill+'" stroke="'+p.stroke+'" stroke-width="1.5" stroke-linejoin="round">'+parts[type]+'</g>';
  }
  function renderMedieval(type,color){
    const p=piecePalette(color);
    const parts={
      p:'<path d="M22.5 7 L27 17 L24 21 L29 33 H16 L21 21 L18 17 Z"/><rect x="13" y="34" width="19" height="4.5" rx="1"/>',
      n:'<path d="M12 35 Q10 23 17 17 L14 7 L21 14 Q28 11 31 19 L26 23 L34 28 L32 35 Z"/><path d="M16 12L19 18L15 20" fill="none" stroke="'+p.stroke+'" stroke-width="1.4"/><circle cx="27" cy="19" r="1.3" fill="'+p.stroke+'"/>',
      b:'<path d="M22.5 5 L27 13 L25 18 Q31 25 27 33 H18 Q14 25 20 18 L18 13 Z"/><path d="M20 22h5" stroke="'+p.stroke+'" stroke-width="1.7"/><rect x="13" y="34" width="19" height="4.5" rx="1"/>',
      r:'<path d="M11 9h5v4h4V9h5v4h4V9h5v25H11Z"/><rect x="19" y="17" width="7" height="10" fill="'+p.stroke+'"/><rect x="9" y="34" width="27" height="4.5" rx="1"/>',
      q:'<path d="M10 20 L13 7 L18 15 L22.5 5 L27 15 L32 7 L35 20 L30 32 H15 Z"/><circle cx="22.5" cy="9" r="2.6"/><rect x="12" y="34" width="21" height="4.5" rx="1"/>',
      k:'<path d="M12 21 Q22.5 12 33 21 L30 32 H15 Z"/><path d="M20.5 4h4v5h4v4h-4v8h-4v-8h-4V9h4Z"/><rect x="12" y="34" width="21" height="4.5" rx="1"/>'
    };
    return '<g fill="'+p.fill+'" stroke="'+p.stroke+'" stroke-width="1.6" stroke-linejoin="round">'+parts[type]+'</g>';
  }
  function renderPixel(type,color){
    const p=piecePalette(color);
    const grid={
      p:[[4,4,2,1],[3,5,4,1],[3,6,4,1],[2,7,6,1],[3,8,4,1],[2,9,6,2],[1,11,8,1],[0,12,10,2]],
      n:[[2,2,2,1],[2,3,3,1],[3,4,3,1],[3,5,4,1],[3,6,5,1],[2,7,6,1],[2,8,7,1],[1,9,8,2],[0,11,10,2]],
      b:[[4,1,2,2],[3,3,4,1],[2,4,6,2],[3,6,4,1],[2,7,6,2],[3,9,4,1],[1,10,8,1],[0,11,10,2]],
      r:[[1,2,2,2],[4,2,2,2],[7,2,2,2],[1,4,8,5],[3,5,4,3],[1,9,8,1],[0,10,10,3]],
      q:[[1,2,2,2],[3,3,2,2],[5,1,2,3],[7,3,2,2],[1,5,8,4],[2,9,6,1],[0,10,10,3]],
      k:[[4,1,2,4],[3,2,4,2],[2,6,6,3],[3,9,4,1],[1,10,8,1],[0,11,10,2]]
    };
    const rects=(grid[type]||grid.p).map(r=>'<rect x="'+(r[0]*5)+'" y="'+(r[1]*5)+'" width="'+(r[2]*5)+'" height="'+(r[3]*5)+'"/>').join('');
    return '<g shape-rendering="crispEdges" fill="'+p.fill+'" stroke="'+p.stroke+'" stroke-width="1">'+rects+'</g>';
  }
  function renderGlass(type,color){
    const p=piecePalette(color);
    const inner=renderNeo(type,color);
    return '<g stroke="'+p.stroke+'" stroke-width="3.6" fill="none" opacity=".9">'+inner.replace(/fill="[^"]*"/g,'')+'</g>'+
           '<g stroke="'+p.fill+'" stroke-width="1.4" fill="none">'+inner.replace(/fill="[^"]*"/g,'')+'</g>';
  }
  function renderLetter(type,color){
    const p=piecePalette(color);
    const letter={p:'P',n:'N',b:'B',r:'R',q:'Q',k:'K'}[type]||'P';
    return '<circle cx="22.5" cy="22.5" r="17.5" fill="'+p.fill+'" stroke="'+p.stroke+'" stroke-width="2.4"/>'+
           '<circle cx="22.5" cy="22.5" r="13.5" fill="none" stroke="'+p.accent+'" stroke-width="1"/>'+
           '<text x="22.5" y="29.5" text-anchor="middle" font-family="Arial,DejaVu Sans,sans-serif" font-size="21" font-weight="900" fill="'+p.stroke+'">'+letter+'</text>';
  }
  const PIECE_SETS=[
    {id:'staunton',label:'Classic Staunton',prefix:'',render:null},
    {id:'modern',label:'Modern Bold',prefix:'m',render:null},
    {id:'neo',label:'Neo Minimalist',prefix:'neo-',render:renderNeo},
    {id:'medieval',label:'Royal Gothic',prefix:'god-',render:renderMedieval},
    {id:'pixel',label:'Retro 8-Bit Pixel',prefix:'pix-',render:renderPixel},
    {id:'glass',label:'Crisp Outline',prefix:'gls-',render:renderGlass},
    {id:'letter',label:'Blindfold Trainer',prefix:'ltr-',render:renderLetter}
  ];
  const BG_LIBRARY=[
    {id:'deep',label:'Deep Dark',value:'#0e1015'},
    {id:'slate',label:'Slate Gradient',value:'linear-gradient(160deg,#1b2230,#0e1015)'},
    {id:'oled',label:'OLED Black',value:'#000000'}
  ];
  const REGISTRIES={
    boards:BOARD_ORDER.map(id=>Object.assign({id},BOARD_PRESETS[id])),
    backgrounds:BG_LIBRARY,
    pieces:PIECE_KEYS.map(key=>({key:key,code:(key[0]==='w'?1:-1)*PIECE_TYPES[key[1]]})),
    pieceSets:PIECE_SETS,
    sounds:SOUND_PACKS,
    soundKinds:SOUND_KINDS,
    soundSlots:SOUND_SLOTS,
    files:ALLOWED,
    times:TIME_PRESETS
  };

  function installPieceSymbols(){
    const defs=document.querySelector('svg.defs defs');
    if(!defs) return;
    REGISTRIES.pieceSets.forEach(set=>{
      if(!set.render) return;
      Object.keys(PIECE_TYPES).forEach(type=>{
        ['w','b'].forEach(color=>{
          const id=set.prefix+color+type;
          if(document.getElementById(id)) return;
          const symbol=document.createElementNS('http://www.w3.org/2000/svg','symbol');
          symbol.setAttribute('id',id);
          symbol.setAttribute('viewBox','0 0 45 45');
          symbol.innerHTML=set.render(type,color);
          defs.appendChild(symbol);
        });
      });
    });
  }
  const packById=id=>SOUND_PACKS.find(p=>p.id===id)||SOUND_PACKS[0];

  function defaultAppearance(){
    return {boardPreset:'classic',boardLight:BOARD_PRESETS.classic.light,boardDark:BOARD_PRESETS.classic.dark,
            boardTexture:null,pieceSet:'staunton',customPieces:{},soundPreset:'classic',muted:false,masterVolume:70,
             customSounds:{},bgPreset:'deep',bgColor:'#0e1015',bgImage:null,darkness:55,haptics:false};
  }
  let appearance=defaultAppearance();
  let themeGen=0;

  let themeDBPromise=null;
  const dbFallback={settings:new Map(),assets:new Map(),games:new Map(),ecoStats:new Map(),puzzleRush:new Map(),saved_analyses:new Map()};
  function openThemeDB(){
    if(!window.indexedDB) return Promise.resolve(null);
    if(themeDBPromise) return themeDBPromise;
    themeDBPromise=new Promise(resolve=>{
      let done=false;
      const finish=db=>{
        if(done) return;
        done=true;
        if(!db) themeDBPromise=null; // allow a later retry instead of caching failure
        resolve(db);
      };
      try{
        const req=indexedDB.open('go-satranc-theme',5);
        req.onupgradeneeded=()=>{
          const db=req.result;
          // v1 -> v2 stores are created only if absent; existing data survives.
          if(!db.objectStoreNames.contains('settings')) db.createObjectStore('settings');
          if(!db.objectStoreNames.contains('assets')) db.createObjectStore('assets');
          if(!db.objectStoreNames.contains('games')) db.createObjectStore('games',{keyPath:'id'});
          // v3: opening stats and Puzzle Rush high scores.
          if(!db.objectStoreNames.contains('ecoStats')) db.createObjectStore('ecoStats',{keyPath:'eco'});
          if(!db.objectStoreNames.contains('puzzleRush')) db.createObjectStore('puzzleRush',{keyPath:'id'});
          // v4: named analysis sessions.
          if(!db.objectStoreNames.contains('saved_analyses')) db.createObjectStore('saved_analyses',{keyPath:'id'});
          // v5: puzzleRush keeps its keyPath:'id' so legacy {id:'best'}
          // records remain readable; server sessions add sessionId fields.
          if(!db.objectStoreNames.contains('puzzleRush')) db.createObjectStore('puzzleRush',{keyPath:'id'});
        };
        req.onblocked=()=>finish(null);
        req.onsuccess=()=>{
          if(done){ req.result.close(); return; } // timeout already won
          req.result.onversionchange=()=>req.result.close();
          finish(req.result);
        };
        req.onerror=()=>finish(null);
        setTimeout(()=>finish(null),CONFIG.timers.idbOpen); // never block app bootstrap
      }catch(e){ finish(null); }
    });
    return themeDBPromise;
  }
  function idbDone(req){
    return new Promise((resolve,reject)=>{ req.onsuccess=()=>resolve(req.result); req.onerror=()=>reject(req.error); });
  }
  async function dbGet(store,key){
    const db=await openThemeDB();
    if(!db){ if(store==='settings'&&key==='appearance') fallbackLoadedAppearance=true; return dbFallback[store].get(key); }
    try{ return await idbDone(db.transaction(store,'readonly').objectStore(store).get(key)); }
    catch(e){ return dbFallback[store].get(key); }
  }
  async function dbSet(store,key,value){
    const db=await openThemeDB();
    if(!db){ dbFallback[store].set(key,value); return; }
    try{
      const os=db.transaction(store,'readwrite').objectStore(store);
      if(os.keyPath) await idbDone(os.put(value));
      else await idbDone(os.put(value,key));
    }
    catch(e){ dbFallback[store].set(key,value); }
  }
  async function dbDelete(store,key){
    const db=await openThemeDB();
    if(!db){ dbFallback[store].delete(key); return; }
    try{ await idbDone(db.transaction(store,'readwrite').objectStore(store).delete(key)); }
    catch(e){ dbFallback[store].delete(key); }
  }
  async function dbClear(store){
    const db=await openThemeDB();
    if(!db){ dbFallback[store].clear(); return; }
    try{ await idbDone(db.transaction(store,'readwrite').objectStore(store).clear()); }
    catch(e){ dbFallback[store].clear(); }
  }

  const assetURLs=new Map(); // key -> Promise<string>, so concurrent callers share one URL
  function assetURL(key){
    if(!key) return Promise.resolve('');
    if(assetURLs.has(key)) return assetURLs.get(key);
    const pending=(async()=>{
      try{
        const blob=await dbGet('assets',key);
        if(!blob||typeof URL.createObjectURL!=='function') return '';
        return URL.createObjectURL(blob);
      }catch(e){ return ''; }
    
})();
    assetURLs.set(key,pending);
    return pending;
  }
  function revokeAsset(key){
    const pending=assetURLs.get(key);
    assetURLs.delete(key);
    if(pending) pending.then(url=>{ if(url&&typeof URL.revokeObjectURL==='function') URL.revokeObjectURL(url); }).catch(()=>{});
  }
  async function removeAsset(key){
    if(!key) return;
    revokeAsset(key);
    await dbDelete('assets',key); // free the Blob from IndexedDB too
  }
  let saveTimer=null;
  function publishSettings(key,value){
    try{ if(window.GSCore&&window.GSCore.events&&window.GSCore.events.publishSettings)
      window.GSCore.events.publishSettings(key,value); }catch(e){}
  }
  function scheduleSave(){
    clearTimeout(saveTimer);
    saveTimer=setTimeout(()=>dbSet('settings','appearance',appearance),CONFIG.timers.saveDebounce);
  }
  async function loadAppearance(){
    const saved=await dbGet('settings','appearance');
    if(saved&&typeof saved==='object') appearance=Object.assign(defaultAppearance(),saved);
    appearance.customPieces=appearance.customPieces||{};
    appearance.customSounds=appearance.customSounds||{};
    if(appearance.pieceSet==='classic') appearance.pieceSet='staunton';
    appearance.masterVolume=Math.max(0,Math.min(100,Number(appearance.masterVolume)||0));
    if(!SOUND_PACKS.some(p=>p.id===appearance.soundPreset)) appearance.soundPreset='classic';
  }
  let fallbackLoadedAppearance=false;
  async function migrateFallback(){
    const db=await openThemeDB();
    if(!db) return;
    try{
      for(const [key,value] of dbFallback.settings) await dbSet('settings',key,value);
      for(const [key,value] of dbFallback.assets) await dbSet('assets',key,value);
      for(const [key,value] of dbFallback.games) await dbSet('games',key,value);
      for(const [key,value] of dbFallback.ecoStats) await dbSet('ecoStats',key,value);
      for(const [key,value] of dbFallback.puzzleRush) await dbSet('puzzleRush',key,value);
      for(const [key,value] of dbFallback.saved_analyses) await dbSet('saved_analyses',key,value);
      dbFallback.settings.clear();
      dbFallback.assets.clear();
      dbFallback.games.clear();
      dbFallback.ecoStats.clear();
      dbFallback.puzzleRush.clear();
      dbFallback.saved_analyses.clear();
      if(fallbackLoadedAppearance){
        fallbackLoadedAppearance=false;
        const saved=await dbGet('settings','appearance');
        if(saved&&typeof saved==='object'){ appearance=Object.assign(defaultAppearance(),saved); await applyTheme(); }
      }
      renderArchive();
    }catch(e){}
  }

  function pieceFromKey(key){
    return (key[0]==='w'?1:-1)*PIECE_TYPES[key[1]];
  }
  function pieceRef(pc){
    const key=PIECE[pc]||'wp';
    const set=REGISTRIES.pieceSets.find(s=>s.id===appearance.pieceSet)||REGISTRIES.pieceSets[0];
    return (set.prefix||'')+key;
  }
  function previewSetEl(set,pc){
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
    const use=document.createElementNS('http://www.w3.org/2000/svg','use');
    use.setAttribute('href','#'+(set.prefix||'')+(PIECE[pc]||'wp'));
    svg.appendChild(use);
    return svg;
  }
  function makePieceEl(pc){
    const key=PIECE[pc]||'wp';
    const custom=appearance.customPieces[key];
    if(custom){
      const img=document.createElement('img');
      img.className='piece-img';
      assetURL(custom).then(url=>{ if(url) img.src=url; });
      return img;
    }
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
    const use=document.createElementNS('http://www.w3.org/2000/svg','use');
    use.setAttribute('href','#'+pieceRef(pc));
    svg.appendChild(use);
    return svg;
  }
  function updatePromoPieces(){
    const promo={q:5,r:4,b:3,n:2};
    const side=(pendingPromo&&pendingPromo.premove&&state)?state.playerColor:(state?state.turn:'w');
    const sign=side==='b'?-1:1;
    document.querySelectorAll('[data-promo]').forEach(btn=>{
      btn.innerHTML='';
      btn.appendChild(makePieceEl(sign*(promo[btn.dataset.promo]||5)));
    });
  }

  function cleanupTransientTimers(){
    if(clockTimer){ clearInterval(clockTimer); clockTimer=null; }
    if(directStream){ try{ directStream.close(); }catch(e){} directStream=null; }
    if(arenaStream){ try{ arenaStream.close(); }catch(e){} arenaStream=null; }
  }
  function markActive(selector,attr,value){
    document.querySelectorAll(selector).forEach(b=>b.classList.toggle('active',b.getAttribute(attr)===value));
  }
  function renderPresetButtons(){
    const boardHost=$('boardPresets'); if(!boardHost) return;
    boardHost.innerHTML='';
    REGISTRIES.boards.forEach(entry=>{
      const key=entry.id;
      const btn=document.createElement('button');
      btn.setAttribute('data-board-preset',key);
      btn.textContent=entry.name;
      btn.onclick=()=>{
        const preset=entry;
        appearance.boardPreset=key;
        appearance.boardLight=preset.light;
        appearance.boardDark=preset.dark;
        scheduleSave(); applyTheme();
      };
      boardHost.appendChild(btn);
    });
    const soundHost=$('soundPresets');
    soundHost.innerHTML='';
    REGISTRIES.sounds.forEach(pack=>{
      const btn=document.createElement('button');
      btn.setAttribute('data-sound-preset',pack.id);
      btn.textContent=pack.name;
      btn.onclick=()=>{ appearance.soundPreset=pack.id; scheduleSave(); applyTheme(); };
      const preview=document.createElement('button');
      preview.className='secondary small';
      preview.textContent='▶ Önizle';
      preview.title='Önizle: '+pack.name;
      preview.onclick=e=>{ e.stopPropagation(); playPreview(pack.id); };
      const wrap=document.createElement('span');
      wrap.style.cssText='display:flex;gap:4px;flex:1 1 44%';
      wrap.append(btn,preview);
      soundHost.appendChild(wrap);
    });
    const bgHost=$('bgPresets');
    bgHost.innerHTML='';
    REGISTRIES.backgrounds.forEach(entry=>{
      const btn=document.createElement('button');
      btn.setAttribute('data-bg-preset',entry.id);
      btn.textContent=entry.label;
      btn.onclick=()=>{
        appearance.bgPreset=entry.id;
        appearance.bgColor=/^#/.test(entry.value)?entry.value:'#0e1015';
        scheduleSave(); applyTheme();
      };
      bgHost.appendChild(btn);
    });
    const pieceHost=$('piecePresets');
    pieceHost.innerHTML='';
    REGISTRIES.pieceSets.forEach(entry=>{
      const btn=document.createElement('button');
      btn.className='set-option';
      btn.setAttribute('data-piece-set',entry.id);
      const label=document.createElement('span');
      label.textContent=entry.label;
      const preview=document.createElement('span');
      preview.className='set-preview';
      preview.append(previewSetEl(entry,2),previewSetEl(entry,-6)); // white knight + black king
      btn.append(label,preview);
      btn.onclick=()=>{ appearance.pieceSet=entry.id; scheduleSave(); applyTheme(); };
      pieceHost.appendChild(btn);
    });
  }
  async function applyTheme(){
    const generation=++themeGen;
    const root=document.documentElement.style;
    root.setProperty('--light',appearance.boardLight);
    root.setProperty('--dark',appearance.boardDark);
    const customTexture=await assetURL(appearance.boardTexture);
    if(generation!==themeGen) return;
    const preset=appearance.boardPreset==='custom'?{texture:''}:(BOARD_PRESETS[appearance.boardPreset]||BOARD_PRESETS.classic);
    const texture=customTexture||preset.texture||'';
    root.setProperty('--sq-texture',texture?'url("'+texture+'")':'none');
    const boardElApply=$('board'); if(boardElApply) boardElApply.classList.toggle('textured',!!texture);
    const presetBg=BG_PRESETS[appearance.bgPreset]||appearance.bgColor;
    const bg=appearance.bgPreset==='custom'?appearance.bgColor:presetBg;
    const bgImage=await assetURL(appearance.bgImage);
    if(generation!==themeGen) return;
    const shade='rgba(0,0,0,'+(appearance.darkness/100)+')';
    document.body.style.background=bgImage
      ? 'linear-gradient('+shade+','+shade+'), url("'+bgImage+'"), '+bg
      : bg;
    root.setProperty('--bg',String(bg).charAt(0)==='#'?bg:'#0e1015');
    root.setProperty('--bg-overlay','none');

    renderPresetButtons();
    markActive('[data-board-preset]','data-board-preset',appearance.boardPreset);
    markActive('[data-piece-set]','data-piece-set',appearance.pieceSet);
    markActive('[data-sound-preset]','data-sound-preset',appearance.soundPreset);
    markActive('[data-bg-preset]','data-bg-preset',appearance.bgPreset);
    const el_boardLight=$('boardLight'); if(el_boardLight) el_boardLight.value=appearance.boardLight;
    const el_boardDark=$('boardDark'); if(el_boardDark) el_boardDark.value=appearance.boardDark;
    const el_bgColor=$('bgColor'); if(el_bgColor) el_bgColor.value=/^#[0-9a-f]{6}$/i.test(appearance.bgColor)?appearance.bgColor:'#0e1015';
    const el_muteSound=$('muteSound'); if(el_muteSound) el_muteSound.checked=!!appearance.muted;
    const el_masterVolume=$('masterVolume'); if(el_masterVolume) el_masterVolume.value=appearance.masterVolume;
    const el_masterVolumeValue=$('masterVolumeValue'); if(el_masterVolumeValue) el_masterVolumeValue.textContent=appearance.masterVolume+'%';
    syncAudioGain();
    if($('hapticsToggle')) $('hapticsToggle').checked=!!appearance.haptics;
    const el_darkness=$('darkness'); if(el_darkness) el_darkness.value=appearance.darkness;
    const el_darknessValue=$('darknessValue'); if(el_darknessValue) el_darknessValue.textContent=appearance.darkness+'%';
    const el_boardTextureZone=$('boardTextureZone');
    if(el_boardTextureZone){
      el_boardTextureZone.classList.toggle('filled',!!appearance.boardTexture);
      el_boardTextureZone.textContent=appearance.boardTexture?'Tahta dokusu: özel (değiştirmek için tıklayın)':'Tahta dokusu bırakın veya seçin (.png, .jpg, .svg)';
    }
    const el_bgImageZone=$('bgImageZone');
    if(el_bgImageZone){
      el_bgImageZone.classList.toggle('filled',!!appearance.bgImage);
      el_bgImageZone.textContent=appearance.bgImage?'Arka plan görseli: özel (değiştirmek için tıklayın)':'Arka plan görseli bırakın veya seçin (.png, .jpg, .jpeg, .webp, .svg)';
    }
    renderPieceGrid();
    renderSoundSlots();
    updatePromoPieces();
    if(!dragState&&$('board')) renderBoard(); // never destroy squares mid-drag
  }

  function fileAllowed(file,kind){
    const spec=ALLOWED[kind];
    if(!file||!spec) return false;
    const name=(file.name||'').toLowerCase();
    if(!spec.extensions.some(ext=>name.endsWith(ext))) return false;
    if(file.size>spec.maxBytes){
      showInlineNotice('File too large (max '+Math.round(spec.maxBytes/1024/1024)+' MB)');
      return false;
    }
    return true;
  }
  let inlineNoticeTimer=null;
  function showInlineNotice(message){
    const notice=$('expiredNotice'); if(!notice) return;
    notice.textContent=message;
    notice.hidden=false;
    clearTimeout(inlineNoticeTimer);
    inlineNoticeTimer=setTimeout(()=>{ notice.hidden=true; },CONFIG.timers.expiredNotice);
  }
  async function storeAsset(file,kind){
    if(!fileAllowed(file,kind)) return null;
    const key=kind+'-'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,7);
    try{ await dbSet('assets',key,file); }
    catch(e){ showInlineNotice('Storage unavailable — asset not saved'); return null; }
    return key;
  }
  function makeDropZone(el,kinds,onFile){
    el.addEventListener('click',()=>{
      const input=document.createElement('input');
      input.type='file'; input.accept=kinds.join(',');
      input.onchange=()=>{ if(input.files&&input.files[0]) onFile(input.files[0]); };
      input.click();
    });
    el.addEventListener('dragover',e=>{ e.preventDefault(); el.classList.add('drag'); });
    el.addEventListener('dragleave',()=>el.classList.remove('drag'));
    el.addEventListener('drop',e=>{
      e.preventDefault(); el.classList.remove('drag');
      const file=e.dataTransfer&&e.dataTransfer.files&&e.dataTransfer.files[0];
      if(file) onFile(file);
    });
  }

  function renderPieceGrid(){
    const grid=$('pieceGrid'); if(!grid) return;
    grid.innerHTML='';
    PIECE_KEYS.forEach(key=>{
      const cell=document.createElement('div');
      cell.className='thumb';
      cell.appendChild(makePieceEl(pieceFromKey(key)));
      const label=document.createElement('span');
      label.className='thumb-label';
      label.textContent=key[0].toUpperCase()+key[1];
      cell.appendChild(label);
      if(appearance.customPieces[key]){
        const clear=document.createElement('button');
        clear.className='clear'; clear.textContent='×'; clear.title='Clear custom '+label.textContent;
        clear.onclick=async e=>{
          e.stopPropagation();
          await removeAsset(appearance.customPieces[key]);
          appearance.customPieces[key]=null;
          scheduleSave(); await applyTheme();
        };
        cell.appendChild(clear);
      }
      makeDropZone(cell,ALLOWED.image.extensions,async file=>{
        const old=appearance.customPieces[key];
        const keyNew=await storeAsset(file,'image');
        if(!keyNew) return;
        if(old) await removeAsset(old);
        appearance.customPieces[key]=keyNew;
        scheduleSave(); await applyTheme();
      });
      grid.appendChild(cell);
    });
  }

  function renderSoundSlots(){
    const host=$('soundSlots'); if(!host) return;
    host.innerHTML='';
    SOUND_SLOTS.forEach(slot=>{
      const row=document.createElement('div');
      row.className='sound-grid';
      const label=document.createElement('span');
      label.className='muted'; label.textContent=slot.label;
      const choose=document.createElement('button');
      choose.className='secondary small';
      choose.textContent='Yüklenen ses (salt okunur)';
      choose.disabled=true;
      const test=document.createElement('button');
      test.className='small'; test.textContent='▶ Test';
      const input=document.createElement('input');
      input.type='file'; input.accept=acceptOf('audio'); input.hidden=true;
      input.addEventListener('click',e=>e.stopPropagation());
      // Uploads are disabled by default: legacy assets remain readable but
      // no new user audio is stored (V30-35).
      choose.onclick=e=>e.stopPropagation();
      input.onchange=()=>{};
      test.onclick=e=>{ e.stopPropagation(); synth(slot.key); };
      row.append(label,choose,test,input);
      host.appendChild(row);
    });
  }
  async function uploadSound(slot,file){
    const old=appearance.customSounds[slot.key];
    const key=await storeAsset(file,'audio');
    if(!key) return;
    if(old) await removeAsset(old);
    appearance.customSounds[slot.key]=key;
    scheduleSave(); await applyTheme();
    toast(slot.label+' sesi yüklendi');
  }

  function syncAudioGain(){
    if(!audioMaster||!audioCtx) return;
    const volume=appearance.muted?0:Math.max(0,Math.min(1,(Number(appearance.masterVolume)||0)/100));
    try{ audioMaster.gain.setTargetAtTime(volume,audioCtx.currentTime,.008); }catch(e){ try{audioMaster.gain.value=volume;}catch(err){} }
  }
  function getAudio(){
    if(!audioUnlocked||!audioCtx) return null;
    if(audioCtx.state==='suspended') audioCtx.resume().catch(()=>{});
    return audioCtx;
  }
  function unlockAudio(){
    // This function is called only from trusted pointer/keyboard/preview
    // gestures. SSE, reconnects and engine callbacks can never create audio.
    if(!audioUnlocked){
      const Ctor=window.AudioContext||window.webkitAudioContext;
      if(!Ctor) return null;
      try{
        audioCtx=new Ctor(); audioMaster=audioCtx.createGain(); audioMaster.connect(audioCtx.destination);
        audioUnlocked=true; syncAudioGain();
      }catch(e){ audioCtx=null; audioMaster=null; return null; }
    }
    if(audioCtx&&audioCtx.state==='suspended') audioCtx.resume().catch(()=>{});
    syncAudioGain(); return audioCtx;
  }
  ['pointerdown','keydown'].forEach(evt=>document.addEventListener(evt,unlockAudio,{once:true}));
  function noiseBurst(ctx,t,dur,freq,q,gain){
    const len=Math.max(1,Math.floor(ctx.sampleRate*dur));
    const buffer=ctx.createBuffer(1,len,ctx.sampleRate);
    const data=buffer.getChannelData(0);
    for(let i=0;i<len;i++) data[i]=(Math.random()*2-1)*(1-i/len);
    const src=ctx.createBufferSource(); src.buffer=buffer;
    const filter=ctx.createBiquadFilter(); filter.type='bandpass';
    filter.frequency.value=freq; filter.Q.value=q;
    const g=ctx.createGain();
    g.gain.setValueAtTime(gain,t);
    g.gain.exponentialRampToValueAtTime(0.0001,t+dur);
    src.connect(filter).connect(g).connect(audioMaster);
    src.onended=()=>{ try{src.disconnect();filter.disconnect();g.disconnect();}catch(e){} };
    src.start(t); src.stop(t+dur);
  }
  function synthWith(pack,kind,when){
    if(!pack||pack.id==='silent') return;
    const ctx=getAudio();
    if(!ctx) return;
    const t=when||ctx.currentTime;
    const variations={move:1,capture:1.35,check:1.7,castle:1.15,promote:1.5,end:.8,notify:1.9,start:1.25,explode:2.2,illegal:.55};
    if(kind==='tick'){
      const freq=(pack.tick&&pack.tick[0])||450;
      const o=ctx.createOscillator(),g=ctx.createGain();
      o.type=pack.type; o.frequency.setValueAtTime(freq,t);
      g.gain.setValueAtTime(0.0001,t);
      g.gain.exponentialRampToValueAtTime(0.045,t+0.004);
      g.gain.exponentialRampToValueAtTime(0.0001,t+0.05);
      o.connect(g).connect(audioMaster); o.onended=()=>{try{o.disconnect();g.disconnect();}catch(e){}}; o.start(t); o.stop(t+0.06);
      return;
    }
    if(kind==='explode'){
      // Atomic blast: layered noise plus a descending sub-bass boom.
      noiseBurst(ctx,t,0.34,260,0.6,0.16);
      noiseBurst(ctx,t+0.012,0.22,1500,0.9,0.08);
      const o=ctx.createOscillator(),g=ctx.createGain();
      o.type='sine'; o.frequency.setValueAtTime(180,t);
      o.frequency.exponentialRampToValueAtTime(38,t+0.3);
      g.gain.setValueAtTime(0.28,t);
      g.gain.exponentialRampToValueAtTime(0.0001,t+0.34);
      o.connect(g).connect(audioMaster); o.onended=()=>{try{o.disconnect();g.disconnect();}catch(e){}}; o.start(t); o.stop(t+0.36);
      return;
    }
    if(kind==='start'){
      [523,659,784].forEach((f,i)=>{
        const o=ctx.createOscillator(),g=ctx.createGain();
        o.type=pack.type; o.frequency.setValueAtTime(f,t+i*0.07);
        g.gain.setValueAtTime(0.0001,t+i*0.07);
        g.gain.exponentialRampToValueAtTime(0.07,t+i*0.07+0.01);
        g.gain.exponentialRampToValueAtTime(0.0001,t+i*0.07+0.22);
        o.connect(g).connect(audioMaster); o.onended=()=>{try{o.disconnect();g.disconnect();}catch(e){}}; o.start(t+i*0.07); o.stop(t+i*0.07+0.24);
      });
      return;
    }
    const v=variations[kind]||1;
    const dur=Math.max(0.035,pack.decay*v);
    noiseBurst(ctx,t,dur,Math.max(120,pack.noiseFreq*v),pack.noiseQ,pack.noiseGain);
    pack.tones.forEach((f,i)=>{
      const o=ctx.createOscillator(),g=ctx.createGain(),lp=ctx.createBiquadFilter();
      o.type=pack.type;
      o.frequency.setValueAtTime(f*v,t);
      o.frequency.exponentialRampToValueAtTime(Math.max(40,f*v*0.7),t+dur);
      lp.type='lowpass'; lp.frequency.value=pack.noiseFreq*2+1500;
      g.gain.setValueAtTime(0.0001,t);
      g.gain.exponentialRampToValueAtTime(pack.bodyGain*(i===0?1:0.55),t+0.008);
      g.gain.exponentialRampToValueAtTime(0.0001,t+dur);
      o.connect(lp).connect(g).connect(audioMaster);
      o.onended=()=>{try{o.disconnect();lp.disconnect();g.disconnect();}catch(e){}};
      o.start(t); o.stop(t+dur+0.02);
    });
  }
  function synth(kind){
    if(appearance.muted||appearance.soundPreset==='silent') return;
    try{ synthWith(packById(appearance.soundPreset),kind,undefined); }catch(e){}
  }
  function playPreview(id){
    unlockAudio();
    if(appearance.muted) return;
    try{ synthWith(packById(id),'move',undefined); }catch(e){}
  }
  async function playCustom(key){
    const asset=appearance.customSounds[key];
    if(!asset) return false;
    const url=await assetURL(asset);
    if(!url) return false;
    try{ const audio=new Audio(url); await audio.play(); return true; }
    catch(e){ return false; }
  }
  function sound(kind){
    if(appearance.muted||appearance.soundPreset==='silent') return;
    // Zero-asset by default: never fetch an uploaded file for a game sound.
    synth(kind);
  }
  function haptic(pattern){
    if(!appearance||!appearance.haptics||appearance.muted) return;
    try{ if(typeof navigator.vibrate==='function') navigator.vibrate(pattern); }catch(e){}
  }
  function playMoveSound(san,inCheck,variant){
    let kind='move';
    if(san.includes('=')) kind='promote';
    else if(san.includes('O-O')) kind='castle';
    else if(san.includes('x')) kind='capture';
    else if(inCheck) kind='check';
    // Promotion/castling retain their identity; check is a quiet layered cue
    // for combinations instead of being silently discarded.
    sound(kind);
    if(inCheck&&kind!=='check') setTimeout(()=>sound('check'),45);
    if(variant==='atomic'&&san.includes('x')) setTimeout(()=>sound('explode'),35);
    if(kind==='capture') haptic([30]);
    else if(inCheck) haptic([15,10,15]);
  }

  let modalFocusReturn=null;
  function openModalEl(modal,selector){
    if(!modal) return;
    if(modal.hidden&&document.activeElement&&!modal.contains(document.activeElement)) modalFocusReturn=document.activeElement;
    modal.hidden=false;
    const t=(selector?modal.querySelector(selector):null)||modal.querySelector('button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]');
    if(t&&t.focus) t.focus();
  }
  function closeModalEl(modal){
    if(!modal||modal.hidden) return;
    modal.hidden=true;
    if(modalFocusReturn&&modalFocusReturn.focus&&document.contains(modalFocusReturn)) modalFocusReturn.focus();
    modalFocusReturn=null;
  }
  function openThemeModal(){ const m=$('themeModal'); if(!m){ window.location.href='/settings'; return; } modalFocusReturn=document.activeElement; m.hidden=false; applyTheme(); const b=$('themeCloseBtn'); if(b) b.focus(); }
  function closeThemeModal(){ if(PAGE==='settings'){ window.location.href='/'; return; } const m=$('themeModal'); if(m) m.hidden=true; if(modalFocusReturn&&modalFocusReturn.focus) modalFocusReturn.focus(); modalFocusReturn=null; }

  function syncSkipLink(){
    const sl=document.querySelector('.skip-link'); if(!sl) return;
    const ids=['mainContent','menuView','game'];
    for(const id of ids){ const el=$(id); if(el&&!el.hidden&&el.getClientRects&&el.getClientRects().length){ sl.setAttribute('href','#'+id); return; } }
  }
  // Exactly one of the two views is ever displayed.
  function showMenu(){
    if(gameView) gameView.hidden=true;
    if(menuView) menuView.hidden=false;
    const av=$('analysisView'); if(av) av.hidden=true;
    const surface=gameView&&gameView.querySelector('.game-surface'); if(surface) surface.hidden=false;
    const cp=$('connPill'); if(cp){ const off=!navigator.onLine; cp.hidden=!off; if(off){ const ct=$('connText'); if(ct) ct.textContent='Çevrimdışı'; const cd=$('connDot'); if(cd) cd.className='dot off'; } }
    syncSkipLink();
    const ob=$('openingBadge'); if(ob) ob.hidden=true;
    if(statusPill) statusPill.textContent='Yeni oyun';
    freezeClocks();
    if(window.GSDifficulty) window.GSDifficulty.sync();
  }
  function showGame(){
    if(menuView) menuView.hidden=true;
    if(gameView) gameView.hidden=false;
    syncSkipLink();
    if(window.GSDifficulty) window.GSDifficulty.sync();
  }

  // The countdown is a clearable interval. On any terminal transition we bake
  // the remaining time into clockRef, mark it frozen and clear the interval so
  // neither clock can keep ticking in the background.
  function startClockTimer(){
    if(!clockTimer) clockTimer=setInterval(updateClocks,CONFIG.timers.clock);
  }
  function freezeClocks(){
    if(!clockRef.frozen){
      const el=performance.now()-clockRef.t;
      if(clockRef.active==='w') clockRef.white-=el;
      else if(clockRef.active==='b') clockRef.black-=el;
      clockRef.white=Math.max(0,clockRef.white);
      clockRef.black=Math.max(0,clockRef.black);
      clockRef.active=null;
      clockRef.frozen=true;
    }
    if(clockTimer){ clearInterval(clockTimer); clockTimer=null; }
    updateClocks();
  }

  function idxOf(sq){ const f=sq.charCodeAt(0)-97, r=parseInt(sq[1],10)-1; return r*8+f; }
  function sName(f,r){ return String.fromCharCode(97+f)+(r+1); }
  function onBoard(f,r){ return f>=0&&f<8&&r>=0&&r<8; }
  function targetsFor(from){ return state&&state.legalMoves?state.legalMoves.filter(m=>m.from===from).map(m=>m.to):[]; }
  function simulatePremove(board,m,color){
    if(!board||!m) return;
    const fi=idxOf(m.from), ti=idxOf(m.to), pc=board[fi];
    if(!pc) return;
    const sign=pc>0?1:-1;
    if(Math.abs(pc)===1&&m.from[0]!==m.to[0]&&board[ti]===0){
      const capRank=parseInt(m.from[1],10)-1;
      board[capRank*8+(m.to.charCodeAt(0)-97)]=0;
    }
    board[fi]=0;
    if(Math.abs(pc)===6&&(m.to[0]==='g'||m.to[0]==='c')&&
       (m.from[1]==='1'||m.from[1]==='8')){
      const base=m.from[1]==='1'?0:56;
      const kingFile=m.from.charCodeAt(0)-97;
      // Chess960 rooks do not necessarily start on a/h files: locate the real
      // castling rook on the king's rank instead of assuming its file.
      let rookSq=-1;
      if(m.to[0]==='g'){
        for(let f=kingFile+1;f<8;f++) if(board[base+f]===sign*4){rookSq=base+f;break;}
      }else{
        for(let f=kingFile-1;f>=0;f--) if(board[base+f]===sign*4){rookSq=base+f;break;}
      }
      if(rookSq>=0) board[rookSq]=0;
      board[base+(m.to[0]==='g'?5:3)]=sign*4;
    }
    let placed=pc;
    if(m.promotion) placed=sign*({q:5,r:4,b:3,n:2}[m.promotion]||5);
    board[ti]=placed;
  }
  function ghostBoard(){
    const board=state?state.board.slice():[];
    premoveQueue.forEach(m=>simulatePremove(board,m,state.playerColor));
    return board;
  }
  function pushPremove(m){
    if(premoveQueue.length>=3){ toast('Ön hamle kuyruğu dolu (en fazla 3)'); return false; }
    premoveQueue.push(m);
    queuedPremove=premoveQueue[0];
    toast('Ön hamle kuyruğa eklendi ('+premoveQueue.length+'/3)');
    renderBoard(); return true;
  }
  function clearPremoveQueue(){
    premoveQueue=[]; queuedPremove=null; premoveFrom=null; renderBoard();
  }
  function premoveTargets(from,boardOverride){
    if(!state||!from) return [];
    const board=boardOverride||state.board;
    const pc=board[idxOf(from)];
    if(!pc) return [];
    const us=state.playerColor;
    const mine=p=>us==='w'?p>0:p<0;
    if(!mine(pc)) return [];
    const f=from.charCodeAt(0)-97, r=parseInt(from[1],10)-1, type=Math.abs(pc), out=[];
    // Premove geometry ignores blockers: only the mover's own pieces are
    // excluded. Squares behind blockers and enemy pieces remain selectable.
    const push=(nf,nr)=>{
      if(!onBoard(nf,nr)) return false;
      const target=board[nr*8+nf];
      if(mine(target)) return false;
      const name=sName(nf,nr);
      if(out.indexOf(name)<0) out.push(name);
      return target===0;
    };
    const offsets=(list)=>list.forEach(o=>push(f+o[0],r+o[1]));
    if(type===1){
      const dir=us==='w'?1:-1, start=us==='w'?1:6;
      if(push(f,r+dir)&&r===start) push(f,r+2*dir);
      push(f-1,r+dir); push(f+1,r+dir);
    }else if(type===2){
      offsets([[1,2],[2,1],[2,-1],[1,-2],[-1,-2],[-2,-1],[-2,1],[-1,2]]);
    }else if(type===6){
      offsets([[1,0],[-1,0],[0,1],[0,-1],[1,1],[1,-1],[-1,1],[-1,-1]]);
      const home=us==='w'?0:7, rook=us==='w'?4:-4, base=home*8;
      if(state.variant==='chess960'){
        // King castles onto g/c in Chess960 regardless of rook start file.
        for(let rf=0;rf<8;rf++){
          if(board[base+rf]!==rook||rf===f) continue;
          const clear=(a,b)=>{ for(let x=Math.min(a,b)+1;x<Math.max(a,b);x++) if(board[base+x]!==0) return false; return true; };
          if(clear(f,rf)) push(rf>f?6:2,home);
        }
      }else if(r===home&&f===4){
        if(board[base+7]===rook) push(6,home);
        if(board[base+0]===rook) push(2,home);
      }
    }else{
      const dirs=[];
      if(type===3||type===5) dirs.push([1,1],[1,-1],[-1,1],[-1,-1]);
      if(type===4||type===5) dirs.push([1,0],[-1,0],[0,1],[0,-1]);
      dirs.forEach(o=>{
        let nf=f+o[0], nr=r+o[1];
        while(onBoard(nf,nr)){
          push(nf,nr);
          nf+=o[0]; nr+=o[1];
        }
      });
    }
    return out;
  }
  function isPromotionMove(from,to){
    const pc=state.board[idxOf(from)], rank=parseInt(to[1],10);
    return Math.abs(pc)===1 && (rank===8||rank===1);
  }

  // -------------------------------------------------------------------------
  // Rendering (shared by AI and online modes)
  // -------------------------------------------------------------------------
  function renderBoard(){
    if(!state) return;
    if(!window.GSBoard) return;
    const sv=viewState||state;
    let kingSq=null;
    if(sv.inCheck){
      const wanted=sv.turn==='w'?6:-6;
      const i=sv.board.indexOf(wanted);
      if(i>=0) kingSq=String.fromCharCode(97+(i%8))+String(Math.floor(i/8)+1);
    }
    GSBoard.renderSquares(boardEl,sv.board,{
      orientation:orientation,selected:selected,targets:(pocketSelected&&!viewState)?dropTargets(pocketSelected):((selected&&!viewState)?targetsFor(selected):[]),
      lastMove:sv.lastMove,checkSq:kingSq,
      premoves:!viewState?premoveQueue:[],premoveSrc:premoveFrom
    },makePieceEl);
    renderAnnotations();
    if(window.GSBoard&&window.GSBoard.enableKeyboard) GSBoard.enableKeyboard(boardEl,sq=>handleSquareTap(sq).catch(e=>toast((e&&e.message)||'Hamle yapılamadı')));
    renderPockets();
  }
  const POCKET_TYPE={P:1,N:2,B:3,R:4,Q:5};
  const POCKET_SIGN={P:'wp',N:'wn',B:'wb',R:'wr',Q:'wq'};
  function pocketColorAt(position){
    const top=orientation==='b'?'w':'b';
    return position==='top'?top:(top==='w'?'b':'w');
  }
  function renderPockets(){
    const top=$('crazyPocketsTop'), bottom=$('crazyPocketsBottom');
    if(!top||!bottom) return;
    const show=!!(state&&state.variant==='crazyhouse'&&state.pockets);
    top.hidden=!show; bottom.hidden=!show;
    if(!show){ pocketSelected=null; return; }
    const canDrop=mode!=='online'||(roomState&&roomState.matchStarted&&roomState.status==='playing');
    const active=state.status==='playing'&&state.turn===state.playerColor&&!viewState&&canDrop;
    [['top',top],['bottom',bottom]].forEach(([pos,host])=>{
      const color=pocketColorAt(pos);
      const list=(state.pockets[color==='w'?'white':'black'])||[];
      const counts={};
      list.forEach(letter=>{ const key=String(letter).toUpperCase(); counts[key]=(counts[key]||0)+1; });
      host.innerHTML='';
      host.classList.toggle('pocket-disabled',!active);
      const mine=active&&(color===(state.playerColor==='w'?'w':'b'));
      Object.keys(counts).sort((a,b)=>(POCKET_TYPE[b]||0)-(POCKET_TYPE[a]||0)).forEach(letter=>{
        const button=document.createElement('button');
        button.type='button'; button.className='pocket-piece'+(pocketSelected===letter&&mine?' pocket-active':'');
        button.dataset.drop=letter; button.dataset.pocketColor=color;
        button.disabled=!mine;
        button.setAttribute('aria-label',(color==='w'?'Beyaz':'Siyah')+' cep '+letter+' · '+counts[letter]+' adet');
        const sign=color==='w'?1:-1;
        button.appendChild(makePieceEl(sign*(POCKET_TYPE[letter]||1)));
        if(counts[letter]>1){ const badge=document.createElement('span');badge.className='pocket-count';badge.textContent=counts[letter];button.appendChild(badge); }
        if(mine) button.addEventListener('click',()=>{
          pocketSelected=pocketSelected===letter?null:letter;
          selected=null; premoveFrom=null; renderBoard();
          toast(pocketSelected?letter+' seçildi · boş kareye dokun':'Cep seçimi iptal');
        });
        host.appendChild(button);
      });
    });
  }
  function dropTargets(piece){
    if(!state||!state.legalMoves) return [];
    return state.legalMoves.filter(m=>m.drop===piece).map(m=>m.to);
  }
  function renderAnnotations(){
    const overlay=$('boardOverlay');
    if(!overlay||!window.GSBoard) return;
    GSBoard.drawSquares(overlay,APP.annotations.squares,orientation);
    const arrows=APP.annotations.arrows.slice();
    if(APP.annotations.drawing) arrows.push(APP.annotations.drawing);
    GSBoard.drawArrows(overlay,arrows,orientation,0.11);
  }
  function clearAnnotations(){ APP.annotations.reset(); }

  function moveBadge(ply){
    const snap=reviewSnapshots[ply];
    if(!snap||!snap.badge||snap.badge==='Best') return null;
    const badge=document.createElement('span');
    const token=String(snap.badge).toLowerCase().replace(/[^a-z]/g,'');
    const cls=({'?!':'inaccuracy','?':'mistake','??':'blunder','!?':'inaccuracy','!!':'best',
      best:'best',good:'good',book:'best',forced:'best',brilliant:'best',
      inaccuracy:'inaccuracy',mistake:'mistake',blunder:'blunder'})[token]||'';
    badge.className='move-badge '+cls;
    badge.textContent=classificationLabelTr(snap.badge);
    return badge;
  }
  function jumpToPly(ply){
    if(!ply) return;
    if(mode==='analysis'){ setAnalysisIndex(ply); return; }
    if(reviewSnapshots.length>=ply) setReviewIndex(ply);
  }
  function moveCell(text,ply,active,badge){
    const cell=document.createElement('span');
    cell.className='move-cell'+(active?' active-move':'');
    cell.textContent=formatSanTR(text);
    if(badge) cell.appendChild(badge);
    if(text){
      cell.title='Hamle '+ply+' — git';
      cell.addEventListener('click',()=>jumpToPly(ply));
    }
    return cell;
  }
  function renderHistory(opts){
    opts=opts||{};
    const sv=viewState||state, m=sv.moves||[];
    const currentMoveCount=m.length;
    // A new move is present only when the count differs from the last render.
    const movesChanged=currentMoveCount!==lastRenderedMoveCount;
    const prevScroll=historyEl.scrollTop;
    const nearBottom=historyEl.scrollHeight-historyEl.clientHeight-prevScroll<=40;
    const latestPly=!viewState||reviewIndex>=reviewSnapshots.length-1;
    const finished=!!(state&&state.status!=='playing');
    const autoScroll=(opts.newMove===undefined?movesChanged:!!opts.newMove)&&!finished&&nearBottom&&latestPly;
    const activePly=viewState?(viewState.ply||0):-1;
    historyEl.innerHTML='';
    for(let i=0;i<m.length;i+=2){
      const row=document.createElement('div'); row.className='hrow';
      const num=document.createElement('span'); num.className='num'; num.textContent=(i/2+1)+'.';
      const w=moveCell(m[i]||'',i+1,activePly===i+1,moveBadge(i+1));
      const b=moveCell(m[i+1]||'',i+2,activePly===i+2,moveBadge(i+2));
      row.append(num,w,b); historyEl.appendChild(row);
    }
    historyEl.scrollTop=autoScroll?historyEl.scrollHeight:prevScroll;
    lastRenderedMoveCount=currentMoveCount;
    const pgnEl=$('pgn'); if(pgnEl) pgnEl.value=state&&state.pgn||'';
    renderBlindfoldMoves();
  }

  // A plain-text SAN list for blindfold mode. It is only populated when the
  // regular history panel is hidden, so a page never shows two move lists.
  function renderBlindfoldMoves(movesOverride){
    const host=$('blindfoldMoves');
    if(!host) return;
    if(!blindfold || !blindfold.enabled){ host.textContent=''; return; }
    const sv=viewState||state;
    const moves=Array.isArray(movesOverride)?movesOverride:((sv&&sv.moves)||[]);
    host.textContent='';
    for(let i=0;i<moves.length;i+=2){
      const row=document.createElement('div');
      row.className='hrow';
      const num=document.createElement('span');
      num.className='num';
      num.textContent=(i/2+1)+'.';
      const white=document.createElement('span');
      white.textContent=formatSanTR(moves[i]||'');
      const black=document.createElement('span');
      black.textContent=formatSanTR(moves[i+1]||'');
      row.append(num,white,black);
      host.appendChild(row);
    }
    if(!moves.length){
      const empty=document.createElement('div');
      empty.className='muted';
      empty.textContent='Kör modda cebirsel hamle listesi burada görünür.';
      host.appendChild(empty);
    }
  }

  function evalLabel(cp,mate){
    if(mate) return (mate>0?'M':'-M')+Math.abs(mate);
    const v=(cp||0)/100;
    return Math.abs(v)<0.05?'0.0':(v>0?'+':'')+v.toFixed(1);
  }
  // White-perspective evaluation -> sigmoid win percentage, clamped to 5..95%.
  function whiteWinPct(cp,mate){
    if(mate>0) return 100;
    if(mate<0) return 0;
    const pct=50+50*(2/(1+Math.exp(-0.004*(cp||0)))-1);
    return Math.max(5,Math.min(95,pct));
  }
  function applyEvalBar(fill,cp,mate,whiteBottom){
    if(!fill) return;
    fill.style.top=whiteBottom?'auto':'0';
    fill.style.bottom=whiteBottom?'0':'auto';
    if(mate){
      fill.style.height='100%';
      fill.style.background=mate>0?'#f2f4f7':'#07080b';
    }else{
      fill.style.height=whiteWinPct(cp,0)+'%';
      fill.style.background='#f2f4f7';
    }
    const meter=fill.parentElement;
    if(meter&&meter.getAttribute&&meter.getAttribute('role')==='meter'){
      const pct=Math.round(whiteWinPct(cp,mate));
      meter.setAttribute('aria-valuenow',String(pct));
      meter.setAttribute('aria-valuetext',mate>0?'Beyaz mat':mate<0?'Siyah mat':'Beyaz kazanma %'+pct);
    }
  }
  function renderEval(override){
    const ev=override||(state&&state.evaluation)||{centipawns:0,mate:0};
    const label=evalLabel(ev.centipawns||0,ev.mate||0);
    applyEvalBar($('evalFill'),ev.centipawns||0,ev.mate||0,orientation!=='b');
    const text=$('evalText'); if(text){ text.textContent=label; text.title=label+' (beyaz perspektifi)'; }
    const meta=$('evalMeta'); if(meta) meta.textContent=ev.pending?'…':(ev.depth?'d'+ev.depth:'hz');
  }
  function personaDisplayTr(name){
    return String(name||'').replace('Balanced Engine','Dengeli Motor').replace('Aggressive Tactician','Agresif Taktisyen')
      .replace('Positional Master','Konum Ustası').replace('Human Club Player','İnsan Kulüp Oyuncusu');
  }
  function roleText(color,isYou){
    return isYou?('Sen ('+(color==='w'?'Beyaz':'Siyah')+')'):'Rakip';
  }
  function renderCapturedInto(capEl,advEl,roleEl,list,white,advantage,isYou){
    if(!capEl||!advEl||!roleEl) return;
    roleEl.textContent=roleText(white?'w':'b',isYou);
    capEl.innerHTML='';
    (list||[]).forEach(t=>{
      const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
      svg.setAttribute('class','cap-icon'); svg.setAttribute('aria-hidden','true');
      const use=document.createElementNS('http://www.w3.org/2000/svg','use');
      use.setAttribute('href','#'+(white?'w':'b')+t);
      svg.appendChild(use); capEl.appendChild(svg);
    });
    const CAP_TR={p:'piyon',n:'at',b:'fil',r:'kale',q:'vezir',k:'şah'};
    capEl.setAttribute('role','img');
    capEl.setAttribute('aria-label',(list&&list.length)?('Alınan taşlar: '+list.map(t=>CAP_TR[t]||t).join(', ')):'Alınan taş yok');
    const shown=white?advantage:-advantage;
    advEl.textContent=shown>0?'+'+shown:'';
  }
  function renderCaptured(){
    if(!state) return;
    const sv=viewState||state;
    const mat=sv.material||{advantage:0,capturedWhite:[],capturedBlack:[]};
    const topIsWhite=orientation==='b';
    const topColor=topIsWhite?'w':'b', botColor=topIsWhite?'b':'w';
    const you=sv.playerColor||state.playerColor;
    renderCapturedInto($('capturedTop'),$('advTop'),$('roleTop'),
      topIsWhite?mat.capturedWhite:mat.capturedBlack,topIsWhite,mat.advantage,topColor===you);
    renderCapturedInto($('capturedBottom'),$('advBottom'),$('roleBottom'),
      topIsWhite?mat.capturedBlack:mat.capturedWhite,!topIsWhite,mat.advantage,botColor===you);
  }

  // -------------------------------------------------------------------------
  // Post-game / on-demand move review with blunder classification.
  // -------------------------------------------------------------------------
  function evalCp(ev){
    if(!ev) return 0;
    if(ev.mate) return ev.mate>0?CONFIG.eval.mateCp:-CONFIG.eval.mateCp;
    return ev.centipawns||0;
  }
  function classifySwing(prevEv,curEv,mover,snap){
    if(!prevEv||!curEv) return 'Best';
    if(snap&&((snap.legal===0&&snap.inCheck)||/\#$/.test(String(snap.lastMove&&snap.lastMove.san||'')))) return 'Best';
    if(snap&&snap.legal===1) return 'Best';
    const swing=(evalCp(curEv)-evalCp(prevEv))*(mover==='w'?1:-1);
    const beforeMover=evalCp(prevEv)*(mover==='w'?1:-1);
    const afterMover=evalCp(curEv)*(mover==='w'?1:-1);
    if(beforeMover<=-900&&afterMover<=-900) return swing>=CONFIG.review.good?'Good':'?!';
    if(swing>=CONFIG.review.best) return 'Best';
    if(swing>=CONFIG.review.good) return 'Good';
    if(swing>=CONFIG.review.inaccuracy) return '?!';
    if(swing>=CONFIG.review.mistake) return '?';
    return '??';
  }
  // Classification values stay stable API identifiers; the visible badge
  // text is always Turkish.
  const CLASSIFICATION_TR={
    'Best':'En iyi','Good':'İyi','Brilliant':'Parlak','Great':'Çok iyi','Book':'Kitap',
    'Forced':'Zorunlu','Inaccuracy':'Küçük hata','Mistake':'Hata','Blunder':'Büyük hata',
    'Inaccuracy ?!':'Küçük hata','Mistake ?':'Hata','Blunder ??':'Büyük hata',
    'Brilliant !!':'Parlak','Great !':'Çok iyi','!!':'Parlak','!':'İyi','?!':'Küçük hata','?':'Hata','??':'Büyük hata'
  };
  function classificationLabelTr(classification){
    const key=String(classification==null?'':classification);
    return CLASSIFICATION_TR[key]||key;
  }
  function recomputeBadges(){
    for(let i=1;i<reviewSnapshots.length;i++){
      const snap=reviewSnapshots[i];
      if(snap.serverBadge) continue;
      snap.badge=classifySwing(reviewSnapshots[i-1].evaluation,snap.evaluation,i%2===1?'w':'b',snap);
    }
    renderHistory();
    if(viewState&&reviewIndex>=0) setReviewIndex(reviewIndex);
  }
  function snapshotOf(s,ply){
    return {
      ply:ply,
      board:Array.from(s.board),
      moves:(s.moves||[]).slice(0,ply),
      lastMove:s.lastMove?JSON.parse(JSON.stringify(s.lastMove)):null,
      inCheck:!!s.inCheck,
      legal:(s.legalMoves||[]).length,
      turn:s.turn,
      material:JSON.parse(JSON.stringify(s.material||{advantage:0,capturedWhite:[],capturedBlack:[]})),
      evaluation:JSON.parse(JSON.stringify(s.evaluation||{centipawns:0,mate:0})),
      fen:s.fen,
      badge:'Best'
    };
  }
  function resetReview(){
    reviewSnapshots=[];
    reviewIndex=-1;
    viewState=null;
    if(state) reviewSnapshots.push(snapshotOf(state,0));
  }
  function recordSnapshot(s){
    if(!s||!s.moves) return;
    const ply=s.moves.length;
    if(!reviewSnapshots.length) reviewSnapshots.push(snapshotOf(s,0));
    const last=reviewSnapshots[reviewSnapshots.length-1];
    if(ply<=last.ply) return;
    const snap=snapshotOf(s,ply);
    const prev=reviewSnapshots[ply-1]||last;
    const mover=ply%2===1?'w':'b';
    snap.badge=classifySwing(prev.evaluation,snap.evaluation,mover,snap);
    reviewSnapshots.push(snap);
  }
  function setReviewIndex(i){
    if(!reviewSnapshots.length) return;
    reviewIndex=Math.max(0,Math.min(reviewSnapshots.length-1,i));
    viewState=reviewSnapshots[reviewIndex];
    const ply=viewState.ply||0;
    $('reviewLabel').textContent=(ply===0?'Başlangıç':('Hamle '+ply+' · '+formatSanTR(viewState.moves.slice(-1)[0]||'')))
      +' · '+classificationLabelTr(viewState.badge||'');
    APP.annotations.arrows=APP.annotations.arrows.filter(a=>a.color!=='#3ecf8e');
    renderBoard(); renderCaptured(); renderHistory(); renderEval(viewState.evaluation);
    showReviewBestArrow(viewState,reviewIndex);
    if(window.GSGameReview&&window.GSGameReview.onPly) window.GSGameReview.onPly(ply);
    if(window.GSOpenings&&window.GSOpenings.onPlayPly) window.GSOpenings.onPlayPly(viewState);
  }
  const bestMoveCache=new Map();
  async function showReviewBestArrow(snap,index){
    if(!snap||!['?!','?','??'].includes(snap.badge)) return;
    const ply=snap.ply||0;
    if(ply===0||snap.legal===0) return;
    const parent=reviewSnapshots[ply-1];
    const fen=parent&&parent.fen;
    if(!fen||String(fen).indexOf('optimistic:')===0) return;
    let best=bestMoveCache.get(fen);
    if(best===undefined){
      try{
        const d=await api('/api/eval?fen='+encodeURIComponent(fen)+'&variant='+encodeURIComponent(snap.variant||'standard'));
        best=(d.ok&&d.evaluation&&d.evaluation.bestMove)?d.evaluation.bestMove:null;
      }catch(e){ best=null; }
      bestMoveCache.set(fen,best);
    }
    if(index!==reviewIndex||viewState!==snap||!best||!best.from||!best.to) return;
    APP.annotations.arrows=APP.annotations.arrows.filter(a=>a.color!=='#3ecf8e');
    APP.annotations.arrows.push({from:best.from,to:best.to,color:'#3ecf8e'});
    renderAnnotations();
  }
  function exitReview(){
    viewState=null; reviewIndex=-1;
    APP.annotations.arrows=APP.annotations.arrows.filter(a=>a.color!=='#3ecf8e');
    $('reviewLabel').textContent='Hamle inceleme';
    renderBoard(); renderCaptured(); renderHistory(); renderEval();
    if(window.GSGameReview&&window.GSGameReview.onPly) window.GSGameReview.onPly(reviewSnapshots.length-1);
    if(window.GSOpenings&&window.GSOpenings.onPlayPly) window.GSOpenings.onPlayPly(state);
  }
  async function copyPGN(){
    if(window.GSSharing&&window.GSSharing.copyPGN) return window.GSSharing.copyPGN();
    const text=state&&state.pgn||'';
    if(!text){ toast('PGN yok'); return false; }
    try{ await navigator.clipboard.writeText(text); toast('PGN kopyalandı'); return true; }
    catch(e){ toast('PGN kopyalanamadı'); return false; }
  }

  // -------------------------------------------------------------------------
  // Local game archive (IndexedDB, last 20 finished games)
  // -------------------------------------------------------------------------
  const ARCHIVE_LIMIT=20;
  async function recordEcoStat(eco,code,name,result){
    if(!code) return;
    try{
      const key='eco:'+code;
      const prev=await dbGet('ecoStats',key)||{eco:code,name:name||'',w:0,d:0,l:0};
      if(result==='w') prev.w++; else if(result==='d') prev.d++; else prev.l++;
      await dbSet('ecoStats',key,prev);
    }catch(e){}
  }
  function playerResultLabel(status,playerColor){
    if(status==='draw'||status==='stalemate') return 'd';
    const won=(status==='white_won'&&playerColor==='w')||(status==='black_won'&&playerColor==='b');
    return won?'w':'l';
  }
  async function saveFinishedGame(){
    if(!state||!state.moves||!state.moves.length||mode==='puzzle') return;
    try{
      const db=await openThemeDB();
      const rec={
        id:'game:'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,7),
        pgn:state.pgn||'',fen:state.fen,date:new Date().toISOString().slice(0,10),
        result:state.status,reason:state.resultReason||'',variant:state.variant||'standard',eco:state.ecoCode||'',
        moves:state.moves.slice(),
        snapshots:(reviewSnapshots||[]).map(s=>({
          ply:s.ply,board:Array.from(s.board||[]),moves:(s.moves||[]).slice(),
          lastMove:s.lastMove?JSON.parse(JSON.stringify(s.lastMove)):null,
          inCheck:!!s.inCheck,turn:s.turn,
          material:JSON.parse(JSON.stringify(s.material||{advantage:0,capturedWhite:[],capturedBlack:[]})),
          evaluation:JSON.parse(JSON.stringify(s.evaluation||{centipawns:0,mate:0})),
          fen:s.fen,badge:s.badge||'Best'
        }))
      };
      await dbSet('games',rec.id,rec);
      await recordEcoStat(rec.eco,state.ecoCode,state.openingName,playerResultLabel(state.status,state.playerColor));
      if(db){
        const all=await idbDone(db.transaction('games','readonly').objectStore('games').getAll());
        if(all.length>ARCHIVE_LIMIT){
          all.sort((a,b)=>String(a.id).localeCompare(String(b.id)));
          for(const old of all.slice(0,all.length-ARCHIVE_LIMIT)) await dbDelete('games',old.id);
        }
      }
      renderArchive();
    }catch(e){}
  }
  async function renderArchive(){
    const host=$('archiveList'); if(!host) return;
    try{
      const db=await openThemeDB();
      if(!db){
        const local=Array.from(dbFallback.games.values()).sort((a,b)=>String(b.id).localeCompare(String(a.id))).slice(0,ARCHIVE_LIMIT);
        $('archiveCount').textContent='('+local.length+'/'+ARCHIVE_LIMIT+')';
        if(!local.length){ host.textContent='Henüz bitmiş oyun yok'; return; }
        host.innerHTML='';
        local.forEach(g=>{
          const row=document.createElement('div'); row.className='hrow';
          row.style.gridTemplateColumns='1fr auto';
          const info=document.createElement('span');
          info.textContent=(g.date||'')+' · '+(g.variant||'standard')+' · '+(g.result||'')+' · '+((g.moves||[]).length)+' plies';
          const btn=document.createElement('button'); btn.className='secondary small'; btn.textContent='Analiz Et';
          btn.onclick=()=>launchArchiveAnalysis(g);
          row.append(info,btn); host.appendChild(row);
        });
        return;
      }
      const all=await idbDone(db.transaction('games','readonly').objectStore('games').getAll());
      all.sort((a,b)=>String(b.id).localeCompare(String(a.id)));
      const games=all.slice(0,ARCHIVE_LIMIT);
      $('archiveCount').textContent='('+games.length+'/'+ARCHIVE_LIMIT+')';
      if(!games.length){ host.textContent='Henüz bitmiş oyun yok'; return; }
      host.innerHTML='';
      games.forEach(g=>{
        const row=document.createElement('div'); row.className='hrow';
        row.style.gridTemplateColumns='1fr auto';
        const info=document.createElement('span');
        info.textContent=(g.date||'')+' · '+(g.variant||'standard')+' · '+(g.result||'')+' · '+((g.moves||[]).length)+' plies';
        const btn=document.createElement('button'); btn.className='secondary small'; btn.textContent='Analiz Et';
        btn.onclick=()=>launchArchiveAnalysis(g);
        row.append(info,btn); host.appendChild(row);
      });
    }catch(e){ host.textContent='Arşiv kullanılamıyor'; }
  }
  // -------------------------------------------------------------------------
  async function renderEcoStats(){
    const host=$('ecoStatsTable'); if(!host) return;
    try{
      const db=await openThemeDB();
      if(!db){ host.textContent='İstatistikler kullanılamıyor'; return; }
      const all=await idbDone(db.transaction('ecoStats','readonly').objectStore('ecoStats').getAll());
      if(!all.length){ host.textContent='Henüz kayıtlı oyun yok'; return; }
      all.sort((a,b)=>(b.w+b.d+b.l)-(a.w+a.d+a.l));
      host.innerHTML='';
      all.slice(0,12).forEach(s=>{
        const total=s.w+s.d+s.l||1;
        const row=document.createElement('div'); row.className='hrow';
        row.style.gridTemplateColumns='1fr auto';
        const pct=v=>Math.round(v/total*100)+'%';
        const info=document.createElement('span');
        info.textContent=(s.eco||'—')+' '+(s.name||'')+' · W '+pct(s.w)+' D '+pct(s.d)+' L '+pct(s.l);
        row.appendChild(info); host.appendChild(row);
      });
    }catch(e){ host.textContent='İstatistikler kullanılamıyor'; }
  }
  function renderAnalysisResult(r){
    analysisResult=r;
    const summary=$('analysisSummary');
    if(!summary) return;
    if(!r||!r.ok){ summary.textContent=r&&r.error||'Analysis failed'; return; }
    summary.textContent='Beyaz doğruluk (tahmin) '+r.whiteAccuracy.toFixed(1)+'%  ·  Siyah doğruluk (tahmin) '+r.blackAccuracy.toFixed(1)+'%  ·  '+(r.plies||[]).length+' hamle';
    if(r.accuracyNote) summary.title=r.accuracyNote;
    if(r.blunders&&r.blunders.length) summary.textContent+='  ·  Büyük hatalar: '+r.blunders.length;
    if(r.phases&&r.phases.length){
      const parent=summary.parentNode;
      let phase=parent.__postGamePhases;
      if(!phase){ phase=document.createElement('div'); phase.className='muted'; parent.__postGamePhases=phase; }
      phase.textContent=r.phases.map(p=>p.phase+': '+p.plies+' hamle').join('  ·  ');
      parent.insertBefore(phase,summary.nextSibling);
    }
    if(window.GS&&typeof window.GS.onAnalysisResult==='function') window.GS.onAnalysisResult(r);
    const chart=$('analysisChart'); if(!chart) return;
    chart.innerHTML=''; chart.hidden=false;
    const max=Math.max(200,...(r.plies||[]).map(p=>Math.min(Math.abs(p.centipawns),800)));
    (r.plies||[]).forEach(p=>{
      const bar=document.createElement('div'); bar.className='bar'+(p.color==='b'?' black':'');
      bar.style.height=Math.max(3,Math.round(Math.min(Math.abs(p.centipawns),800)/max*100))+'%';
      bar.title='Hamle '+(p.ply)+' '+formatSanTR(p.san)+': '+(p.centipawns/100).toFixed(2);
      chart.appendChild(bar);
    });
    const list=$('analysisMoves'); if(!list) return;
    list.innerHTML='';
    (r.plies||[]).forEach(p=>{
      const row=document.createElement('div'); row.className='hrow';
      row.style.gridTemplateColumns='32px 1fr 1fr 56px';
      const badge=p.classification?document.createElement('span'):document.createElement('span');
      badge.textContent=classificationLabelTr(p.classification||'');
      badge.className='move-badge '+({'Blunder':'blunder','Mistake':'mistake','Inaccuracy':'inaccuracy','??':'blunder','?':'mistake','?!':'inaccuracy'}[p.classification]||'best');
      const mv=document.createElement('span'); mv.textContent=formatSanTR(p.san);
      const best=document.createElement('span'); best.className='muted'; best.textContent=formatSanTR(p.bestMoveSan||'');
      const cp=document.createElement('span'); cp.textContent=(p.centipawns/100).toFixed(2);
      row.append(badge,mv,best,cp); list.appendChild(row);
    });
  }
  async function runAnalysis(pgn,fen,variant,moves){
    try{
      const d=await api('/api/analyze',{pgn:pgn,fen:fen,variant:variant||'standard',moves:moves||[],budgetMs:25});
      renderAnalysisResult(d); return d;
    }catch(e){ renderAnalysisResult({ok:false,error:'Analiz isteği başarısız'}); }
  }
  async function loadArchivedAnalysis(){
    try{
      const db=await openThemeDB();
      if(!db) return;
      const all=await idbDone(db.transaction('games','readonly').objectStore('games').getAll());
      if(!all.length){ toast('Arşivde oyun yok'); return; }
      all.sort((a,b)=>String(b.id).localeCompare(String(a.id)));
      const g=all[0];
      const ta=$('analysisPgn'); if(ta) ta.value=g.pgn||g.moves.join(' ');
      const fe=$('analysisFen'); if(fe) fe.value='';
      await runAnalysis(g.pgn||g.moves.join(' '),g.fen||'',g.variant||'standard');
    }catch(e){ toast('Arşiv yüklenemedi'); }
  }
  function pgnStartFen(pgn){
    const m=String(pgn||'').match(/\[FEN\s+"([^"]+)"\]/i);
    return m?m[1]:'';
  }
  function captureFinishedGame(){
    if(!state) return;
    finishedGameCapture={
      moves:state.moves?state.moves.slice():[],
      variant:state.variant||'standard',
      fen:gameInitialFen||pgnStartFen(state.pgn)||'',
      pgn:state.pgn||''
    };
  }
  function openAnalysisFromGame(){
    const captured=finishedGameCapture||{};
    const handoff={
      moves:(captured.moves&&captured.moves.length?captured.moves:(state&&state.moves||[])).slice(),
      variant:captured.variant||(state&&state.variant)||'standard',
      startFen:captured.fen||gameInitialFen||pgnStartFen(captured.pgn||state&&state.pgn)||'',
      pgn:captured.pgn||(state&&state.pgn)||'',
      result:state&&state.status||'',resultReason:state&&state.resultReason||'',
      whiteName:'Beyaz',blackName:'Siyah'
    };
    try{ sessionStorage.setItem('pendingAnalysisGame',JSON.stringify(handoff)); }catch(e){}
    window.location.href='/analysis';
  }

  function launchArchiveAnalysis(g){
    if(!g) return;
    const handoff={moves:(g.moves||[]).slice(),variant:g.variant||'standard',
      startFen:g.fen||pgnStartFen(g.pgn)||'',pgn:g.pgn||'',
      result:g.result||'',resultReason:g.reason||'',
      whiteName:'Beyaz',blackName:'Siyah'};
    try{ sessionStorage.setItem('pendingAnalysisGame',JSON.stringify(handoff)); }catch(e){}
    window.location.href='/analysis';
  }
  function loadArchivedGame(g){
    if(!g||!g.snapshots||!g.snapshots.length){ toast('Arşiv girdisinde inceleme verisi yok'); return; }
    APP.game.reset(); APP.review.reset();
    mode='ai'; gameId=null;
    showGame(); roomPanel.hidden=true; setDock(true);
    $('analyzePostBtn').hidden=false;
    $('reactionBar').hidden=true; $('chatPills').hidden=true; $('chatBox').hidden=true;
    reviewSnapshots=g.snapshots.map(s=>JSON.parse(JSON.stringify(s)));
    reviewIndex=reviewSnapshots.length-1;
    viewState=reviewSnapshots[reviewIndex];
    state={
      fen:viewState.fen,board:Array.from(viewState.board||[]),turn:viewState.turn,
      playerColor:viewState.turn,moves:(viewState.moves||[]).slice(),
      lastMove:viewState.lastMove,inCheck:!!viewState.inCheck,status:'finished',
      material:JSON.parse(JSON.stringify(viewState.material||{})),
      evaluation:JSON.parse(JSON.stringify(viewState.evaluation||{})),
      pgn:g.pgn||'',variant:g.variant||'standard',ecoCode:g.eco||'',
      clocks:{white:0,black:0,unlimited:true,active:viewState.turn,running:false}
    };
    freezeClocks();
    ownerDocumentTitle();
    renderBoard(); renderCaptured(); renderEval(viewState.evaluation);
    renderHistory(); renderCheckPips(state); renderOpeningBadge(state);
    setReviewIndex(reviewIndex);
    toast('Arşivdeki oyun yüklendi — inceleme kontrollerini kullanın');
  }
  function ownerDocumentTitle(){}

  function updateClocks(){
    if(!state) return;
    const el=clockRef.frozen?0:performance.now()-clockRef.t;
    let w=clockRef.white, b=clockRef.black;
    if(clockRef.active==='w') w-=el; else if(clockRef.active==='b') b-=el;
    if(w<0)w=0; if(b<0)b=0;
    const topIsWhite=orientation==='b';
    const topMs=topIsWhite?w:b, botMs=topIsWhite?b:w;
    const unlimited=state.clocks.unlimited;
    clockTop.textContent=unlimited?'∞':fmt(topMs); clockBottom.textContent=unlimited?'∞':fmt(botMs);
    const topActive=!clockRef.frozen&&clockRef.active===(topIsWhite?'w':'b');
    const botActive=!clockRef.frozen&&clockRef.active===(topIsWhite?'b':'w');
    clockTop.classList.toggle('active',topActive); clockBottom.classList.toggle('active',botActive);
    clockTop.classList.toggle('low',!unlimited&&topMs<CONFIG.ui.lowClockMs); clockBottom.classList.toggle('low',!unlimited&&botMs<CONFIG.ui.lowClockMs);
    if(!unlimited&&!clockRef.frozen&&state.status==='playing'&&!appearance.muted){
      const local=state.playerColor==='b'?'b':'w';
      const activeLocal=clockRef.active===local;
      const low=local==='w'?w:b;
      const sec=Math.ceil(low/1000);
      if(activeLocal&&low>0&&low<CONFIG.ui.lowClockMs&&sec!==lastLowSecond&&!document.hidden){
        lastLowSecond=sec;
        sound('tick');
        haptic([10]);
        if(sec===10) toast('Süre azalıyor: 10 saniye kaldı');
      }
      if(!activeLocal||low>=CONFIG.ui.lowClockMs) lastLowSecond=-1;
    }
  }
  function syncClockRef(){
    clockRef={white:state.clocks.white,black:state.clocks.black,active:state.clocks.active,
              t:performance.now(),frozen:false};
    const running=state.status==='playing'&&state.clocks.running!==false;
    if(running) startClockTimer(); else freezeClocks();
    updateClocks();
  }
  function setClockColorText(){
    if(!state) return;
    const topIsWhite=orientation==='b';
    clockTop.title=topIsWhite?'Beyaz':'Siyah'; clockBottom.title=topIsWhite?'Siyah':'Beyaz';
  }

  function applyState(s){
    const hadState=!!state;
    const prevMoves=state?state.moves.length:0;
    const movesChanged=!!(s&&s.moves.length!==prevMoves);
    state=s;
    if(!hadState){
      // A reconnect snapshot is synchronization, not a fresh game transition.
      lastSoundMoves=state.moves.length;
      if(state.status!=='playing') lastStatus=state.status;
    }
    if(state.moves.length<lastSoundMoves) lastSoundMoves=state.moves.length;
    if(state.moves.length===0&&state.status==='playing'&&state.fen&&
       String(state.fen).indexOf('optimistic:')!==0) gameInitialFen=state.fen;
    if(!reviewSnapshots.length) resetReview();
    if(state.moves.length>prevMoves) recordSnapshot(s);
    else if(state.fen&&String(state.fen).indexOf('optimistic:')!==0){
      // Replace the placeholder snapshot painted by the optimistic move.
      const existing=reviewSnapshots[state.moves.length];
      if(existing&&String(existing.fen).indexOf('optimistic:')===0){
        reviewSnapshots[state.moves.length]=snapshotOf(state,state.moves.length);
      }
    }
    syncClockRef(); setClockColorText();
    const personaBadge=$('gamePersonaBadge');
    if(personaBadge){ personaBadge.hidden=mode!=='ai'||!state.personaName; personaBadge.textContent=state.personaName?('Bot: '+personaDisplayTr(state.personaName)+' · Seviye '+state.difficulty):''; }
    if(viewState){
      if(movesChanged) renderHistory({newMove:movesChanged});
    } else {
      if(!dragState) renderBoard();
      if(movesChanged) renderHistory({newMove:movesChanged});
      else { const pgnEl=$('pgn'); if(pgnEl) pgnEl.value=state.pgn||''; }
      renderEval(); renderCaptured(); renderOpeningBadge(s); renderCheckPips(s); renderPockets();
    }
    if(state.status!=='playing'){
      queuedPremove=null; premoveFrom=null; pocketSelected=null;
      if(promoModal&&!promoModal.hidden) closePromo();
    }
    const active=state.turn==='w'?'Beyazın hamlesi':'Siyahın hamlesi';
    if(state.status==='playing'){
      statusPill.textContent=(mode==='online'?'Çevrimiçi · ':'')+active+(state.inCheck?" · şah çekildi":"");
      resetOutcome();
    }
    if(state.moves.length>lastSoundMoves){
      playMoveSound(state.moves[state.moves.length-1]||'',state.inCheck,state.variant);
      lastSoundMoves=state.moves.length;
    }
    if(state.status!=='playing'&&lastStatus==='playing'){
      sound('end');
      haptic([50,50,50]);
      captureFinishedGame();
      showOutcome();
      saveFinishedGame();
    }
    lastStatus=state.status;
    if(prevMoves!==state.moves.length) selected=null;
    if(window.GSGameReview&&window.GSGameReview.onState) window.GSGameReview.onState(state);
    if(window.GSOpenings&&window.GSOpenings.onPlayState) window.GSOpenings.onPlayState(state,viewState);
    if(window.GSSharing&&window.GSSharing.onState) window.GSSharing.onState(state);
    maybePlayPremove();
  }

  async function maybePlayPremove(){
    if(moveInFlight||premoveBusy||!queuedPremove||!state||state.status!=='playing') return;
    // Only fire once the opponent's move has arrived and it is our turn.
    if(state.turn!==state.playerColor) return;
    if(mode!=='online') return;
    if(roomState&&(!roomState.matchStarted||roomState.status!=='playing')) return;
    const p=queuedPremove;
    const remaining=premoveQueue.slice(1);
    premoveQueue=[]; queuedPremove=null; premoveFrom=null; premoveBusy=true;
    renderBoard();
    try{
      const legal=(state.legalMoves||[]).some(m=>m.from===p.from&&m.to===p.to&&
        (!p.promotion||(m.san||'').includes('='+p.promotion.toUpperCase())));
      if(!legal) return; // illegal head invalidates the whole speculative chain
      const ok=await sendMove(p.from,p.to,p.promotion||'');
      if(ok&&remaining.length) premoveQueue=remaining;
    }finally{ premoveBusy=false; renderBoard(); }
  }

  async function refreshState(){
    if(mode==='online'){
      const d=await api('/api/room/state?roomId='+encodeURIComponent(roomId)+'&clientId='+encodeURIComponent(roomCredential()));
      if(d.ok&&d.state){ handleRoomState(d.state,null); return d.state.game; }
      return null;
    }
    if(!gameId) return null;
    const d=await api('/api/state?gameId='+encodeURIComponent(gameId));
    return d.ok&&d.state?d.state:null;
  }

  function outcomeLabel(s){
    const titles={white_won:'Beyaz kazandı',black_won:'Siyah kazandı',draw:'Berabere'};
    const reasons={checkmate:'Şah mat',stalemate:'Pat',timeout:'Süre doldu',resignation:'Terk edildi',
      'draw agreed':'Anlaşmalı berabere','fifty-move rule':'50 hamle kuralı','threefold repetition':'Üç tekrar',
      'fivefold repetition':'Beş tekrar','insufficient material':'Yetersiz materyal',
      'insufficient material on time':'Sürede berabere','game aborted':'Oyun iptal'};
    return (titles[s.status]||'Oyun bitti')+' • '+(reasons[s.resultReason]||s.resultReason||'Sonuç');
  }
  function arrangeCompactToolbars(){
    const nav=$('moveNavCompact'), tools=$('boardToolsCompact');
    if(!nav||!tools) return;
    ['reviewFirst','reviewPrev','reviewNext','reviewLast'].forEach(id=>{
      const el=$(id); if(el&&el.parentElement!==nav) nav.appendChild(el);
    });
    ['flipBtn','arrowModeBtn','soundToggleBtn','newGameBtn'].forEach(id=>{
      const el=$(id); if(el&&el.parentElement!==tools) tools.appendChild(el);
    });
  }
  function setDock(postGame){
    const ing=$('inGameControls'), post=$('postGameControls');
    if(ing) ing.classList.toggle('active',!postGame);
    if(post) post.classList.toggle('active',postGame);
  }
  function showOutcome(){
    if(!state) return;
    const ot=$('outcomeText'); if(ot) ot.textContent=outcomeLabel(state);
    const strip=$('outcomeStrip');
    if(strip){ strip.classList.toggle('finished',state.status!=='draw'); strip.classList.toggle('draw',state.status==='draw'); }
    setDock(true);
    const ap=$('analyzePostBtn'); if(ap) ap.hidden=false;
    if(reviewSnapshots.length&&!viewState) setReviewIndex(reviewSnapshots.length-1);
    loadFairPlay();
  }
  async function loadFairPlay(){
    const panel=$('fairPlayPanel'); if(!panel||!state) return;
    const id=state.gameId||gameId||'';
    if(!id){ panel.hidden=true; return; }
    let path='/api/game/'+encodeURIComponent(id)+'/fairplay';
    if(mode==='online'&&roomId) path+='?clientId='+encodeURIComponent(seatToken||clientId)+'&sessionToken='+encodeURIComponent(seatToken||'');
    try{
      const d=await api(path);
      if(!d||d.ok===false){ panel.hidden=true; return; }
      panel.hidden=false;
      const verdict=d.verdict==='clean'?'Temiz':d.verdict==='watch'?'İzle':'İncele';
      const summary=$('fairPlaySummary');
      if(summary) summary.textContent='Karar: '+verdict+' · güven %'+Math.round(d.confidence||0)+' · '+((d.timing&&d.timing.samples)||0)+' hamle zamanı · motor uyumu %'+(d.engineAgreement||0);
      const stats=$('fairPlayStats'); if(stats){ stats.textContent='';
        [['Ortalama',((d.timing&&d.timing.meanMs)||0).toFixed(0)+' ms'],['Sapma',((d.timing&&d.timing.stddevMs)||0).toFixed(0)+' ms'],['Tutarlılık',Math.round((d.timing&&d.timing.consistency)||0)],['Sekme',((d.telemetry&&d.telemetry.tabBlurs)||0)]].forEach(([k,v])=>{const s=document.createElement('span');s.className='pill';s.textContent=k+': '+v;stats.appendChild(s);});
      }
      const crit=$('fairPlayCritical'); if(crit){ crit.textContent='';
        (d.criticalPositions||[]).forEach(c=>{const row=document.createElement('div');row.className='muted';row.textContent='#'+(c.ply||0)+' '+(c.moveSan||'')+' · '+c.kind+' · '+(c.swing>0?'+':'')+c.swing+' cp';crit.appendChild(row);});
        if(!(d.criticalPositions||[]).length){const row=document.createElement('div');row.className='muted';row.textContent='Kritik değerlendirme sıçraması yok.';crit.appendChild(row);}
      }
      const notes=$('fairPlayNotes'); if(notes) notes.textContent=(d.notes||[]).join(' ');
    }catch(e){ panel.hidden=true; }
  }
  function resetOutcome(){
    const ot=$('outcomeText'); if(ot) ot.textContent=(state&&state.turn==='b'?'Siyahın hamlesi':'Beyazın hamlesi');
    const strip=$('outcomeStrip'); if(strip) strip.classList.remove('finished','draw');
    const fp=$('fairPlayPanel'); if(fp) fp.hidden=true;
    setDock(false);
  }

  // Paint a legal local move synchronously so online play feels local. The
  // authoritative state arriving later simply replaces this prediction; a
  // server rejection restores the saved snapshot.
  function applyOptimisticMove(from,to,promo){
    if(!state) return null;
    const before=JSON.parse(JSON.stringify(state));
    const match=state.legalMoves.find(m=>m.from===from&&m.to===to&&
      (!promo||(m.san||'').includes('='+promo.toUpperCase())));
    if(!match) return null;
    const next=JSON.parse(JSON.stringify(state));
    next.fen='optimistic:'+from+to+(promo||'');
    const pc=next.board[idxOf(from)];
    const fi=idxOf(from), ti=idxOf(to);
    let placed=pc;
    if(promo){
      const kinds={q:5,r:4,b:3,n:2};
      placed=(pc>0?1:-1)*(kinds[promo]||5);
    }
    next.board[fi]=0;
    next.board[ti]=placed;
    const homeBase=pc>0?0:56, rookPiece=pc>0?4:-4;
    if(match.san.includes('O-O-O')){
      next.board[homeBase]=0;
      next.board[homeBase+3]=rookPiece;
    }else if(match.san.includes('O-O')){
      next.board[homeBase+7]=0;
      next.board[homeBase+5]=rookPiece;
    }
    // En passant removes a pawn beside the destination, not on it.
    const enPassant=Math.abs(pc)===1&&from[0]!==to[0]&&before.board[ti]===0;
    const capIdx=enPassant?(parseInt(from[1],10)-1)*8+(to.charCodeAt(0)-97):ti;
    if(enPassant) next.board[capIdx]=0;
    const captured=before.board[capIdx];
    if(captured){
      const values={1:1,2:3,3:3,4:5,5:9};
      const value=values[Math.abs(captured)]||0;
      next.material.advantage=(next.material.advantage||0)+(captured<0?value:-value);
      const list=captured<0?next.material.capturedWhite:next.material.capturedBlack;
      const letter={1:'p',2:'n',3:'b',4:'r',5:'q'}[Math.abs(captured)];
      if(letter) list.push(letter);
    }
    next.lastMove={from:from,to:to,san:match.san};
    next.moves.push(match.san);
    next.turn=state.turn==='w'?'b':'w';
    next.legalMoves=[];
    next.inCheck=false;
    next.clocks=JSON.parse(JSON.stringify(state.clocks));
    next.clocks.active=next.turn;
    state=next;
    clockRef.active=next.turn;
    clockRef.t=performance.now();
    playMoveSound(match.san,false);
    lastSoundMoves=state.moves.length;
    recordSnapshot(next);
    selected=null; queuedPremove=null; premoveFrom=null;
    renderBoard(); renderCaptured(); renderHistory({newMove:true}); renderEval();
    statusPill.textContent=(mode==='online'?'Çevrimiçi · ':'')+(next.turn==='w'?'Beyazın hamlesi':'Siyahın hamlesi');
    resetOutcome();
    updateClocks();
    return {before:before,san:match.san};
  }
  function rollbackOptimistic(snapshot){
    if(!snapshot) return;
    state=snapshot.before;
    lastSoundMoves=state.moves.length;
    syncClockRef(); setClockColorText();
    renderBoard(); renderCaptured(); renderHistory(); renderEval();
  }

  async function sendDrop(piece,to){
    if(moveInFlight||!state) return false;
    moveInFlight=true;
    try{
      let data;
      try{
        data=mode==='online'
          ? await api('/api/room/move',{roomId:roomId,clientId:seatToken||clientId,from:'',to:to,promo:'',drop:piece})
          : await api('/api/move',{gameId:gameId,from:'',to:to,promo:'',drop:piece});
      }catch(e){ toast((e&&e.message)||'Taş bırakılamadı — tekrar deneyin'); return false; }
      if(!data.ok){ sound('illegal'); toast(data.error||'Geçersiz bırakma'); return false; }
      clearAnnotations();
      if(mode==='online'){
        if(data.state) handleRoomState(data.state,null); else refreshState();
      }else applyState(data.state);
      return true;
    }finally{ moveInFlight=false; }
  }

  async function sendMove(from,to,promo){
    if(moveInFlight) return false;
    moveInFlight=true;
    try{
      const optimistic=mode==='online'&&state&&state.turn===state.playerColor
        ?applyOptimisticMove(from,to,promo):null;
      let data;
      try{
        data=mode==='online'
          ? await api('/api/room/move',{roomId:roomId,clientId:seatToken||clientId,from:from,to:to,promo:promo||''})
          : await api('/api/move',{gameId:gameId,from:from,to:to,promo:promo||''});
      }catch(e){
        rollbackOptimistic(optimistic);
        toast((e&&e.message)||'Hamle yapılamadı — tekrar deneyin');
        return false;
      }
      if(!data.ok){
        rollbackOptimistic(optimistic);
        sound('illegal');
        toast(data.error||'Geçersiz hamle');
        return false;
      }
      clearAnnotations();
      if(mode==='online'){
        if(data.state) handleRoomState(data.state,null);
        else if(data.moveCount) refreshState();
      }else{
        applyState(data.state);
      }
      return true;
    }finally{ moveInFlight=false; }
  }

  // V30-38: algebraic keyboard move entry. Turkish SAN letters (Ş, V, K, F, A)
  // and UCI both resolve through the same legal-move list the board uses, so
  // ambiguous notation is rejected deterministically.
  const SAN_TR={Ş:'K',V:'Q',K:'R',F:'B',A:'N'};
  function normalizeSANTR(token){
    const t=String(token||'').trim();
    if(!t) return t;
    // Only the leading piece letter is translated; file letters (a-h) stay
    // untouched so a pawn move such as a4 is not mistaken for a knight.
    return (SAN_TR[t[0]]||t[0])+t.slice(1);
  }
  function resolveAlgebraicMove(token){
    if(!state||!state.legalMoves) return null;
    const t=String(token||'').trim();
    if(!t) return null;
    // UCI: e2e4 / g1f3 / e7e8q
    if(/^[a-h][1-8][a-h][1-8][qrbnQRBN]?$/.test(t)){
      const from=t.slice(0,2), to=t.slice(2,4), promo=(t[4]||'').toLowerCase();
      return state.legalMoves.find(m=>m.from===from&&m.to===to&&(m.promotion||'').toLowerCase()===promo)||null;
    }
    const san=normalizeSANTR(t);
    const matches=state.legalMoves.filter(m=>m.san===san);
    return matches.length===1?matches[0]:null;
  }
  async function submitKeyboardMove(){
    const input=$('keyboardMoveInput'), status=$('keyboardMoveStatus');
    const move=resolveAlgebraicMove(input&&input.value);
    if(!move){ if(status) status.textContent='Hamle belirsiz veya yasal değil'; sound('illegal'); return false; }
    const ok=await sendMove(move.from,move.to,move.promotion||'');
    if(status) status.textContent=ok?'Hamle oynandı':'Hamle reddedildi';
    if(input&&ok) input.value='';
    return ok;
  }
  function initKeyboardMoveEntry(){
    const bar=$('keyboardMoveBar');
    const enabled=safeStorageGet('satranc-keyboard-entry')==='1';
    if(bar) bar.hidden=!enabled;
    on('keyboardMoveSubmit','click',submitKeyboardMove);
    on('keyboardMoveInput','keydown',e=>{
      if(e.key==='Enter'){ e.preventDefault(); submitKeyboardMove(); }
      if(e.key==='Escape'&&$('keyboardMoveInput')) $('keyboardMoveInput').value='';
    });
    const toggle=$('keyboardEntryToggle');
    if(toggle){
      toggle.checked=enabled;
      toggle.addEventListener('change',()=>{
        safeStorageSet('satranc-keyboard-entry',toggle.checked?'1':'0'); publishSettings('keyboardEntry',toggle.checked);
        if(bar) bar.hidden=!toggle.checked;
      });
    }
    ['autoQueenToggle','timePulseToggle'].forEach(id=>{
      const el=$(id);
      if(el) el.checked=safeStorageGet('satranc-'+id)==='1';
      if(el) el.addEventListener('change',()=>{ safeStorageSet('satranc-'+id,el.checked?'1':'0'); publishSettings(id,el.checked); });
    });
    const pieceSet=$('pieceSetSelect');
    if(pieceSet) pieceSet.addEventListener('change',()=>{ safeStorageSet('satranc-piece-set',pieceSet.value); publishSettings('pieceSet',pieceSet.value); });
  }
  initKeyboardMoveEntry();
  try{
    if(window.GSCore&&window.GSCore.events&&window.GSCore.events.subscribeSettings){
      window.GSCore.events.subscribeSettings(msg=>{
        if(!msg||!msg.key) return;
        if(msg.key==='keyboardEntry'){
          const bar=$('keyboardMoveBar'); if(bar) bar.hidden=!msg.value;
        }
        if(msg.key==='pieceSet'||msg.key==='appearance') applyTheme();
      });
    }
  }catch(e){}

  // -------------------------------------------------------------------------
  // Board input
  // -------------------------------------------------------------------------
  async function handleSquareTap(sq){
    if(mode==='analysis'){ await handleAnalysisTap(sq); return; }
    if(mode==='puzzle'){ handlePuzzleTap(sq); return; }
    if(moveInFlight) return;
    if(!APP.annotations.arrowMode&&(APP.annotations.arrows.length||APP.annotations.squares.length)) clearAnnotations();
    if(!state||state.status!=='playing'||viewState) return;
    if(mode==='online'&&roomState&&(!roomState.matchStarted||roomState.status!=='playing')){
      toast(roomState.guestJoined?'Ev sahibinin başlatması bekleniyor':'Arkadaşının katılması bekleniyor'); return;
    }
    const pc=state.board[idxOf(sq)];
    const mine=state.playerColor==='w'?pc>0:pc<0;
    if(pocketSelected){
      if(state.status==='playing'&&state.turn===state.playerColor&&dropTargets(pocketSelected).includes(sq)){
        const piece=pocketSelected; pocketSelected=null; await sendDrop(piece,sq); return;
      }
      pocketSelected=null; renderBoard();
    }

    if(state.turn!==state.playerColor){
      if(queuedPremove&&(sq===queuedPremove.to||sq===queuedPremove.from)){
        clearPremoveQueue(); toast('Ön hamle iptal edildi'); return;
      }
      const gb=ghostBoard();
      if(premoveFrom===null){
        if(!mine||!premoveTargets(sq,gb).length) return;
        premoveFrom=sq; renderBoard(); return;
      }
      if(sq===premoveFrom){ premoveFrom=null; renderBoard(); return; }
      if(premoveTargets(premoveFrom,gb).includes(sq)){
        if(isPromotionMove(premoveFrom,sq)){
          pendingPromo={from:premoveFrom,to:sq,premove:true};
          updatePromoPieces(); openModalEl(promoModal,'[data-promo="q"]'); premoveFrom=null; return;
        }
        pushPremove({from:premoveFrom,to:sq,promotion:''}); premoveFrom=null; return;
      }
      if(mine&&premoveTargets(sq,gb).length){ premoveFrom=sq; renderBoard(); return; }
      premoveFrom=null; renderBoard(); return;
    }

    queuedPremove=null; premoveFrom=null;
    if(selected===null){
      if(!mine||!targetsFor(sq).length){ return; }
      selected=sq; renderBoard(); return;
    }
    if(sq===selected){ selected=null; renderBoard(); return; }
    if(targetsFor(selected).includes(sq)){
      if(isPromotionMove(selected,sq)){
        pendingPromo={from:selected,to:sq}; updatePromoPieces(); openModalEl(promoModal,'[data-promo="q"]'); return;
      }
      const from=selected; selected=null; await sendMove(from,sq,null); return;
    }
    if(mine&&targetsFor(sq).length){ selected=sq; renderBoard(); return; }
    selected=null; renderBoard();
  }
  if(boardEl){
  boardEl.addEventListener('click',e=>{
    if(suppressClick){ suppressClick=false; return; }
    const cell=e.target.closest('.sq'); if(!cell) return;
    handleSquareTap(cell.dataset.sq).catch(e=>toast((e&&e.message)||'Hamle yapılamadı'));
  });

  boardEl.addEventListener('contextmenu',e=>{
    e.preventDefault();
    if(dragState) cancelDrag();
    if(APP.annotations.drawing) return; // contextmenu may precede pointerup
    if(annotationCompletedAt&&Date.now()-annotationCompletedAt<300){
      annotationCompletedAt=0; return; // and it may follow pointerup
    }
    annotationCompletedAt=0;
    if(queuedPremove||premoveFrom||selected){
      queuedPremove=null; premoveFrom=null; selected=null; toast('Ön hamle iptal edildi'); renderBoard();
    }else if(APP.annotations.arrows.length||APP.annotations.squares.length){
      clearAnnotations();
    }
  });

  async function commitDrag(from,to){
    if(mode==='analysis'){
      const snap=analysisSnap();
      const srcPc=snap?(snap.board[idxOf(from)]||0):0;
      const rank=parseInt(String(to).slice(1),10);
      const promo=Math.abs(srcPc)===1&&(rank===1||rank===8)?'q':'';
      analysisSelected=null;
      await analysisMove(from,to,promo);
      return;
    }
    if(mode==='puzzle'){
      if(!puzzle||puzzle.solved||from===to) return;
      const pc=state.board[idxOf(from)]||0;
      const mine=state.playerColor==='w'?pc>0:pc<0;
      if(mine) await submitPuzzleMove(from,to);
      return;
    }
    if(moveInFlight) return;
    if(!state||state.status!=='playing'||viewState) return;
    if(mode==='online'&&roomState&&!roomState.matchStarted) return;
    const pc=state.board[idxOf(from)];
    const mine=state.playerColor==='w'?pc>0:pc<0;
    if(!mine||to===from) return;
    if(state.turn===state.playerColor){
      if(!targetsFor(from).includes(to)) return;
      if(isPromotionMove(from,to)){ pendingPromo={from:from,to:to}; updatePromoPieces(); openModalEl(promoModal,'[data-promo="q"]'); return; }
      await sendMove(from,to,null);
    }else{
      if(!premoveTargets(from,ghostBoard()).includes(to)) return;
      if(isPromotionMove(from,to)){
        pendingPromo={from:from,to:to,premove:true};
        updatePromoPieces(); openModalEl(promoModal,'[data-promo="q"]'); return;
      }
      pushPremove({from:from,to:to,promotion:''}); premoveFrom=null;
    }
  }
  function cancelDrag(){
    const wasMoved=!!(dragState&&dragState.moved);
    if(dragState&&dragState.ghost) dragState.ghost.remove();
    dragState=null; boardEl.style.touchAction=''; boardEl.classList.remove('dragging');
    // A tap loses its implicit pointer capture after pointerup. Only a real
    // drag (threshold crossed) may clear the tap-to-select selection.
    if(wasMoved){ selected=null; renderBoard(); }
  }
  function squareFromPoint(x,y){
    const el=document.elementFromPoint(x,y);
    const cell=el&&el.closest?el.closest('.sq'):null;
    return cell?cell.dataset.sq:null;
  }
  boardEl.addEventListener('pointerdown',e=>{
    if(dragState||APP.annotations.drawing) return; // ignore additional touches
    if(!state||state.status!=='playing'||viewState) return;
    const right=e.pointerType==='mouse'&&e.button===2;
    const cell=e.target.closest('.sq');
    if(right||APP.annotations.arrowMode){
      if(!cell) return;
      APP.annotations.drawing={from:cell.dataset.sq,to:cell.dataset.sq,
        pointerId:e.pointerId,color:right?'#ff5a3c':'#4fc3f7'};
      if(e.pointerType!=='mouse') boardEl.style.touchAction='none';
      try{ boardEl.setPointerCapture(e.pointerId); }catch(err){}
      e.preventDefault(); return;
    }
    if(e.pointerType==='mouse'&&e.button!==0) return;
    if(!cell) return;
    const from=cell.dataset.sq, pc=state.board[idxOf(from)];
    const mine=state.playerColor==='w'?pc>0:pc<0;
    if(!mine) return;
    dragState={from:from,startX:e.clientX,startY:e.clientY,pointerId:e.pointerId,moved:false,ghost:null};
    if(e.pointerType!=='mouse') boardEl.style.touchAction='none';
    // Do not capture a tap: pointer capture retargets the compatibility click
    // to the board container, so handleSquareTap never receives its square.
    // Capture only once the gesture has crossed the real drag threshold.
  });
  boardEl.addEventListener('pointermove',e=>{
    const drawing=APP.annotations.drawing;
    if(drawing&&e.pointerId===drawing.pointerId){
      const sq=squareFromPoint(e.clientX,e.clientY);
      if(sq){ drawing.to=sq; renderAnnotations(); }
      return;
    }
    if(!dragState||e.pointerId!==dragState.pointerId||!state) return;
    const dx=e.clientX-dragState.startX, dy=e.clientY-dragState.startY;
    if(!dragState.moved&&Math.hypot(dx,dy)<CONFIG.ui.dragThreshold) return;
    if(!dragState.moved){
      dragState.moved=true;
      boardEl.classList.add('dragging');
      try{ boardEl.setPointerCapture(e.pointerId); }catch(err){}
      const ghost=document.createElement('div');
      ghost.className='drag-ghost';
      ghost.appendChild(makePieceEl(state.board[idxOf(dragState.from)]));
      document.body.appendChild(ghost);
      dragState.ghost=ghost;
      selected=dragState.from; renderBoard();
    }
    dragState.ghost.style.left=(e.clientX-26)+'px';
    dragState.ghost.style.top=(e.clientY-26)+'px';
  });
  boardEl.addEventListener('pointerup',async e=>{
    const drawing=APP.annotations.drawing;
    if(drawing&&e.pointerId===drawing.pointerId){
      APP.annotations.drawing=null; boardEl.style.touchAction='';
      try{ boardEl.releasePointerCapture(e.pointerId); }catch(err){}
      suppressClick=true;
      setTimeout(()=>{ suppressClick=false; },CONFIG.timers.suppressClick);
      const sq=squareFromPoint(e.clientX,e.clientY)||drawing.to;
      if(sq===drawing.from){
        const list=APP.annotations.squares;
        const found=list.findIndex(a=>a.sq===sq&&a.color===drawing.color);
        if(found>=0) list.splice(found,1); else list.push({sq:sq,color:drawing.color});
      }else{
        APP.annotations.arrows.push({from:drawing.from,to:sq,color:drawing.color});
      }
      annotationCompletedAt=Date.now();
      renderAnnotations();
      e.preventDefault(); return;
    }
    if(!dragState||e.pointerId!==dragState.pointerId) return;
    const drag=dragState; dragState=null; boardEl.style.touchAction=''; boardEl.classList.remove('dragging');
    try{ boardEl.releasePointerCapture(drag.pointerId); }catch(err){}
    if(drag.ghost) drag.ghost.remove();
    if(!drag.moved) return;
    suppressClick=true;
    setTimeout(()=>{ suppressClick=false; },CONFIG.timers.suppressClick);
    const under=document.elementFromPoint(e.clientX,e.clientY);
    const target=under&&under.closest?under.closest('.sq'):null;
    const to=target&&target.dataset.sq;
    selected=null; renderBoard();
    if(to){ try{ await commitDrag(drag.from,to); }catch(e){ toast((e&&e.message)||'Hamle yapılamadı'); } }
  });
  function cancelBoardGesture(){
    boardEl.style.touchAction='';
    if(APP.annotations.drawing){ APP.annotations.drawing=null; renderAnnotations(); }
    if(dragState) cancelDrag();
  }
  boardEl.addEventListener('pointercancel',cancelBoardGesture);
  boardEl.addEventListener('lostpointercapture',cancelBoardGesture);
  window.addEventListener('blur',cancelBoardGesture);
  document.addEventListener('visibilitychange',()=>{ if(document.hidden) cancelBoardGesture(); });
  }

  function closePromo(){
    pendingPromo=null; closeModalEl(promoModal);
    selected=null; renderBoard();
  }
  document.querySelectorAll('[data-promo]').forEach(btn=>{
    btn.addEventListener('click',async()=>{
      const p=pendingPromo; pendingPromo=null; closeModalEl(promoModal);
      if(!p) return;
      if(p.premove){
        pushPremove({from:p.from,to:p.to,promotion:btn.dataset.promo}); return;
      }
      await sendMove(p.from,p.to,btn.dataset.promo);
    });
  });
  on('promoCancelBtn', 'click',closePromo);
  if(promoModal) promoModal.addEventListener('click',e=>{ if(e.target===promoModal) closePromo(); });

  // -------------------------------------------------------------------------
  // Single-player vs AI (unchanged behaviour)
  // -------------------------------------------------------------------------
  async function startGame(rematch,fen){
    leaveRoom();
    freezeClocks();
    const s=settings();
    if(fen) s.fen=fen;
    const data=rematch?await api('/api/rematch',Object.assign({gameId:gameId},s)):await api('/api/new',s);
    if(!data.ok){ toast(data.error||'Oyun başlatılamadı'); return; }
    gameId=data.gameId||gameId;
    showGame(); roomPanel.hidden=true;
    $('reactionBar').hidden=true; $('chatPills').hidden=true; $('chatBox').hidden=true;
    $('giftTimeBtn').hidden=true; $('arenaBackBtn').hidden=true;
    setDock(false);
    $('resignBtn').hidden=false; $('drawBtn').hidden=false; $('leaveTableBtn').hidden=true;
    APP.game.reset(); APP.review.reset();
    if(blindfold) blindfold.reset();
    orientation=data.state.playerColor==='b'?'b':'w';
    applyState(data.state);
    sound('start');
  }

  // -------------------------------------------------------------------------
  // Online multiplayer
  // -------------------------------------------------------------------------
  function roomCredential(){ return spectatorId||seatToken||clientId||''; }
  function roomPost(endpoint,extra){
    return api('/api/room/'+endpoint,Object.assign({roomId:roomId,clientId:roomCredential()},extra||{}));
  }
  function isExpiredError(message){
    return /not found|invalid seat token|expired|closed/i.test(message||'');
  }
  function showExpiredRoom(){
    const notice=$('expiredNotice');
    notice.hidden=false;
    clearTimeout(notice._timer);
    notice._timer=setTimeout(()=>{ notice.hidden=true; },CONFIG.timers.expiredNotice);
    if(mode==='online') returnToMenu(); else showMenu();
  }
  function notifyLeave(){
    if(mode!=='online'||!roomId||!seatToken) return;
    const url='/api/rooms/'+encodeURIComponent(roomId)+'/leave';
    const payload=JSON.stringify({clientId:seatToken});
    try{
      if(navigator.sendBeacon){
        navigator.sendBeacon(url,new Blob([payload],{type:'application/json'}));
      }else{
        fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:payload,keepalive:true}).catch(()=>{});
      }
    }catch(e){}
  }
  async function roomAction(action){
    const d=await roomPost('action',{action:action});
    if(d&&d.state) handleRoomState(d.state,null);
    else if(d&&d.error){
      if(isExpiredError(d.error)) showExpiredRoom();
      else toast(d.error);
    }
  }

  function connectTransport(){
    if(transport) transport.close();
    transport=RealtimeManager.create({roomId:roomId,clientId:roomCredential(),seat:seat});
    transport.onEvent(onRealtimeEvent);
    if(transport instanceof InternalTransport) setConn('on',config.transportMode==='ably'?'fallback (SSE)':'internal (SSE)');
    else setConn('on','ably');

    // Direct Go SSE stream in parallel with Ably: whichever delivers the move
    // first paints it; duplicate events are dropped by version/moveCount.
    if(directStream){ directStream.close(); directStream=null; }
    if(typeof EventSource==='undefined') return; // HTTP fallback poll remains active
    directStream=new EventSource('/api/rooms/'+encodeURIComponent(roomId)+'/stream?clientId='+encodeURIComponent(roomCredential())+
      '&spectatorId='+encodeURIComponent(spectatorId||''));
    ['hello','state','tick','reaction','chat','signal'].forEach(name=>{
      directStream.addEventListener(name,e=>{
        try{ onRealtimeEvent({type:name,data:JSON.parse(e.data)}); }catch(err){}
      });
    });
    directStream.onerror=()=>{ /* EventSource reconnects automatically */ };
  }

  function onRealtimeEvent(ev){
    if(!ev) return;
    if(ev.type==='transport_failed'){
      toast('Ably kullanılamıyor — yerleşik aktarım kullanılıyor');
      if(directStream){ directStream.close(); directStream=null; }
      if(transport) transport.close();
      transport=new InternalTransport({roomId:roomId,clientId:roomCredential(),seat:seat});
      transport.onEvent(onRealtimeEvent); transport.connect();
      setConn('on','fallback (SSE)');
      return;
    }
    if(ev.type==='presence'||ev.type==='tick') return;
    // Transports may nest the seq inside the inner data object.
    if(!ev.seq&&ev.data&&typeof ev.data==='object'&&ev.data.seq) ev.seq=ev.data.seq;
    // SSE events carry a monotonic seq; use it to drop duplicates and to
    // resync from the server if a queued event was lost.
    if(ev.seq&&(ev.type==='state'||ev.type==='hello')){
      if(ev.seq<=lastEventSeq) return;
      if(ev.seq>lastEventSeq+1&&mode==='online'&&roomId) refreshState();
      lastEventSeq=ev.seq;
    }
    let type=ev.type, payload=ev.data;
    // SSE delivers the realtime.Event wrapper; Ably delivers the inner data.
    // Normalise both shapes before dispatching.
    if(payload&&typeof payload.data==='object'&&payload.data!==null){
      if(type==='reaction'||type==='chat'||type==='signal'){
        if(!payload.emoji&&!payload.text) payload=payload.data;
      }else if(type==='state'||type==='hello'){
        payload=payload.data;
      }
    }
    if(type==='reaction'||type==='chat'||type==='signal'){
      floatEvent(payload,type);
      if(type==='chat') appendChatMessage(payload);
      return;
    }
    if(type==='hello') type='state';
    if(type==='state'&&payload&&(payload.host||payload.guest)){
      const view=(seat==='guest'?payload.guest:payload.host)||payload.guest||payload.host;
      if(view) handleRoomState(view,payload.note||null);
    }else if(type==='state'&&payload&&payload.game){
      handleRoomState(payload,null); // bare RoomState from `hello`
    }
  }

  function handleRoomState(rs,note){
    if(!rs) return;
    // Ably, the direct SSE stream and the HTTP acknowledgment can all deliver
    // the same state. Newest version wins; equal versions are ignored unless
    // they carry a presence note.
    if(rs.version&&rs.version<lastAppliedVersion) return;
    if(rs.version===lastAppliedVersion&&state&&(rs.moveCount||0)<=state.moves.length&&!note) return;
    if(rs.version) lastAppliedVersion=rs.version;
    roomState=rs;
    if(rs.game&&rs.game.moves.length===0&&reviewSnapshots.length>1){
      viewState=null; reviewSnapshots=[]; reviewIndex=-1;
    }
    if(note==='rematch'){
      lastSoundMoves=0; lastLowSecond=-1; lastDrawOffer='';
      bannerShownForRoom=null; queuedPremove=null; premoveFrom=null;
      promoModal.hidden=true; drawModal.hidden=true;
      if(blindfold) blindfold.reset();
    }
    const previousSeat=seat;
    seat=rs.yourSeat==='spectator'?seat:rs.yourSeat;
    // Keep a manual flip: only set orientation when the seat actually changes.
    if(previousSeat!==seat||!orientation) orientation=rs.yourColor==='b'?'b':'w';
    if(rs.matchStarted) roomPanel.hidden=true; // keep the board uncluttered on both seats
    $('roomCodePill').textContent=rs.roomId;
    $('oppDot').className='dot '+((seat==='host'?rs.guestConnected:rs.hostConnected)?'on':'off');
    $('oppStatus').textContent=(seat==='host'?rs.guestConnected:rs.hostConnected)?'Rakip bağlandı':'Rakip bağlantısı kesildi';

    if(seat==='host'){
      if(rs.guestJoined){
        $('friendBanner').hidden=false;
        $('waitingText').textContent='Arkadaşın oturdu. Hazır olduğunda maçı başlat.';
        $('startMatchBtn').hidden=false;
        if(note==='friend_joined'||bannerShownForRoom!==rs.roomId){
          bannerShownForRoom=rs.roomId;
          sound('notify');
        }
      }else{
        $('friendBanner').hidden=true;
        $('waitingText').textContent='Arkadaşının bağlantıyı açması bekleniyor…';
        $('startMatchBtn').hidden=true;
      }
    }else if(seat==='guest'){
      $('friendBanner').hidden=true;
      $('waitingText').textContent=rs.matchStarted?'Maç devam ediyor.':'Ev sahibinin maçı başlatması bekleniyor…';
      $('startMatchBtn').hidden=true;
    }

    if(rs.drawOfferedBy&&rs.drawOfferedBy!==rs.yourColor){
      if(lastDrawOffer!==rs.drawOfferedBy){ lastDrawOffer=rs.drawOfferedBy; openModalEl(drawModal,'#acceptDrawBtn'); }
    }else if(!rs.drawOfferedBy){ lastDrawOffer=''; drawModal.hidden=true; }

    if(rs.game){
      // applyState compares the incoming move count with the previous state;
      // assigning first would make movesChanged always false and leave the
      // online/spectator move list stale.
      applyState(rs.game);
      if(rs.role==='spectator') statusPill.textContent='Spectating · '+rs.roomId;
      const timed=rs.game.clocks&&!rs.game.clocks.unlimited;
      $('giftTimeBtn').hidden=!(mode==='online'&&!spectatorId&&rs.matchStarted&&rs.status==='playing'&&timed);
      renderSeriesBadge(rs.game.series);
      const eligible=mode==='online'&&!spectatorId&&arenaState&&arenaState.allowBerserk&&
        rs.matchStarted&&rs.status==='playing'&&timed&&rs.game.moves.length<2;
      const berserkBtn=$('berserkBtn');
      if(berserkBtn){
        berserkBtn.hidden=!eligible;
        if(eligible){
          berserkBtn.textContent='⚡ Berserk (+1 puan)';
          berserkBtn.title='ilk 2 hamleden önce kullanılabilir: süre yarıya iner, artış sıfırlanır. Galibiyette +1 puan.';
        }
      }
      $('clockTop').classList.toggle('berserk',!!rs.game.berserkBlack);
      $('clockBottom').classList.toggle('berserk',!!rs.game.berserkWhite);
      const berserkTop=$('berserkTop'), berserkBottom=$('berserkBottom');
      if(berserkTop){
        berserkTop.hidden=!rs.game.berserkBlack;
        berserkTop.title='Siyah Berserk kullandı: süre yarıya indi, artış sıfır';
        berserkTop.setAttribute('aria-label','Siyah Berserk kullandı');
      }
      if(berserkBottom){
        berserkBottom.hidden=!rs.game.berserkWhite;
        berserkBottom.title='Beyaz Berserk kullandı: süre yarıya indi, artış sıfır';
        berserkBottom.setAttribute('aria-label','Beyaz Berserk kullandı');
      }
    }
  }

  function renderSeriesBadge(s){
    const el=$('seriesBadge'); if(!el) return;
    el.hidden=!s;
    if(!s) return;
    el.textContent='Bo'+s.bestOf+' · '+s.whiteWins+'–'+s.blackWins+(s.draws?' ('+s.draws+')':'')+' · first to '+s.target;
  }

  // -------------------------------------------------------------------------
  // Mini Arena tournaments
  // -------------------------------------------------------------------------
  let arenaState=null, arenaId=null, arenaCode=null, arenaStream=null, arenaRoomId=null, arenaHostKey='', arenaPlayerToken='';
  function arenaPlayerId(){
    let id=safeStorageGet('satranc-arena-id');
    if(!id){ id='p-'+Math.random().toString(36).slice(2,10); safeStorageSet('satranc-arena-id',id); }
    return id;
  }
  function renderArenaState(st){
    if(!st) return;
    arenaState=st;
    $('arenaInfo').textContent=st.name+' · '+st.status+' · '+(st.durationMinutes||0)+'min · '+(st.variant||'standard');
    const me=arenaPlayerId();
    const leading=(st.leaderboard||[]).slice(0,8).map((p,i)=>{
      const row=document.createElement('div'); row.className='hrow';
      row.style.gridTemplateColumns='24px 1fr auto';
      const rank=document.createElement('span'); rank.className='num'; rank.textContent=(i+1)+'.';
      const name=document.createElement('span'); name.textContent=p.name+(p.id===me?' (you)':'');
      const score=document.createElement('span'); score.className='arena-score';
      const pts=document.createElement('span'); pts.textContent=p.score+' pts';
      score.appendChild(pts);
      const onFire=(p.onFire===true)||(Number(p.streak)>=2);
      if(onFire){
        const fire=document.createElement('span');
        fire.className='arena-fire';
        fire.textContent='🔥 x2';
        fire.title='Ateş serisi: kazançlar 2 kat puan';
        fire.setAttribute('aria-label','Ateş serisi, kazançlar 2 kat puan');
        score.appendChild(fire);
      }
      if(p.berserk){
        const bolt=document.createElement('span');
        bolt.className='arena-berserk';
        bolt.textContent='⚡ Berserk';
        bolt.title='Berserk kullanıldı: galibiyette +1 puan';
        bolt.setAttribute('aria-label','Berserk kullanıldı, galibiyette artı 1 puan');
        score.appendChild(bolt);
      }
      if(st.format==='swiss'){
        const sb=st.sonnebornBerger&&st.sonnebornBerger[p.id];
        const bh=st.buchholz&&st.buchholz[p.id];
        const extra=document.createElement('span');
        extra.className='arena-extra';
        extra.textContent=' · SB '+(sb!=null?sb.toFixed(1):'0.0')+' · BH '+(bh||0);
        score.appendChild(extra);
      }
      row.append(rank,name,score); return row;
    });
    const board=$('arenaLeaderboard'); board.innerHTML=''; leading.forEach(r=>board.appendChild(r));
    const pairs=$('arenaPairings');
    const activePairs=(st.pairings||[]).filter(p=>!p.finished).slice(-3);
    pairs.textContent='';
    if(!activePairs.length){
      pairs.textContent='Aktif eşleşme yok';
    }else{
      activePairs.forEach(p=>{
        const row=document.createElement('div'); row.className='hrow arena-pairing-row';
        const info=document.createElement('span');
        info.textContent=p.roomId+' · '+(p.white===me?'you':p.white)+' vs '+(p.black===me?'you':p.black);
        row.appendChild(info);
        if(p.berserkWhite||p.berserkBlack){
          const bolt=document.createElement('span');
          bolt.className='arena-berserk';
          bolt.textContent='⚡';
          bolt.title='Berserk kullanan oyuncu var';
          bolt.setAttribute('aria-label','Berserk kullanan oyuncu var');
          row.appendChild(bolt);
        }
        const fire=document.createElement('span');
        fire.className='arena-fire';
        fire.textContent='🔥';
        fire.title='Ateş serisi oyuncusu var';
        fire.setAttribute('aria-label','Ateş serisi oyuncusu var');
        const boardPlayers=Array.isArray(st.leaderboard)?st.leaderboard:[];
        const findPlayer=value=>boardPlayers.find(x=>x&&(x.id===value||x.name===value));
        const whitePlayer=findPlayer(p.white), blackPlayer=findPlayer(p.black);
        const fireOn=(whitePlayer&&(whitePlayer.onFire||Number(whitePlayer.streak)>=2))||
          (blackPlayer&&(blackPlayer.onFire||Number(blackPlayer.streak)>=2))||
          (p.whiteStreak>=2)||(p.blackStreak>=2);
        if(fireOn) row.appendChild(fire);
        pairs.appendChild(row);
      });
    }
    if(st.format==='swiss'&&st.crosstable){
      const cross=document.createElement('div');
      cross.className='muted';
      cross.textContent=Object.keys(st.crosstable).map(id=>id+': '+Object.keys(st.crosstable[id])
        .map(o=>o+'='+st.crosstable[id][o]).join(',')).join(' | ');
      pairs.appendChild(cross);
    }
    $('arenaLive').hidden=false;
    const isHost=!!arenaHostKey||st.hostId===me;
    $('arenaHostControls').hidden=!isHost;
    $('arenaKickRow').hidden=!isHost;
    const sel=$('arenaKickPlayer');
    if(sel&&isHost){
      sel.innerHTML='';
      (st.players||[]).filter(p=>p.id!==me).forEach(p=>{
        const o=document.createElement('option'); o.value=p.id; o.textContent=p.name; sel.appendChild(o);
      });
    }
    if(isHost&&$('tournamentFormat')) $('tournamentFormat').value=st.format||'arena';
    if(isHost&&$('tournamentBerserk')) $('tournamentBerserk').checked=!!st.allowBerserk;
  }
  async function refreshArenaList(){
    try{
      const d=await api('/api/arenas');
      const host=$('arenaList');
      if(!d.ok||!d.arenas||!d.arenas.length){ host.textContent='Henüz herkese açık arena yok'; return; }
      host.innerHTML='';
      d.arenas.forEach(a=>{
        const row=document.createElement('div'); row.className='hrow';
        row.style.gridTemplateColumns='1fr auto';
        const info=document.createElement('span');
        info.textContent=a.code+' · '+a.name+' · '+(a.players||[]).length+' players · '+a.status;
        const btn=document.createElement('button'); btn.className='secondary small'; btn.textContent='Join';
        btn.onclick=()=>joinArena(a.code);
        row.append(info,btn); host.appendChild(row);
      });
    }catch(e){ $('arenaList').textContent='Arena list unavailable'; }
  }
  async function createArena(){
    const tc=timeControl();
    const d=await api('/api/tournaments',{
      name:$('arenaName').value.trim()||'Arena',
      durationMinutes:parseInt($('arenaDuration').value,10)||15,
      baseSeconds:tc.baseSeconds,incrementSeconds:tc.incrementSeconds,
      variant:$('arenaVariant').value,maxPlayers:parseInt($('arenaMaxPlayers').value,10)||8,
      isPublic:true,playerId:arenaPlayerId(),playerName:$('arenaPlayerName').value.trim(),
      format:$('tournamentFormat').value,password:$('tournamentPassword').value.trim(),
      allowBerserk:$('tournamentBerserk').checked
    });
    if(!d.ok||d.error){ toast(d.error||'Arena oluşturulamadı'); return; }
    arenaId=d.id; arenaCode=d.code; arenaHostKey=d.hostKey||''; arenaPlayerToken=d.playerToken||'';
    renderArenaState(d.state);
    connectArenaStream(d.id);
    toast('Arena oluşturuldu: '+d.code);
  }
  async function joinArena(code){
    code=(code||$('arenaCode').value).trim();
    if(!code){ toast('Arena kodu girin'); return; }
    const d=await api('/api/arena/join',{code:code,playerId:arenaPlayerId(),playerName:$('arenaPlayerName').value.trim()});
    if(!d.ok||d.error){ toast(d.error||'Arenaya katılınamadı'); return; }
    arenaId=d.id; arenaCode=d.code; arenaHostKey=''; arenaPlayerToken=d.playerToken||'';
    renderArenaState(d.state);
    connectArenaStream(d.id);
    toast('Katılınan arena: '+d.code);
  }
  function connectArenaStream(id){
    if(arenaStream){ arenaStream.close(); arenaStream=null; }
    if(typeof EventSource==='undefined') return;
    arenaStream=new EventSource('/api/arena/events?id='+encodeURIComponent(id));
    arenaStream.addEventListener('arena_leaderboard',e=>{
      try{ const d=JSON.parse(e.data); if(d&&d.players) renderArenaState(d); }catch(err){}
    });
    arenaStream.addEventListener('arena_pairing',e=>{
      (async()=>{
        try{
          let d=JSON.parse(e.data);
          if(d&&d.data) d=d.data;
          if(!d||!d.roomId) return;
          const me=arenaPlayerId();
          if(d.white!==me&&d.black!==me) return;
          const seat=await api('/api/arena/seat',{arenaId:d.arenaId,roomId:d.roomId,playerId:me,sessionToken:arenaPlayerToken});
          if(!seat||!seat.ok){ toast(seat&&seat.error||'Arena koltuğuna katılınamadı'); return; }
          if(arenaStream){ arenaStream.close(); arenaStream=null; }
          arenaRoomId=d.roomId;
          enterRoom(d.roomId,seat.clientId,'?room='+encodeURIComponent(d.roomId),null,seat.seatToken,null,false);
          $('arenaBackBtn').hidden=false;
          toast('Arena eşleşmesi hazır');
        }catch(err){}
      
})();
    });
  }
  async function leaveArena(){
    if(arenaId) await api('/api/arenas/'+encodeURIComponent(arenaId)+'/leave',{playerId:arenaPlayerId()});
    if(arenaStream){ arenaStream.close(); arenaStream=null; }
    arenaState=null; arenaId=null; arenaCode=null; arenaHostKey=''; arenaPlayerToken='';
    $('arenaLive').hidden=true;
    refreshArenaList();
  }

  // -------------------------------------------------------------------------
  // Board editor: interactive piece placement + live FEN validation
  // -------------------------------------------------------------------------
  const EDITOR_PIECES=[
    {key:'',label:'Sil'},
    {key:'wK',label:'Beyaz şah'},{key:'wQ',label:'Beyaz vezir'},{key:'wR',label:'Beyaz kale'},
    {key:'wB',label:'Beyaz fil'},{key:'wN',label:'Beyaz at'},{key:'wP',label:'Beyaz piyon'},
    {key:'bK',label:'Siyah şah'},{key:'bQ',label:'Siyah vezir'},{key:'bR',label:'Siyah kale'},
    {key:'bB',label:'Siyah fil'},{key:'bN',label:'Siyah at'},{key:'bP',label:'Siyah piyon'}
  ];
  let editorBoard=Array(64).fill(''), editorSelection='', editorValidateTimer=null;
  let editorLastPlace={sq:'',tool:null,at:0};
  const EDITOR_PIECE_VAL={K:6,Q:5,R:4,B:3,N:2,P:1};
  function editorFenToBoard(fen){
    const out=Array(64).fill('');
    const rows=(fen.split(' ')[0]||'').split('/');
    for(let r=0;r<8;r++){
      const row=rows[r]||'8'; let f=0;
      for(const ch of row){
        if(ch>='1'&&ch<='8'){ f+=parseInt(ch,10); continue; }
        if(f<8) out[(7-r)*8+f]=(ch===ch.toUpperCase()?'w':'b')+ch.toUpperCase();
        f++;
      }
    }
    return out;
  }
  function editorBoardToFen(){
    let fen='';
    for(let r=7;r>=0;r--){
      let empty=0;
      for(let f=0;f<8;f++){
        const v=editorBoard[r*8+f];
        if(!v){ empty++; continue; }
        if(empty){ fen+=empty; empty=0; }
        fen+=(v[0]==='w'?v[1].toUpperCase():v[1].toLowerCase());
      }
      if(empty) fen+=empty;
      if(r>0) fen+='/';
    }
    const side=$('editorSide').value;
    let castle='';
    document.querySelectorAll('[data-castle]').forEach(cb=>{ if(cb.checked) castle+=cb.dataset.castle; });
    if(!castle) castle='-';
    return fen+' '+side+' '+castle+' - 0 1';
  }
  function editorToolLabel(){
    const found=EDITOR_PIECES.find(p=>p.key===editorSelection);
    return found?found.label:'Sil';
  }
  function syncEditorToolLabel(){
    const el=$('editorActiveTool');
    if(el) el.textContent='Aktif araç: '+editorToolLabel();
  }
  function placeEditorSquare(sqName,focusIt){
    const now=Date.now();
    // An accidental double-tap (or a touch+mouse compatibility pair) on the
    // same square with the same tool must place the piece exactly once.
    if(editorLastPlace.sq===sqName&&editorLastPlace.tool===editorSelection&&now-editorLastPlace.at<350) return false;
    editorLastPlace={sq:sqName,tool:editorSelection,at:now};
    const f=sqName.charCodeAt(0)-97, r=parseInt(sqName.slice(1),10)-1;
    if(f<0||f>7||r<0||r>7) return false;
    const idx=r*8+f;
    editorBoard[idx]=editorSelection||'';
    renderEditorBoard();
    const fenEl=$('editorFen'); if(fenEl) fenEl.value=editorBoardToFen();
    scheduleEditorValidate();
    if(focusIt){
      const again=$('editorBoard');
      const kids=again?again.children:null;
      const target=kids&&kids[(7-r)*8+f];
      if(target&&target.focus) target.focus();
    }
    return true;
  }
  function renderEditorBoard(){
    const host=$('editorBoard'); if(!host) return;
    const EDITOR_TR={K:'şah',Q:'vezir',R:'kale',B:'fil',N:'at',P:'piyon'};
    host.innerHTML='';
    for(let r=7;r>=0;r--){
      for(let f=0;f<8;f++){
        const idx=r*8+f;
        const sq=document.createElement('button');
        sq.type='button';
        sq.className='editor-sq '+((r+f)%2===0?'dark':'light');
        const sqName=String.fromCharCode(97+f)+(r+1);
        sq.dataset.sq=sqName;
        const v=editorBoard[idx];
        if(v){
          const pc=(v[0]==='w'?1:-1)*EDITOR_PIECE_VAL[v[1]];
          const pieceSpan=document.createElement('span');
          pieceSpan.setAttribute('aria-hidden','true');
          pieceSpan.appendChild(makePieceEl(pc));
          sq.appendChild(pieceSpan);
        }
        sq.setAttribute('aria-label',sqName+' '+(v?((v[0]==='w'?'beyaz ':'siyah ')+(EDITOR_TR[v[1]]||v[1])):'boş'));
        sq.onclick=()=>placeEditorSquare(sqName,true);
        sq.addEventListener('keydown',e=>{
          const kids=Array.from(host.children); const cur=kids.indexOf(sq); if(cur<0) return;
          const rowStart=cur-(cur%8), rowEnd=rowStart+7;
          let next=cur;
          if(e.key==='ArrowLeft') next=Math.max(rowStart,cur-1);
          else if(e.key==='ArrowRight') next=Math.min(rowEnd,cur+1);
          else if(e.key==='ArrowUp') next=Math.max(0,cur-8);
          else if(e.key==='ArrowDown') next=Math.min(kids.length-1,cur+8);
          else if(e.key==='Home') next=rowStart;
          else if(e.key==='End') next=rowEnd;
          else return;
          e.preventDefault(); if(kids[next]) kids[next].focus();
        });
        host.appendChild(sq);
      }
    }
  }
  function renderEditorPalette(){
    const host=$('editorPalette'); if(!host) return;
    host.innerHTML='';
    EDITOR_PIECES.forEach(p=>{
      const btn=document.createElement('button');
      btn.type='button';
      const active=editorSelection===p.key;
      btn.className='secondary small'+(active?' active':'');
      btn.setAttribute('aria-pressed',active?'true':'false');
      btn.title=p.label||'Sil';
      btn.setAttribute('aria-label',(p.label||'Sil')+' aracını seç');
      if(!p.key){ btn.textContent='×'; }
      else{
        const pc=(p.key[0]==='w'?1:-1)*EDITOR_PIECE_VAL[p.key[1]];
        btn.appendChild(makePieceEl(pc));
      }
      btn.onclick=()=>{
        editorSelection=p.key;
        editorLastPlace={sq:'',tool:null,at:0};
        renderEditorPalette();
      };
      host.appendChild(btn);
    });
    syncEditorToolLabel();
  }
  function enableEditorDrag(){
    const host=$('editorBoard');
    if(!host||!window.GSBoard||!window.GSBoard.enableDragDrop) return;
    window.GSBoard.enableDragDrop(host,{
      canDrag:()=>true,
      makeGhost:()=>{
        if(!editorSelection){ const span=document.createElement('span'); span.textContent='×'; span.style.cssText='font-size:36px;line-height:52px;text-align:center;display:block'; return span; }
        const pc=(editorSelection[0]==='w'?1:-1)*EDITOR_PIECE_VAL[editorSelection[1]];
        return makePieceEl(pc);
      },
      onDrop:(from,to)=>{ placeEditorSquare(to,false); },
      onDragMove:sq=>{ placeEditorSquare(sq,false); }
    });
  }
  function renderEditorCastling(){
    const host=$('editorCastling'); if(!host) return;
    host.innerHTML='';
    [['K','Beyaz O-O (kısa rok)'],['Q','Beyaz O-O-O (uzun rok)'],['k','Siyah O-O (kısa rok)'],['q','Siyah O-O-O (uzun rok)']].forEach(([k,label])=>{
      const lab=document.createElement('label');
      const cb=document.createElement('input'); cb.type='checkbox'; cb.dataset.castle=k;
      lab.append(cb,document.createTextNode(label)); host.appendChild(lab);
    });
  }
  function applyEditorFEN(fen){
    editorBoard=editorFenToBoard(fen);
    const fields=fen.split(' ');
    if(fields[1]) $('editorSide').value=fields[1];
    const castle=fields[2]||'-';
    document.querySelectorAll('[data-castle]').forEach(cb=>{
      cb.checked=castle!=='-'&&castle.toLowerCase().includes(cb.dataset.castle.toLowerCase());
    });
    renderEditorBoard();
  }
  function openEditor(){
    const modal=$('editorModal');
    // The dedicated editor owns the editor DOM. The home-page shortcut must
    // navigate there instead of dereferencing controls that do not exist.
    if(!modal){ window.location.href='/editor'; return; }
    modal.hidden=false;
    if(!$('editorFen').value) $('editorFen').value='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
    applyEditorFEN($('editorFen').value);
    renderEditorPalette(); renderEditorCastling(); enableEditorDrag();
    applyEditorFEN($('editorFen').value);
    const b=$('editorCloseBtn'); if(b) b.focus();
  }
  function scheduleEditorValidate(){
    clearTimeout(editorValidateTimer);
    editorValidateTimer=setTimeout(async()=>{
      const fen=$('editorFen').value.trim();
      const status=$('editorStatus');
      if(!fen){ status.textContent='FEN girin veya taşları yerleştirin.'; status.style.color=''; return; }
      try{
        const d=await api('/api/editor/validate-fen',{fen:fen});
        if(d.ok){
          status.textContent='Geçerli FEN · '+(d.variant||'standart');
          status.style.color='var(--good)';
          if(d.variant&&d.variant!=='standard') $('editorVariant').value=d.variant;
        }else{
          status.textContent='Geçersiz: '+(d.error||'bilinmeyen hata');
          status.style.color='var(--bad)';
        }
      }catch(e){ status.textContent='Doğrulama kullanılamıyor'; }
    },300);
  }
  function editorStart(kind){
    const fen=$('editorFen').value.trim();
    if(!fen){ toast('Önce FEN girin'); return; }
    const variant=$('editorVariant').value;
    const tc=timeControl();
    const payload={fen:fen,variant:variant,baseSeconds:tc.baseSeconds,incrementSeconds:tc.incrementSeconds,
      side:$('editorSide').value,difficulty:$('difficulty').value,createRoom:kind==='room'};
    api('/api/editor/start-from-fen',payload).then(d=>{
      if(!d.ok){ toast(d.error||'FEN ile başlatılamadı'); return; }
      $('editorModal').hidden=true;
      if(kind==='room'){
        const rs=d.room;
        seatToken=d.seatToken||null;
        saveSeatSession(d.roomId,d.seatToken||'', 'host');
        enterRoom(d.roomId,d.clientId,'?room='+encodeURIComponent(d.roomId),rs,d.seatToken||null);
      }else{
        gameId=d.gameId;
        showGame();
        if(roomPanel) roomPanel.hidden=true;
        ['reactionBar','chatPills','chatBox'].forEach(id=>{ const el=$(id); if(el) el.hidden=true; });
        APP.game.reset(); APP.review.reset();
        orientation=d.state.playerColor==='b'?'b':'w';
        applyState(d.state);
      }
    }).catch(e=>toast('FEN’den başlatılamadı'));
  }

  // -------------------------------------------------------------------------
  // Offline tactical puzzle mode
  // -------------------------------------------------------------------------
  let puzzle=null, puzzleList=[], puzzleIndex=0, puzzleSelection=null;
  const PUZZLE_KEY='satranc-puzzle-stats';
  const solvedPuzzleIds=new Set();
  let puzzleLoadGeneration=0;
  const MOTIF_TR={
    fork:'Çatal', pin:'Açmaz', skewer:'Şiş', discoveredCheck:'Ara şah',
    discoveredAttack:'Açılış saldırısı', backRankMate:'Arka sıra matı',
    smotheredMate:'Boğmaca matı', corridorMate:'Koridor matı',
    sacrificialMate:'Fedalı mat', mateInN:'Mat ağı', mateIn1:'Mat', mateIn2:'Mat',
    mateIn3:'Mat', tactic:'Taktik', hangingPiece:'Asılı taş',
    doubleAttack:'Çifte saldırı', deflection:'Saptırma', attraction:'Çekme'
  };
  function motifLabel(p){
    const key=String((p&&(p._motif||p.motif||p.theme))||'').trim();
    if(!key) return 'Taktik';
    return MOTIF_TR[key] || key.replace(/([A-Z])/g,' $1').replace(/^./,c=>c.toUpperCase());
  }
  function normalizePuzzle(raw, fallbackSource, meta){
    const p=Object.assign({},raw||{});
    const metaObj=meta||{};
    const source=String(p.source||p.badge||metaObj.source||(p.generated?'generated':(/^gp-/.test(String(p.id||''))?'generated':''))||fallbackSource||'bank');
    p._source=source==='generated'?'generated':'bank';
    p._generated=p._source==='generated';
    p._title=String(p.title||metaObj.title||'');
    p._motif=String(p.motif||metaObj.motif||p.theme||'');
    p._gameId=String(p.gameId||metaObj.gameId||'');
    p._rating=p.rating||metaObj.rating||0;
    p._solved=solvedPuzzleIds.has(String(p.id));
    return p;
  }
  function puzzleByIdentity(list){
    const seen=new Set();
    return list.filter(p=>{
      const id=String(p&&p.id||'');
      if(!id||seen.has(id)) return false;
      seen.add(id); return true;
    });
  }
  function puzzleSourceValue(){
    const el=$('puzzleSource');
    return el&&el.value?el.value:'all';
  }
  async function fetchPuzzleList(sourceOverride){
    const source=sourceOverride||puzzleSourceValue();
    const motif=(($('puzzleMotif')&&$('puzzleMotif').value)||'');
    const online=typeof navigator==='undefined'||navigator.onLine!==false;
    if(online){
      try{
        const query='/api/tactics/puzzles?source='+encodeURIComponent(source)+
          (motif?'&motif='+encodeURIComponent(motif):'');
        const d=await api(query);
        if(d&&d.ok&&Array.isArray(d.puzzles)){
          const metas=Array.isArray(d.meta)?d.meta:[];
          const list=d.puzzles.map((p,i)=>normalizePuzzle(p,source,metas[i]));
          return {source:source,puzzles:puzzleByIdentity(list)};
        }
        if(source==='generated') return {source:source,puzzles:[],error:(d&&d.error)||'Üretilmiş bulmaca yok'};
      }catch(e){}
    }
    if(source==='bank'||source==='all'){
      try{
        const r=await fetch('/puzzles.json',{cache:'no-store'});
        if(!r.ok) throw new Error('puzzle bank unavailable');
        const list=(await r.json()).map(p=>normalizePuzzle(p,'bank',null));
        return {source:'bank',puzzles:puzzleByIdentity(list)};
      }catch(e){}
    }
    return {source:source,puzzles:[],error:'Çevrimdışı: bu filtre için bulmaca yüklenemedi'};
  }
  function puzzleSourceBadge(p){
    const badge=$('puzzleSourceBadge');
    if(!badge) return;
    if(p&&p._generated){
      badge.hidden=false;
      badge.textContent='Maçtan üretildi · '+motifLabel(p)+(p._title?' · '+p._title:'');
      badge.title='Bu bulmaca oynanmış bir maçtan otomatik üretildi';
    }else{
      badge.hidden=true;
      badge.textContent='';
      badge.removeAttribute('title');
    }
  }
  function loadPuzzleStats(){
    try{ return JSON.parse(safeStorageGet(PUZZLE_KEY)||'null')||{solved:0,streak:0,best:0}; }
    catch(e){ return {solved:0,streak:0,best:0}; }
  }
  let puzzleStats=loadPuzzleStats();
  let puzzleRush=null;
  const RUSH_STRIKES=3;
  // V30-01..05: the server owns the clock, score and strikes. The local timer
  // is a display-only countdown; a hidden tab or altered client clock cannot
  // extend a run because /api/rush/state and /api/rush/finish use server time.
  function rushDuration(){
    const sel=$('rushDuration');
    const value=sel&&parseInt(sel.value,10);
    return value===300?300:180;
  }
  function renderRush(){
    const el=$('rushStats'); if(!el) return;
    el.hidden=!puzzleRush;
    if(!puzzleRush) return;
    if(puzzleRush.mode==='survival'){
      el.textContent='Sınırsız · '+puzzleRush.score+' puan · '+(RUSH_STRIKES-puzzleRush.strikes)+' ✕';
      return;
    }
    const duration=puzzleRush.duration;
    const left=Math.max(0,puzzleRush.remaining!==undefined?puzzleRush.remaining:duration-Math.floor((Date.now()-puzzleRush.started)/1000));
    el.textContent=Math.floor(left/60)+':'+String(left%60).padStart(2,'0')+' · '+puzzleRush.score+' puan · '+(RUSH_STRIKES-puzzleRush.strikes)+' ✕';
  }
  async function saveRushScore(score,sessionId){
    try{
      const key='best';
      const prev=await dbGet('puzzleRush',key);
      if(!prev||score>prev.score) await dbSet('puzzleRush',key,{id:key,score:score,sessionId:sessionId||'',at:Date.now()});
    }catch(e){}
  }
  async function syncRushState(){
    const run=puzzleRush;
    if(!run||!run.sessionId) return;
    try{
      const d=await api('/api/rush/state?sessionId='+encodeURIComponent(run.sessionId));
      if(puzzleRush!==run) return;
      if(d&&d.ok){
        run.score=d.score; run.strikes=d.strikes; run.remaining=d.remainingSec;
        if(d.status!=='active'){ applyRushVerdict(d,run); return; }
        renderRush();
      }else{ toast((d&&d.error)||'Rush durumu alınamadı'); }
    }catch(e){ if(puzzleRush===run) toast('Rush durumu alınamadı'); }
  }
  function applyRushVerdict(d,run){
    if(!d||puzzleRush!==run) return;
    run.score=d.score; run.strikes=d.strikes;
    saveRushScore(d.score,d.sessionId);
    toast('Bulmaca Yarışı tamamlandı · '+d.score+' puan');
    if(window.GSTimers) GSTimers.clear('rush'); else clearInterval(run.timer);
    puzzleRush=null; puzzle=null; renderRush();
  }
  async function endPuzzleRush(){
    const run=puzzleRush;
    if(!run||run.ending) return;
    run.ending=true;
    try{
      const d=await api('/api/rush/finish',{sessionId:run.sessionId});
      if(puzzleRush!==run) return;
      if(!d||!d.ok){ run.ending=false; toast((d&&d.error)||'Bulmaca Yarışı bitirilemedi'); return; }
      applyRushVerdict(d,run);
    }catch(e){ if(puzzleRush===run){ run.ending=false; toast('Rush bitirilemedi, tekrar deneyin'); } }
  }
  let rushStarting=false;
  async function startPuzzleRush(mode){
    if(rushStarting||puzzleRush) return;
    rushStarting=true;
    mode=mode||'rush';
    try{
      const duration=mode==='rush'?rushDuration():0;
      const d=await api('/api/rush/start',{mode:mode,durationSec:duration});
      if(!d||!d.ok||!d.sessionId){ toast((d&&d.error)||'Bulmaca Yarışı başlatılamadı'); return; }
      const run={started:Date.parse(d.startedAt)||Date.now(),score:0,strikes:0,streak:0,
        timer:'rush',sessionId:d.sessionId,duration:duration,mode:mode,eventCount:0,ending:false};
      puzzleRush=run;
      if(window.GSTimers) GSTimers.add('rush',()=>{
        if(puzzleRush!==run) return;
        if(run.mode==='rush'){
          run.remaining=Math.max(0,run.duration-Math.floor((Date.now()-run.started)/1000));
          if(Date.now()-run.started>=run.duration*1000) endPuzzleRush();
        }
        renderRush();
      },250,['play','puzzles']);
      puzzleIndex=0;
      startPuzzle(puzzleList[puzzleIndex]);
      renderRush();
      await syncRushState();
    }catch(e){ toast('Bulmaca Yarışı başlatılamadı'); }
    finally{ rushStarting=false; }
  }
  async function reportRushEvent(outcome,correct,evidence){
    const run=puzzleRush;
    if(!run||!run.sessionId||!puzzle||!evidence) return false;
    const id='ev-'+(++run.eventCount);
    try{
      const d=await api('/api/rush/event',{
        sessionId:run.sessionId,eventId:id,puzzleId:puzzle.id,
        outcome:outcome==='solved'||correct?'solved':'failed',
        fen:evidence.fen,from:evidence.from,to:evidence.to,promo:evidence.promo||''
      });
      if(puzzleRush!==run) return false;
      if(d&&d.ok){ run.score=d.score; run.strikes=d.strikes; renderRush(); return true; }
      toast((d&&d.error)||'Hamle kaydedilemedi');
    }catch(e){ if(puzzleRush===run) toast('Hamle kaydedilemedi'); }
    return false;
  }
  function renderPuzzleStats(){
    $('puzzleStats').textContent=puzzleStats.solved+' çözüldü · seri '+puzzleStats.streak;
  }
  function parseFENBoard(fen){
    const board=Array(64).fill(0);
    const rows=(fen.split(' ')[0]||'').split('/');
    for(let r=0;r<8;r++){
      const row=rows[r]||'8'; let f=0;
      for(const ch of row){
        if(ch>='1'&&ch<='8'){ f+=parseInt(ch,10); continue; }
        const map={p:-1,n:-2,b:-3,r:-4,q:-5,k:-6,P:1,N:2,B:3,R:4,Q:5,K:6};
        if(f<8) board[(7-r)*8+f]=map[ch]||0;
        f++;
      }
    }
    return board;
  }
  function setPuzzleState(fen){
    const turn=(fen.split(' ')[1]||'w');
    state={fen:fen,board:parseFENBoard(fen),turn:turn,playerColor:turn,status:'playing',
      moves:[],legalMoves:[],lastMove:null,inCheck:false,status:'playing',
      material:{advantage:0,capturedWhite:[],capturedBlack:[]},
      evaluation:{centipawns:0,mate:0,depth:0,pending:false},clocks:{white:0,black:0,unlimited:true,active:turn,running:false}};
    puzzleSelection=null; clearAnnotations();
    renderBoard(); renderCaptured(); renderEval();
  }
  function showPuzzleUI(on){
    const pp=$('puzzlePrompt'); if(pp) pp.hidden=!on;
    const pb=$('puzzleBar'); if(pb) pb.hidden=!on;
    const rb=$('reviewBar');
    const ng=$('newGameBtn');
    if(on){
      if(rb) rb.hidden=true;
      const oc=$('onlineControls')||$('inGameControls');
      if(oc) oc.hidden=true;
      if(ng&&ng.parentElement) ng.parentElement.hidden=true;
      const ct=$('clockTop'); if(ct) ct.textContent='∞';
      const cb=$('clockBottom'); if(cb) cb.textContent='∞';
    }else{
      if(rb) rb.hidden=false;
      if(ng&&ng.parentElement) ng.parentElement.hidden=false;
    }
  }
  function startPuzzle(p){
    if(!p) return;
    mode='puzzle'; puzzle={id:p.id,fen:p.fen,theme:p._motif||p.theme,rating:p.rating,solution:p.solution,states:p.states,currentFen:p.fen,solved:!!p._solved,source:p._source||'bank',title:p._title||'',motif:p._motif||p.theme||''};
    APP.game.reset(); APP.review.reset();
    showGame(); if(roomPanel) roomPanel.hidden=true;
    showPuzzleUI(true);
    setPuzzleState(p.fen);
    const label=motifLabel(p)+(p._rating?' · '+p._rating:'');
    $('puzzlePromptText').textContent=(p._generated?'Maçtan üretildi · ':'')+label+' · En iyi hamleyi bul · Sıra sizde';
    puzzleSourceBadge(p);
    renderPuzzleStats();
  }
  function handlePuzzleTap(sq){
    if(!puzzle||puzzle.solved) return;
    const pc=state.board[idxOf(sq)];
    const mine=state.turn==='w'?pc>0:pc<0;
    if(puzzleSelection===null){
      if(!mine) return;
      puzzleSelection=sq; renderBoard(); return;
    }
    if(sq===puzzleSelection){ puzzleSelection=null; renderBoard(); return; }
    const target=state.board[idxOf(sq)];
    const own=state.turn==='w'?target>0:target<0;
    if(own){ puzzleSelection=sq; renderBoard(); return; }
    const from=puzzleSelection; puzzleSelection=null;
    submitPuzzleMove(from,sq);
  }
  function applyPuzzleBoardMove(from,to){
    simulatePremove(state.board,{from:from,to:to,promotion:'q'},state.turn);
  }
  async function submitPuzzleMove(from,to){
    if(!puzzle) return;
    const evidence={fen:puzzle.currentFen,from:from,to:to,promo:''};
    const moving=state.board[idxOf(from)]||0, destinationRank=parseInt(to[1],10);
    if(Math.abs(moving)===1&&(destinationRank===1||destinationRank===8)) evidence.promo='q';
    try{
      const d=await api('/api/puzzle/move',{id:puzzle.id,fen:evidence.fen,from:evidence.from,to:evidence.to,promo:evidence.promo});
      if(!d.ok){ toast(d.error||'Bulmaca hatası'); return; }
      if(!d.correct){
        if(puzzleRush){
          await reportRushEvent('failed',false,evidence);
          if(puzzleRush&&puzzleRush.strikes>=RUSH_STRIKES){ await endPuzzleRush(); return; }
        }
        toast('Yanlış hamle, tekrar dene'); renderBoard(); return;
      }
      puzzle.currentFen=d.nextFen;
      setPuzzleState(d.nextFen);
      if(d.solved){
        puzzle.solved=true;
        solvedPuzzleIds.add(String(puzzle.id));
        puzzleList.forEach(item=>{ if(String(item.id)===String(puzzle.id)) item._solved=true; });
        if(!puzzle._counted){
          puzzle._counted=true;
          puzzleStats.solved++; puzzleStats.streak++;
          puzzleStats.best=Math.max(puzzleStats.best,puzzleStats.streak);
          safeStorageSet(PUZZLE_KEY,JSON.stringify(puzzleStats));
        }
        if(puzzleRush) await reportRushEvent('solved',true,evidence);
        $('puzzlePromptText').textContent='Bulmaca çözüldü! · '+motifLabel(puzzle);
        renderPuzzleStats(); toast('Bulmaca çözüldü!');
      }else if(d.autoMove&&d.autoFen){
        puzzle.currentFen=d.autoFen;
        setPuzzleState(d.autoFen);
        $('puzzlePromptText').textContent='Rakip hamlesini yaptı · Sıra sizde';
      }
      renderBoard();
    }catch(e){ toast('Bulmaca isteği başarısız'); }
  }
  async function puzzleHint(){
    try{
      const d=await api('/api/puzzle/hint',{id:puzzle.id,fen:puzzle.currentFen});
      if(d.ok&&d.hintFrom){
        APP.annotations.squares=[{sq:d.hintFrom,color:'#ffe066'}];
        renderAnnotations();
        toast(d.hintTo?('İpucu: '+d.hintFrom+' → '+d.hintTo):('İpucu: '+d.hintFrom+' karesindeki taşı oynayın'));
      }
    }catch(e){}
  }
  function nextPuzzle(){
    if(!puzzleList.length) return;
    const size=puzzleList.length;
    let next=puzzleIndex;
    for(let step=1;step<=size;step++){
      const index=(puzzleIndex+step)%size;
      if(!puzzleList[index]._solved){ next=index; break; }
      if(step===size) next=index;
    }
    puzzleIndex=next;
    startPuzzle(puzzleList[puzzleIndex]);
  }
  async function loadPuzzleSet(sourceOverride){
    const generation=++puzzleLoadGeneration;
    const result=await fetchPuzzleList(sourceOverride);
    if(generation!==puzzleLoadGeneration) return result;
    puzzleList=result.puzzles||[];
    puzzleList.forEach(p=>{ p._solved=solvedPuzzleIds.has(String(p.id)); });
    puzzleIndex=0;
    while(puzzleIndex<puzzleList.length&&puzzleList[puzzleIndex]._solved) puzzleIndex++;
    if(puzzleIndex>=puzzleList.length) puzzleIndex=0;
    return result;
  }
  async function reloadPuzzlesForFilter(){
    const result=await loadPuzzleSet();
    const prompt=$('puzzlePromptText');
    if(!puzzleList.length){
      showPuzzleUI(false);
      if(prompt) prompt.textContent=result.error||'Bu filtre için bulmaca yok';
      const badge=$('puzzleSourceBadge');
      if(badge){ badge.hidden=false; badge.textContent=result.error||'Bu filtre için bulmaca yok'; }
      return;
    }
    startPuzzle(puzzleList[puzzleIndex]);
    toast(result.source==='generated'?'Üretilmiş bulmacalar yüklendi':(puzzleList.length+' bulmaca yüklendi'));
  }

  async function refreshLobby(){
    if(!config.registered){ const host=$('lobbyList'); if(host) host.textContent='Herkese açık masaları görmek için giriş yapın'; return; }
    try{
      const d=await api('/api/rooms');
      const host=$('lobbyList');
      if(!d.ok||!d.rooms){ host.textContent=d.error||'Lobby unavailable'; return; }
      if(!d.rooms.length){ host.textContent='Henüz açık masa yok'; return; }
      host.innerHTML='';
      d.rooms.forEach(room=>{
        const row=document.createElement('div');
        row.className='hrow';
        row.style.gridTemplateColumns='1fr auto auto';
        const info=document.createElement('span');
        info.textContent=room.id+' · '+room.baseSeconds+'+'+room.incrementSeconds+' · '+room.status+' · '+room.moveCount+' plies';
        const join=document.createElement('button');
        join.className='secondary small'; join.textContent='Join';
        join.onclick=()=>autoJoinRoom(room.id);
        const watch=document.createElement('button');
        watch.className='secondary small'; watch.textContent='Watch';
        watch.onclick=()=>guardedButton(watch,()=>watchRoom(room.id));
        row.append(info,join,watch); host.appendChild(row);
      });
    }catch(e){ $('lobbyList').textContent='Lobby unavailable'; }
  }
  async function watchRoom(id){
    const d=await api('/api/rooms/'+encodeURIComponent(id)+'/spectate',{});
    if(!d.ok||d.error){ toast(d.error||'Masa izlenemedi'); return; }
    spectatorId=d.spectatorId;
    enterRoom(d.roomId,null,'?room='+encodeURIComponent(d.roomId),d.state,null,spectatorId,true);
    toast('İzleniyor: '+d.roomId);
  }
  async function createRoom(){
    const d=await api('/api/room/create',Object.assign({side:$('onlineSide').value,
      isPublic:$('publicRoom').checked,bestOf:parseInt($('roomBestOf').value,10)||1,
      variant:($('variant')&&$('variant').value)||'standard'},timeControl()));
    if(!d.ok||d.error){ toast(d.error||'Masa oluşturulamadı'); return; }
    seatToken=d.seatToken||null;
    saveSeatSession(d.roomId,seatToken,'host');
    enterRoom(d.roomId,d.clientId,d.inviteUrl,d.state,seatToken);
    history.replaceState(null,'','?room='+encodeURIComponent(d.roomId));
    toast('Masa oluşturuldu — davet bağlantısını paylaşın');
  }

  async function autoJoinRoom(id){
    const sess=loadSeatSession();
    let d=null, lastError='';
    if(sess&&sess.roomId===id&&sess.seatToken){
      d=await api('/api/room/reclaim',{roomId:id,clientId:sess.seatToken});
      if(!d.ok||d.error){ lastError=d.error||''; d=null; }
    }
    if(!d){
      const saved=safeStorageGet('satranc-room-'+id)||'';
      d=await api('/api/room/join',{roomId:id,clientId:saved});
    }
    if(!d.ok||d.error){
      const msg=d.error||lastError||'Masaya katılınamadı';
      if(isExpiredError(msg)) showExpiredRoom(); else toast(msg);
      return;
    }
    seatToken=d.seatToken||null;
    saveSeatSession(d.roomId,seatToken,d.state.yourSeat);
    enterRoom(d.roomId,d.clientId,'?room='+encodeURIComponent(d.roomId),d.state,seatToken);
    if(d.state.yourSeat==='host'&&sess&&sess.roomId===id) toast('Koltuğunuza yeniden bağlanıldı');
    else if(d.state.guestJoined&&d.state.yourSeat==='guest') toast('Masaya katıldınız!');
  }

  function enterRoom(id,cid,invite,rs,token,specId,spectating){
    mode='online'; roomId=id; clientId=cid; lastAppliedVersion=0; lastEventSeq=0;
    spectatorId=specId||null;
    if(token) seatToken=token;
    if(!spectatorId) safeStorageSet('satranc-room-'+id,cid);
    if(seatToken) saveSeatSession(id,seatToken,rs?rs.yourSeat:'host');
    $('inviteUrl').value=location.origin+'/?room='+encodeURIComponent(id);
    showGame(); roomPanel.hidden=!!spectatorId;
    showPuzzleUI(false); puzzle=null;
    setDock(false);
    $('resignBtn').hidden=!!spectatorId; $('drawBtn').hidden=!!spectatorId; $('leaveTableBtn').hidden=!!spectatorId;
    $('reactionBar').hidden=!!spectatorId; $('chatPills').hidden=false; $('chatBox').hidden=false;
    $('chatLog').innerHTML='';
    if(spectatorId){ statusPill.textContent='Spectating · '+id; }
    APP.game.reset(); APP.review.reset();
    if(blindfold) blindfold.reset();
    lastDrawOffer=''; bannerShownForRoom=null;
    if(rs){ seat=rs.yourSeat; orientation=rs.yourColor==='b'?'b':'w'; }
    connectTransport();
    if(rs) handleRoomState(rs,null);
    if(window.GSTimers) GSTimers.clear('ping');
    if(window.GSTimers) GSTimers.add('ping',()=>{ if(mode==='online'&&!spectatorId) roomPost('ping').catch(()=>{}); },CONFIG.timers.ping,['play'],()=>mode==='online'&&!!roomId);
  }

  function leaveRoom(){
    if(window.GSTimers) GSTimers.clear('ping');
    notifyLeave();
    APP.transport.reset();
    APP.session.reset();
    $('connPill').hidden=true;
    $('friendBanner').hidden=true;
    $('berserkBtn').hidden=true; $('seriesBadge').hidden=true;
    $('reactionBar').hidden=true; $('chatPills').hidden=true;
    drawModal.hidden=true;
    if(location.search) history.replaceState(null,'',location.pathname);
  }

  // Aborting a game asks the authoritative backend to freeze its clocks and
  // then returns exclusively to the main menu.
  async function returnToMenu(){
    const wasOnline=mode==='online', oldGameId=gameId;
    if(wasOnline&&roomId){
      try{ await roomPost('action',{action:'abort'}); }catch(e){}
    }else if(oldGameId){
      try{ await api('/api/abort',{gameId:oldGameId}); }catch(e){}
    }
    leaveRoom();
    clearSeatSession();
    seatToken=null;
    viewState=null; reviewSnapshots=[]; reviewIndex=-1;
    gameId=null;
    state=null;
    if(blindfold) blindfold.reset();
    roomPanel.hidden=true;
    showPuzzleUI(false); puzzle=null;
    $('arenaBackBtn').hidden=true;
    setDock(false);
    $('outcomeText').textContent='Beyazın hamlesi';
    $('outcomeStrip').classList.remove('finished','draw');
    promoModal.hidden=true;
    drawModal.hidden=true;
    lastStatus='playing'; lastSoundMoves=0;
    showMenu();
  }

  // -------------------------------------------------------------------------
  // Buttons / timers
  // -------------------------------------------------------------------------
  on('timeControl', 'change',()=>{
    $('customTimeRow').hidden=$('timeControl').value!=='custom';
  });
  on('startBtn', 'click',()=>guardedButton($('startBtn'),()=>startGame(false)));
  on('puzzleBtn', 'click',async()=>{
    try{
      const result=await loadPuzzleSet('all');
      if(!puzzleList.length){ toast(result.error||'Bulmacalar çevrimdışı kullanılamıyor'); return; }
      startPuzzle(puzzleList[puzzleIndex]);
    }catch(e){ toast('Bulmacalar çevrimdışı kullanılamıyor'); }
  });
  on('puzzleRushBtn', 'click',()=>guardedButton($('puzzleRushBtn'),async()=>{
    if(!puzzleList.length){ const result=await loadPuzzleSet('all'); if(!puzzleList.length){ toast(result.error||'Bulmacalar çevrimdışı kullanılamıyor'); return; } }
    await startPuzzleRush('rush');
  }));
  on('puzzleSurvivalBtn', 'click',()=>guardedButton($('puzzleSurvivalBtn'),async()=>{
    if(!puzzleList.length){ const result=await loadPuzzleSet('all'); if(!puzzleList.length){ toast(result.error||'Bulmacalar çevrimdışı kullanılamıyor'); return; } }
    await startPuzzleRush('survival');
  }));
  on('arenaCreateBtn', 'click',createArena);
  on('arenaJoinBtn', 'click',()=>joinArena());
  on('arenaLeaveBtn', 'click',leaveArena);
  async function tournamentHostAction(action,target){
    if(!arenaId) return;
    const d=await api('/api/tournaments/'+encodeURIComponent(arenaId)+'/'+action,{
      action:action,target:target||'',hostKey:arenaHostKey
    });
    if(!d.ok||d.error){ toast(d.error||'İşlem başarısız'); return; }
    if(d.state) renderArenaState(d.state);
    toast('Turnuva güncellendi');
  }
  on('tournamentStartBtn', 'click',()=>tournamentHostAction('start'));
  on('tournamentEndBtn', 'click',()=>tournamentHostAction('end'));
  on('arenaKickBtn', 'click',()=>tournamentHostAction('kick',$('arenaKickPlayer').value));
  on('tournamentSettingsBtn', 'click',async()=>{
    if(!arenaId) return;
    const tc=timeControl();
    const d=await api('/api/tournaments/'+encodeURIComponent(arenaId)+'/settings',{
      format:$('tournamentFormat').value,password:$('tournamentPassword').value.trim(),
      allowBerserk:$('tournamentBerserk').checked,baseSeconds:tc.baseSeconds,
      incSeconds:tc.incrementSeconds,variant:$('arenaVariant').value,
      hostKey:arenaHostKey,playerId:arenaPlayerId()
    });
    if(!d.ok||d.error){ toast(d.error||'Ayarlar kaydedilemedi'); return; }
    if(d.state) renderArenaState(d.state);
    toast('Ayarlar kaydedildi');
  });
  async function backToArena(){
    if(!arenaId){ returnToMenu(); return; }
    if(mode==='online'&&roomId){
      try{ await roomPost('action',{action:'leave'}); }catch(e){}
    }
    APP.transport.reset(); APP.session.reset();
    clearSeatSession(); seatToken=null;
    if(directStream){ directStream.close(); directStream=null; }
    if(transport){ transport.close(); }
    mode='arena'; roomId=null; clientId=null;
    $('connPill').hidden=true; $('friendBanner').hidden=true;
    $('arenaBackBtn').hidden=true;
    state=null; viewState=null; reviewSnapshots=[]; reviewIndex=-1;
    showMenu();
    try{
      const d=await api('/api/arena/state?id='+encodeURIComponent(arenaId));
      if(d&&d.ok&&d.state) renderArenaState(d.state);
    }catch(e){}
    connectArenaStream(arenaId);
    const ap=$('arenaPanel'); if(ap) ap.hidden=false;
  }
  on('arenaBackBtn', 'click',backToArena);
  on('editorBtn', 'click',openEditor);
  on('editorCloseBtn', 'click',()=>{ closeModalEl($('editorModal')); });
  on('editorFen', 'input',()=>{
    applyEditorFEN($('editorFen').value);
    scheduleEditorValidate();
  });
  on('editorClearBtn', 'click',()=>{
    editorBoard=Array(64).fill('');
    $('editorFen').value=editorBoardToFen();
    renderEditorBoard(); scheduleEditorValidate();
  });
  on('editorStartBtn', 'click',()=>{
    $('editorFen').value='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
    applyEditorFEN($('editorFen').value);
    renderEditorCastling();
    $('editorFen').value=editorBoardToFen();
    scheduleEditorValidate();
  });
  on('editorPlayBtn', 'click',()=>editorStart('ai'));
  on('editorRoomBtn', 'click',()=>editorStart('room'));
  on('editorSide', 'change',()=>{
    $('editorFen').value=editorBoardToFen(); scheduleEditorValidate();
  });
  on('puzzleHintBtn', 'click',puzzleHint);
  on('puzzleRetryBtn', 'click',()=>{ if(puzzle) startPuzzle(puzzle); });
  on('puzzleNextBtn', 'click',nextPuzzle);
  let puzzleFilterBusy=false;
  async function onPuzzleFilterChange(){
    if(puzzleFilterBusy) return;
    puzzleFilterBusy=true;
    try{ await reloadPuzzlesForFilter(); }
    finally{ puzzleFilterBusy=false; }
  }
  on('puzzleSource','change',onPuzzleFilterChange);
  on('puzzleMotif','change',onPuzzleFilterChange);
  on('puzzleRandomBtn', 'click',async()=>{
    try{
      const d=await api('/api/puzzles/random');
      if(!d.ok||!d.puzzle){ toast('Bulmaca yüklenemedi'); return; }
      const p=d.puzzle;
      puzzleList=[p]; puzzleIndex=0;
      startPuzzle(p);
      toast('Rastgele bulmaca hazır · Sıra sizde');
    }catch(e){ toast('Bulmaca yüklenemedi'); }
  });
  on('fenBtn', 'click',()=>{
    const fen=$('fenInput').value.trim();
    if(!fen){ toast('Önce FEN girin'); return; }
    startGame(false,fen);
  });
  on('createRoomBtn', 'click',createRoom);
  on('lobbyRefreshBtn', 'click',refreshLobby);
  on('startMatchBtn', 'click',async()=>{
    const btn=$('startMatchBtn');
    btn.disabled=true; btn.setAttribute('aria-busy','true');
    roomPanel.hidden=true; // collapse the invite card immediately so the board fits
    try{
      const d=await roomPost('start');
      if(d&&d.error){
        toast(d.error);
        roomPanel.hidden=false;
        return;
      }
      if(d&&d.state) handleRoomState(d.state,'match_started');
      btn.hidden=true;
    }catch(e){
      // A rejected fetch used to leave the panel hidden and the only start
      // control disabled forever. Restore both so the host can retry.
      toast(e&&e.message?e.message:'Maç başlatılamadı');
      roomPanel.hidden=false;
    }finally{
      btn.disabled=false; btn.removeAttribute('aria-busy');
    }
  });
  on('leaveRoomBtn', 'click',returnToMenu);
  on('resignBtn', 'click',async()=>{
    if(mode==='ai'){
      if(!gameId||!state||state.status!=='playing'){ toast('Aktif oyun yok'); return; }
      if(!confirm('Bu oyunu terk etmek istiyor musunuz?')) return;
      freezeClocks();
      try{
        const d=await api('/api/game/'+encodeURIComponent(gameId)+'/resign',{});
        if(d&&d.ok&&d.state){ applyState(d.state); return; }
        toast((d&&d.error)||'Oyun terk edilemedi');
      }catch(e){ toast('Oyun terk edilemedi'); }
      return;
    }
    if(mode!=='online') return;
    if(!confirm('Bu oyundan çekilmek istiyor musunuz?')) return;
    freezeClocks();
    await roomAction('resign');
  });
  on('drawBtn', 'click',async()=>{
    if(mode==='ai'){
      if(!gameId||!state||state.status!=='playing'){ toast('Aktif oyun yok'); return; }
      try{
        const d=await api('/api/game/'+encodeURIComponent(gameId)+'/draw',{});
        if(d&&d.ok&&d.accepted&&d.state){ applyState(d.state); toast('Yapay zekâ beraberliği kabul etti'); return; }
        if(d&&d.ok){ toast(d.messageTr||'Yapay zekâ beraberliği kabul etmedi'); return; }
        toast((d&&d.error)||'Beraberlik teklifi gönderilemedi');
      }catch(e){ toast('Beraberlik teklifi gönderilemedi'); }
      return;
    }
    if(mode==='online') roomAction('offerDraw');
  });
  on('acceptDrawBtn', 'click',()=>{ closeModalEl(drawModal); freezeClocks(); roomAction('acceptDraw'); });
  on('declineDrawBtn', 'click',()=>{ closeModalEl(drawModal); roomAction('declineDraw'); });

  on('newGameBtn', 'click',returnToMenu);
  on('newGamePostBtn', 'click',returnToMenu);
  // V40-35..39: the server owns the rematch state machine. The UI offers,
  // accepts or declines through explicit endpoints and shows the nonce-bound
  // status; automatic color reversal happens on the server.
  async function rematchRequest(path,extra){
    try{
      const d=await api(path,Object.assign({roomId:roomId,clientId:seatToken||clientId,sessionToken:''},extra||{}));
      const status=$('rematchStatus');
      if(status) status.textContent=d&&d.ok?('Rövanş: '+((d.offer&&d.offer.status)||'gönderildi')):(d&&d.error||'İşlem başarısız');
      return d;
    }catch(e){ const status=$('rematchStatus'); if(status) status.textContent='Sunucuya ulaşılamadı'; return null; }
  }
  on('rematchBtn', 'click',async()=>{
    if(mode==='online'){
      const d=await rematchRequest('/api/rematch/offer');
      if(d&&d.ok){
        const accept=$('rematchAcceptBtn'), decline=$('rematchDeclineBtn');
        if(accept) accept.hidden=false; if(decline) decline.hidden=false;
      }
    }else{
      await startGame(true);
    }
  });
  on('rematchAcceptBtn','click',async()=>{
    const offer=window.GSRematchOffer;
    const d=await rematchRequest('/api/rematch/accept',{nonce:offer&&offer.nonce||''});
    if(d&&d.ok){ if(blindfold) blindfold.reset(); exitReview(); setDock(false); refreshRematchState(); }
  });
  on('rematchDeclineBtn','click',async()=>{
    await rematchRequest('/api/rematch/decline');
    refreshRematchState();
  });
  async function refreshRematchState(){
    if(!roomId||mode!=='online') return;
    try{
      const credential=seatToken||clientId;
      const d=await api('/api/rematch/state?roomId='+encodeURIComponent(roomId)+'&clientId='+encodeURIComponent(credential));
      window.GSRematchOffer=d&&d.offer||null;
      const badge=$('seriesBadge');
      if(badge&&d.series){ badge.hidden=false; badge.textContent='Seri '+d.series.winsHost+'-'+d.series.winsGuest+'-'+d.series.draws; }
      const accept=$('rematchAcceptBtn'), decline=$('rematchDeclineBtn');
      const canAccept=!!d.canAccept;
      if(accept) accept.hidden=!canAccept; if(decline) decline.hidden=!canAccept;
    }catch(e){ const status=$('rematchStatus'); if(status) status.textContent='Rövanş durumu alınamadı'; }
  }
  window.GSRematchState=refreshRematchState;
  function flipBoard(){ orientation=orientation==='w'?'b':'w'; renderBoard(); renderEval(); renderCaptured(); setClockColorText(); updateClocks(); }
  on('flipBtn', 'click',flipBoard);
  on('arrowModeBtn', 'click',()=>{
    APP.annotations.arrowMode=!APP.annotations.arrowMode;
    $('arrowModeBtn').textContent='Arrows: '+(APP.annotations.arrowMode?'On':'Off');
    $('arrowModeBtn').setAttribute('aria-pressed',APP.annotations.arrowMode?'true':'false');
    selected=null; renderBoard();
  });
  on('flipPostBtn', 'click',flipBoard);
  on('copyPgn', 'click',()=>{ if(window.GSSharing) window.GSSharing.copyPGN(); else copyPGN(); });
  on('copyPgnPostBtn', 'click',copyPGN);
  on('downloadPgnBtn', 'click',()=>{ if(window.GSSharing) window.GSSharing.downloadPGN(); });


  // Review, PGN, reactions and session controls.
  function reviewable(){ return state&&state.status!=='playing'&&reviewSnapshots.length>1; }
  on('reviewFirst', 'click',()=>{ if(reviewable()) setReviewIndex(0); });
  on('reviewPrev', 'click',()=>{ if(reviewable()) setReviewIndex(reviewIndex<0?reviewSnapshots.length-2:reviewIndex-1); });
  on('reviewNext', 'click',()=>{ if(reviewable()) setReviewIndex(reviewIndex<0?reviewSnapshots.length-1:reviewIndex+1); });
  on('analyzePostBtn', 'click',openAnalysisFromGame);

  function setActiveNav(key){
    document.querySelectorAll('.nav-item').forEach(b=>{
      const route=b.getAttribute('href');
      const match=key?(b.dataset.nav===key||route===(key==='play'?'/':'/'+key)):(route===location.pathname);
      b.classList.toggle('active',!!match);
      if(match) b.setAttribute('aria-current','page'); else b.removeAttribute('aria-current');
    });
  }
  function closeMobileNav(restoreFocus){
    const m=$('mobileNav'); if(!m) return;
    m.hidden=true;
    const backdrop=$('mobileNavBackdrop'); if(backdrop) backdrop.hidden=true;
    document.body.classList.remove('nav-open');
    const b=$('mobileMenuBtn');
    if(b){ b.setAttribute('aria-expanded','false'); if(restoreFocus&&b.offsetParent) b.focus(); }
  }
  function openMobileNav(){
    const m=$('mobileNav'),b=$('mobileMenuBtn'); if(!m||!b) return;
    m.hidden=false;
    const backdrop=$('mobileNavBackdrop'); if(backdrop) backdrop.hidden=false;
    document.body.classList.add('nav-open'); b.setAttribute('aria-expanded','true');
    const active=m.querySelector('[aria-current="page"]')||m.querySelector('.nav-item');
    if(active) active.focus({preventScroll:true});
  }
  function navigateTo(key){
    closeMobileNav(false);
    setActiveNav(key);
  }
  document.querySelectorAll('.nav-item').forEach(link=>{
    link.addEventListener('click',()=>{ closeMobileNav(false); });
  });
  if($('mobileMenuBtn')) on('mobileMenuBtn', 'click',e=>{
    e.stopPropagation();
    const m=$('mobileNav'); if(!m) return;
    if(m.hidden) openMobileNav(); else closeMobileNav(true);
  });
  on('mobileNavBackdrop','click',()=>closeMobileNav(true));
  document.addEventListener('click',e=>{
    const m=$('mobileNav'); if(!m||m.hidden) return;
    if(!m.contains(e.target)&&e.target!==$('mobileMenuBtn')&&!$('mobileMenuBtn').contains(e.target)) closeMobileNav(false);
  });
  document.addEventListener('keydown',e=>{
    const m=$('mobileNav');
    if(e.key==='Escape'&&m&&!m.hidden){ e.preventDefault(); e.stopPropagation(); closeMobileNav(true); }
  });
  window.addEventListener('resize',()=>{ if(innerWidth>=768) closeMobileNav(false); });
  window.addEventListener('pagehide',()=>closeMobileNav(false));
  on('reviewLast', 'click',()=>{ if(reviewable()) setReviewIndex(reviewSnapshots.length-1); });
  on('reviewToggle', 'click',()=>{ if(viewState) exitReview(); else if(reviewable()) setReviewIndex(reviewSnapshots.length-1); });
  on('copyPgnBtn', 'click',copyPGN);

  on('leaveTableBtn', 'click',()=>{ clearSeatSession(); returnToMenu(); });
  document.querySelectorAll('[data-emoji]').forEach(b=>b.addEventListener('click',()=>sendReaction(b.getAttribute('data-emoji'))));
  document.querySelectorAll('[data-chat]').forEach(b=>b.addEventListener('click',()=>{
    const v=b.getAttribute('data-chat')||'';
    guardedButton($('chatSendBtn'),()=>/^[\p{Emoji_Presentation}\p{Extended_Pictographic}]+$/u.test(v)
      ? sendChat('',v) : sendChat(v,''));
  }));
  on('chatSendBtn', 'click',()=>{
    const el=$('chatInput'); const text=el.value.trim();
    if(!text) return;
    // Keep the draft until the server accepts it (including rate-limit and
    // network failures). Never erase text typed while the request was away.
    guardedButton($('chatSendBtn'),async()=>{
      if(await sendChat(text,'')&&el.value.trim()===text) el.value='';
    });
  });
  on('chatInput', 'keydown',e=>{
    if(e.key==='Enter'){ e.preventDefault(); $('chatSendBtn').click(); }
  });
  on('berserkBtn', 'click',async()=>{
    if(!roomId) return;
    if(!confirm('Berserk: kalan süre yarıya iner, artış sıfırlanır. Galibiyette +1 puan kazanırsın. Onaylıyor musun?')) return;
    const d=await api('/api/games/'+encodeURIComponent(roomId)+'/berserk',
      {roomId:roomId,clientId:seatToken||clientId});
    if(!d.ok||d.error){ toast(d.error||'Berserk kullanılamadı'); return; }
    $('berserkBtn').hidden=true;
    toast('Berserk aktif · +1 puan galibiyet primi');
    refreshState();
  });
  on('giftTimeBtn', 'click',async()=>{
    if(!roomId) return;
    const d=await api('/api/rooms/'+encodeURIComponent(roomId)+'/gift-time',
      {clientId:seatToken||clientId});
    if(d&&d.error) toast(d.error);
    else{ toast('Rakibe +15 saniye verildi'); refreshState(); }
  });

  // Appearance modal & controls (opening it never touches game clocks).
  on('themeBtn', 'click',openThemeModal);
  on('themeCloseBtn', 'click',closeThemeModal);
  on('themeModal', 'click',e=>{ if(e.target===$('themeModal')) closeThemeModal(); });
  function isTypingTarget(el){
    return !!(el&&el.closest&&el.closest('input,textarea,select,[contenteditable="true"]'));
  }
  function trapModalFocus(e,modal){
    if(e.key!=='Tab'||!modal||modal.hidden) return;
    if(modal.id==='themeModal'&&PAGE==='settings') return;
    if(modal.id==='editorModal'&&PAGE==='editor') return;
    const focusables=Array.from(modal.querySelectorAll('button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])'))
      .filter(el=>el.getClientRects&&el.getClientRects().length>0);
    if(!focusables.length) return;
    const first=focusables[0], last=focusables[focusables.length-1];
    if(!modal.contains(document.activeElement)){ e.preventDefault(); (e.shiftKey?last:first).focus(); return; }
    if(e.shiftKey&&document.activeElement===first){ e.preventDefault(); last.focus(); }
    else if(!e.shiftKey&&document.activeElement===last){ e.preventDefault(); first.focus(); }
  }
  ['editorModal','themeModal','promoModal','drawModal'].forEach(id=>{
    const modal=$(id)||document.getElementById(id);
    if(modal) modal.addEventListener('keydown',e=>trapModalFocus(e,modal));
  });
  document.addEventListener('keydown',e=>{
    if(e.ctrlKey||e.metaKey||e.altKey) return;
    const key=e.key;
    const tm=$('themeModal'), em=$('editorModal');
    const modalOpen=!!(tm&&!tm.hidden&&PAGE!=='settings')||!!(em&&!em.hidden&&PAGE!=='editor')||
      !!(promoModal&&!promoModal.hidden)||!!(drawModal&&!drawModal.hidden);
    if(key==='Tab'&&modalOpen){
      const openModal=(promoModal&&!promoModal.hidden)?promoModal:(drawModal&&!drawModal.hidden)?drawModal:(em&&!em.hidden&&PAGE!=='editor')?em:(tm&&!tm.hidden&&PAGE!=='settings')?tm:null;
      if(openModal) trapModalFocus(e,openModal);
      return;
    }
    if(key==='Escape'){
      if(tm&&!tm.hidden&&PAGE!=='settings'){ closeThemeModal(); return; }
      if(em&&!em.hidden&&PAGE!=='editor'){ closeModalEl(em); return; }
      if(promoModal&&!promoModal.hidden){ closePromo(); return; }
      if(drawModal&&!drawModal.hidden){ closeModalEl(drawModal); return; }
      if(premoveQueue.length||premoveFrom){ clearPremoveQueue(); toast('Ön hamle iptal edildi'); }
      if(APP.annotations.arrows.length||APP.annotations.squares.length) clearAnnotations();
      return;
    }
    if(modalOpen) return;
    if(isTypingTarget(e.target)) return;
    if(key==='ArrowLeft'||key==='ArrowRight'||key==='Home'||key==='End'){
      if(!state||state.status==='playing'||!reviewSnapshots.length) return;
      e.preventDefault();
      if(key==='Home') setReviewIndex(0);
      else if(key==='End') setReviewIndex(reviewSnapshots.length-1);
      else if(key==='ArrowLeft') setReviewIndex(reviewIndex<0?reviewSnapshots.length-2:reviewIndex-1);
      else setReviewIndex(reviewIndex<0?reviewSnapshots.length-1:reviewIndex+1);
      return;
    }
    if(key==='f'||key==='F'){
      if(!gameView||gameView.hidden||!state) return;
      e.preventDefault(); flipBoard(); return;
    }
    if(key==='m'||key==='M'){
      e.preventDefault();
      appearance.muted=!appearance.muted;
      scheduleSave(); applyTheme();
      toast(appearance.muted?'Ses kapatıldı':'Ses açık');
    }
  });

  on('boardLight', 'input',()=>{ appearance.boardLight=$('boardLight').value; appearance.boardPreset='custom'; scheduleSave(); applyTheme(); });
  on('boardDark', 'input',()=>{ appearance.boardDark=$('boardDark').value; appearance.boardPreset='custom'; scheduleSave(); applyTheme(); });
  const boardTextureZone=$('boardTextureZone');
  if(boardTextureZone) makeDropZone(boardTextureZone,ALLOWED.image.extensions,async file=>{
    const old=appearance.boardTexture;
    const key=await storeAsset(file,'image');
    if(!key) return;
    if(old) await removeAsset(old);
    appearance.boardTexture=key; scheduleSave(); applyTheme();
  });
  on('muteSound', 'change',()=>{ appearance.muted=$('muteSound').checked; lastLowSecond=-1; syncAudioGain(); scheduleSave(); applyTheme(); syncSoundToggle(); });
  on('masterVolume','input',()=>{
    appearance.masterVolume=Math.max(0,Math.min(100,parseInt($('masterVolume').value,10)||0));
    const out=$('masterVolumeValue'); if(out) out.textContent=appearance.masterVolume+'%';
    syncAudioGain(); scheduleSave();
  });
  function syncSoundToggle(){
    const b=$('soundToggleBtn'); if(!b) return;
    const supported=!!(window.AudioContext||window.webkitAudioContext);
    b.textContent=!supported?'Ses: Desteklenmiyor':(appearance.muted?'Ses: Kapalı':'Ses: Açık');
    b.title=!supported?'Bu tarayıcı Web Audio desteklemiyor':'Sesi aç/kapat';
    b.setAttribute('aria-pressed',String(supported&&!appearance.muted));
  }
  if($('soundToggleBtn')) on('soundToggleBtn', 'click',()=>{
    appearance.muted=!appearance.muted;
    const el_muteSound=$('muteSound'); if(el_muteSound) el_muteSound.checked=!!appearance.muted;
    syncSoundToggle(); syncAudioGain(); scheduleSave();
    if(!appearance.muted) sound('start');
    toast(appearance.muted?'Ses kapatıldı':'Ses açık');
  });
  syncSoundToggle();
  on('hapticsToggle', 'change',()=>{ appearance.haptics=$('hapticsToggle').checked; scheduleSave(); applyTheme(); });
  document.querySelectorAll('[data-bg-preset]').forEach(btn=>btn.addEventListener('click',()=>{
    const name=btn.getAttribute('data-bg-preset');
    appearance.bgPreset=name;
    if(BG_PRESETS[name]&&BG_PRESETS[name].charAt(0)==='#') appearance.bgColor=BG_PRESETS[name];
    scheduleSave(); applyTheme();
  }));
  on('bgColor', 'input',()=>{ appearance.bgColor=$('bgColor').value; appearance.bgPreset='custom'; scheduleSave(); applyTheme(); });
  const bgImageZone=$('bgImageZone');
  if(bgImageZone) makeDropZone(bgImageZone,ALLOWED.image.extensions,async file=>{
    const old=appearance.bgImage;
    const key=await storeAsset(file,'image');
    if(!key) return;
    if(old) await removeAsset(old);
    appearance.bgImage=key; scheduleSave(); applyTheme();
  });
  on('darkness', 'input',()=>{ appearance.darkness=parseInt($('darkness').value,10)||0; scheduleSave(); applyTheme(); });
  on('resetThemeBtn', 'click',async()=>{
    clearTimeout(saveTimer);
    assetURLs.forEach((promise,key)=>revokeAsset(key));
    assetURLs.clear();
    await dbClear('assets');
    await dbDelete('settings','appearance');
    appearance=defaultAppearance();
    await applyTheme();
    toast('Görünüm varsayılana döndürüldü');
  });

  // The server computes deep evaluations on a worker pool. Poll lightly and
  // only apply a result that matches the position currently on the board.
  async function pollEval(){
    if(!state||gameView.hidden) return;
    // A completed evaluation belongs to the current server position. Do not
    // request it again: /api/eval is strict-rate-limited (30/minute), so a
    // fast permanent poll both wastes work and produces avoidable 429s.
    if(state.evaluation&&!state.evaluation.pending&&state.evaluation.depth>0) return;
    let path='';
    if(mode==='online'&&roomId) path='/api/eval?roomId='+encodeURIComponent(roomId)+'&clientId='+encodeURIComponent(roomCredential());
    else if(mode==='ai'&&gameId) path='/api/eval?gameId='+encodeURIComponent(gameId);
    if(!path) return;
    try{
      const d=await api(path);
      if(!d.ok||!d.evaluation||d.fen!==state.fen) return;
      // Deep analysis may arrive after a snapshot was recorded; refresh it so
      // blunder badges are computed from the real evaluation of that ply.
      let updated=false;
      reviewSnapshots.forEach(snap=>{
        if(snap.fen===d.fen){ snap.evaluation=JSON.parse(JSON.stringify(d.evaluation)); updated=true; }
      });
      if(updated) recomputeBadges();
      // Review snapshots own the eval bar while the user is stepping plies.
      if(viewState) return;
      if(d.evaluation.pending){ $('evalMeta').textContent='…'; return; }
      state.evaluation=d.evaluation;
      renderEval(d.evaluation);
    }catch(e){}
  }
  if(window.GSTimers) GSTimers.add('eval',pollEval,CONFIG.timers.pollEval,['play']);

  if(window.GSTimers) GSTimers.add('ai',async()=>{
    if(mode!=='ai'||!gameId) return;
    try{
      const d=await api('/api/state?gameId='+encodeURIComponent(gameId));
      if(!d.ok||!d.state) return;
      const changed=!state||d.state.moves.length!==state.moves.length||
        d.state.status!==state.status||d.state.turn!==state.turn;
      if(changed&&d.state.moves.length>= (state?state.moves.length:0)) applyState(d.state);
    }catch(e){}
  },CONFIG.timers.pollAI,['play'],()=>mode==='ai'&&!!gameId);
  // Fast fallback only while no EventSource is connected. An open SSE stream
  // pushes moves instantly, so polling is completely disabled in that case.
  if(window.GSTimers) GSTimers.add('room',async()=>{
    if(mode!=='online'||!roomId) return;
    const open=(directStream&&directStream.readyState===1)||
      (transport instanceof InternalTransport&&transport.es&&transport.es.readyState===1);
    if(open) return;
    try{
      const d=await api('/api/room/state?roomId='+encodeURIComponent(roomId)+'&clientId='+encodeURIComponent(roomCredential()));
      if(d.ok&&d.state&&(!roomState||d.state.version!==roomState.version)) handleRoomState(d.state,null);
    }catch(e){}
  },CONFIG.timers.pollRoom,['play'],()=>mode==='online'&&!!roomId);

  async function initPlayPage(){
    await applicationReady;
    arrangeCompactToolbars();
    showMenu();
    let pendingPlay=null;
    try{
      pendingPlay=JSON.parse(sessionStorage.getItem('pendingPlayGame')||'null');
      sessionStorage.removeItem('pendingPlayGame');
    }catch(e){}
    if(pendingPlay&&pendingPlay.fen){
      const variant=$('variant'),side=$('side');
      if(variant&&Array.from(variant.options).some(o=>o.value===pendingPlay.variant))variant.value=pendingPlay.variant;
      if(side)side.value=pendingPlay.side==='b'?'black':'white';
      await startGame(false,pendingPlay.fen);
    }
    refreshLobby();
    const params=new URLSearchParams(location.search);
    const id=params.get('room');
    if(id) await autoJoinRoom(id);
    const arena=params.get('arena');
    if(arena) window.location.href='/tournaments?arena='+encodeURIComponent(arena);
  }
  async function initTournamentsPage(){
    refreshArenaList();
    if(window.GSTimers) GSTimers.add('arena',()=>refreshArenaList(),5000,['tournaments']);
    const arena=new URLSearchParams(location.search).get('arena');
    if(arena) await joinArena(arena);
  }
  function initArchivePage(){
    renderArchive(); renderEcoStats();
  }
  async function init(){
    installPieceSymbols();
    await loadAppearance();
    migrateFallback().catch(()=>{});
    await applyTheme();
    try{ config=await api('/api/config'); }catch(e){}
    const transport=$('transportLabel');
    if(transport) transport.textContent=config.transportMode+(config.ablyKeyConfigured?' (key configured)':'');
    if('serviceWorker' in navigator&&(location.protocol==='https:'||location.hostname==='localhost'||location.hostname==='127.0.0.1')){
      navigator.serviceWorker.register('/sw.js').catch(()=>{});
    }
    // Offline indicator only. The header pill is also owned by the realtime
    // layer, which uses it for socket latency/failures; this handler never
    // hides a "Bağlanıyor" state and only restores text it set itself.
    const networkLost=()=>{
      const pill=$('connPill'), text=$('connText'), dot=$('connDot');
      if(pill) pill.hidden=false;
      if(text){ text.dataset.networkLost='1'; text.textContent='Çevrimdışı'; }
      if(dot) dot.style.background='var(--bad)';
    };
    const networkBack=()=>{
      const text=$('connText'), dot=$('connDot'), pill=$('connPill');
      if(!text||text.dataset.networkLost!=='1') return;
      delete text.dataset.networkLost;
      text.textContent='Bağlı';
      if(dot) dot.style.background='var(--good)';
      if(mode!=='online'&&pill) pill.hidden=true;
      toast('Bağlantı geri geldi');
    };
    window.addEventListener('online',networkBack);
    window.addEventListener('offline',()=>{ networkLost(); toast('Çevrimdışı · yerel oyun kullanılabilir'); });
    if(!navigator.onLine) networkLost();
    setActiveNav(PAGE);
    if(window.GSTimers) GSTimers.configure(PAGE);
  }
  const applicationReady=init().catch(e=>{ console.warn('init failed',e); showInlineNotice('Başlatılamadı — sayfayı yenileyin'); });
  // Flush a pending theme save when the page is hidden/closed.
  window.addEventListener('pagehide',()=>{
    clearTimeout(saveTimer); freezeClocks(); cleanupTransientTimers();
    // Drop room/arena streams and any browser speech session so a route
    // transition or bfcache restore cannot leave duplicate listeners running.
    try{ APP.transport.reset(); }catch(e){}
    try{ if(window.GSVoice) window.GSVoice.disable(); }catch(e){}
    if(audioCtx){ try{audioCtx.close().catch(()=>{});}catch(e){} }
    audioCtx=null; audioMaster=null; audioUnlocked=false;
    if(fallbackLoadedAppearance) return; dbSet('settings','appearance',appearance).catch(()=>{});
  });

  function initPuzzlesPage(){
    (async()=>{
      try{
        const params=new URLSearchParams(location.search);
        const source=params.get('source');
        const sourceSelect=$('puzzleSource');
        if(sourceSelect&&['all','bank','generated'].indexOf(source)>=0) sourceSelect.value=source;
        const motif=params.get('motif');
        const motifSelect=$('puzzleMotif');
        if(motifSelect&&motif){
          const known=Array.from(motifSelect.options).some(o=>o.value===motif);
          if(known) motifSelect.value=motif;
        }
      }catch(e){}
      const result=await loadPuzzleSet();
      if(!puzzleList.length){
        toast(result.error||'Bulmacalar çevrimdışı kullanılamıyor');
        const prompt=$('puzzlePromptText');
        if(prompt) prompt.textContent=result.error||'Bulmacalar çevrimdışı kullanılamıyor';
        return;
      }
      startPuzzle(puzzleList[puzzleIndex]);
    })();
  }
  function initEditorPage(){
    enableEditorDrag();
    if($('editorModal')) openEditor();
    on('customPuzzleSaveBtn','click',async()=>{
      const status=$('customPuzzleStatus');
      const fen=($('editorFen')&&$('editorFen').value||'').trim();
      const raw=($('customPuzzleSolution')&&$('customPuzzleSolution').value||'').trim();
      const solution=raw.split(/[\s,]+/).filter(Boolean);
      if(!fen||!solution.length){ if(status) status.textContent='FEN ve çözüm gerekli'; return; }
      try{
        const d=await api('/api/custom-puzzle',{fen:fen,solution:solution,public:!!($('customPuzzlePublic')&&$('customPuzzlePublic').checked)});
        if(status) status.textContent=d.ok?('Bulmaca kaydedildi · '+(d.code||'')):(d.error||'Kaydedilemedi');
        if(d.ok&&d.code&&$('customPuzzleCode')) $('customPuzzleCode').value=d.code;
      }catch(e){ if(status) status.textContent='Sunucuya ulaşılamadı'; }
    });
    on('customPuzzleCodeBtn','click',async()=>{
      const status=$('customPuzzleStatus');
      const fen=($('editorFen')&&$('editorFen').value||'').trim();
      const solution=(($('customPuzzleSolution')&&$('customPuzzleSolution').value||'').trim().split(/[\s,]+/)).filter(Boolean);
      try{
        const d=await api('/api/puzzle-code/encode',{fen:fen,solution:solution});
        if(status) status.textContent=d.ok?d.code:(d.error||'Kod üretilemedi');
        if(d.ok&&$('customPuzzleCode')) $('customPuzzleCode').value=d.code;
      }catch(e){ if(status) status.textContent='Kod üretilemedi'; }
    });
    on('editorAnalyzeBtn','click',()=>{
      const fen=$('editorFen').value.trim();
      if(!fen){ toast('FEN gerekli'); return; }
      const handoff={moves:[],variant:$('editorVariant').value||'standard',startFen:fen,pgn:'',
        whiteName:'Beyaz',blackName:'Siyah'};
      try{ sessionStorage.setItem('pendingAnalysisGame',JSON.stringify(handoff)); }catch(e){}
      window.location.href='/analysis';
    });
  }
  function initSettingsPage(){ applyTheme(); }
  // FIDE claim controls go through the V21-16 claim endpoint; the server —
  // not the client — decides whether a claim is valid.
  async function claimDraw(reason){
    const id=(APP&&APP.game&&APP.game.id)||(state&&state.id)||'';
    if(!id) return null;
    try{ return await api('/api/claim',{gameId:id,reason:reason||'threefold repetition'}); }
    catch(e){ return null; }
  }
  window.GS = {
    $: $, api: api, toast: toast, on: on, PAGE: PAGE, APP: APP, CONFIG: CONFIG,
    parseFENBoard: parseFENBoard, makePieceEl: makePieceEl,
    applyEvalBar: applyEvalBar, evalLabel: evalLabel, formatSanTR: formatSanTR,
    classificationLabelTr: classificationLabelTr,
    dbGet: dbGet, dbSet: dbSet, dbDelete: dbDelete, openThemeDB: openThemeDB,
    idbDone: idbDone, dbFallback: dbFallback,
    safeStorageGet: safeStorageGet, safeStorageSet: safeStorageSet,
    setAccountState: setAccountState, clearAccountState: clearAccountState,
    updateAccountBadge: updateAccountBadge,
    get accountState(){ return accountState; },
    pgnStartFen: pgnStartFen, showMenu: showMenu, claimDraw: claimDraw,
    initPuzzlesPage: initPuzzlesPage, initEditorPage: initEditorPage, initSettingsPage: initSettingsPage,
    initPlayPage: initPlayPage, initTournamentsPage: initTournamentsPage, initArchivePage: initArchivePage,
    syncSoundToggle: syncSoundToggle, scheduleSave: scheduleSave,
    syncBlindfoldUI: syncBlindfoldUI, renderBlindfoldMoves: renderBlindfoldMoves,
    peekBlindfold: peekBlindfold,
    resolveAlgebraicMove: resolveAlgebraicMove, submitKeyboardMove: submitKeyboardMove,
    normalizeSANTR: normalizeSANTR,
    setReviewIndex: setReviewIndex,
    renderHistory: renderHistory,
    playMove: sendMove,
    get state(){ return state; },
    get reviewIndex(){ return reviewIndex; },
    get orientation(){ return orientation; }, set orientation(v){ orientation=v; },
    get mode(){ return mode; }, set mode(v){ mode=v; },
    get appearance(){ return appearance; },
    get config(){ return config; },
    ready: applicationReady,
    audio:{unlock:unlockAudio,play:sound,preview:playPreview,sync:syncAudioGain,
      get unlocked(){return audioUnlocked;},get context(){return audioCtx;},get master(){return audioMaster;}}
  };
})();

// V40-30/31: quick-chat shortcuts, hotkeys, per-player mute and quick-only
// mode. All state is device-local and never leaves the browser.
(function(){
  const $=id=>document.getElementById(id);
  const key='satranc-chat-prefs';
  // Storage helpers live in the main GS IIFE; use the public facade rather
  // than out-of-scope identifiers (which made preference writes throw).
  const storageGet=k=>window.GS&&window.GS.safeStorageGet?window.GS.safeStorageGet(k):null;
  const storageSet=(k,v)=>{ if(window.GS&&window.GS.safeStorageSet) window.GS.safeStorageSet(k,v); };
  let prefs={quickOnly:false,muted:[]};
  try{ prefs=Object.assign(prefs,JSON.parse(storageGet(key)||'{}')); }catch(e){}
  if(!Array.isArray(prefs.muted)) prefs.muted=[];
  function save(){
    storageSet(key,JSON.stringify(prefs));
    try{
      if(window.GSCore&&window.GSCore.events&&window.GSCore.events.publishSettings)
        window.GSCore.events.publishSettings('chatPrefs',prefs);
    }catch(e){}
  }
  function muted(id){ return prefs.muted.indexOf(id)>=0; }
  function setMuted(id,value){
    const at=prefs.muted.indexOf(id);
    if(value&&at<0) prefs.muted.push(id);
    if(!value&&at>=0) prefs.muted.splice(at,1);
    save();
  }
  function sendQuick(text){
    if(!text) return;
    const input=$('chatInput');
    if(input) input.value=text;
    const btn=$('chatSendBtn');
    if(btn) btn.click();
  }
  const pills=$('chatPills');
  if(pills) pills.addEventListener('click',e=>{
    const btn=e.target&&e.target.closest&&e.target.closest('[data-chat]');
    if(btn) sendQuick(btn.getAttribute('data-chat'));
  });
  const only=$('quickChatOnlyToggle');
  if(only){
    only.checked=!!prefs.quickOnly;
    only.addEventListener('change',()=>{ prefs.quickOnly=only.checked; save(); });
  }
  function isQuickText(text){
    const pillsEl=$('chatPills');
    if(!pillsEl) return false;
    return Array.from(pillsEl.querySelectorAll('[data-chat]')).some(b=>b.getAttribute('data-chat')===text);
  }
  const muteBtn=$('chatMuteBtn');
  if(muteBtn) muteBtn.addEventListener('click',()=>{
    const target=window.GS&&window.GS.lastChatFrom||'';
    if(!target){ toast('Sessize alınacak oyuncu yok'); return; }
    setMuted(target,!muted(target));
    toast(muted(target)?'Oyuncu sessize alındı':'Oyuncu sesi açıldı');
  });
  document.addEventListener('keydown',e=>{
    if(!pills||pills.hidden||e.altKey||e.ctrlKey||e.metaKey) return;
    if(document.activeElement&&/^(INPUT|TEXTAREA)$/.test(document.activeElement.tagName)) return;
    const idx=parseInt(e.key,10)-1;
    const buttons=pills.querySelectorAll('[data-chat]');
    if(idx>=0&&idx<buttons.length){ e.preventDefault(); sendQuick(buttons[idx].getAttribute('data-chat')); }
  });
  window.GSChatPrefs={muted:muted,setMuted:setMuted,quickOnly:()=>!!prefs.quickOnly,sendQuick:sendQuick,isQuickText:isQuickText};
})();

// V40-42/43: clipboard FEN/PGN auto-detect and Ctrl+K command palette.
(function(){
  const $=id=>document.getElementById(id);
  const api=(p,body)=>(window.GS&&window.GS.api?window.GS.api(p,body):Promise.resolve({ok:false}));
  const commands=[
    {label:'Yeni oyun',run:()=>{const el=$('newGameBtn');if(el)el.click();}},
    {label:'Analiz et',run:()=>{const el=$('analysisPostBtn');if(el)el.click();}},
    {label:'PGN kopyala',run:()=>{const el=$('copyPgnPostBtn')||$('copyPgnBtn');if(el)el.click();}},
    {label:'Tahtayı çevir',run:()=>{const el=$('flipPostBtn')||$('flipBtn');if(el)el.click();}},
    {label:'Rövanş',run:()=>{const el=$('rematchBtn');if(el)el.click();}},
    {label:'Ayarlar',run:()=>{window.location.href='/settings';}}
  ];
  function palette(){
    let host=$('commandPalette');
    if(!host){
      host=document.createElement('div'); host.id='commandPalette'; host.className='panel';
      host.setAttribute('role','dialog'); host.setAttribute('aria-label','Komut paleti');
      const input=document.createElement('input'); input.id='commandPaletteInput'; input.type='text';
      input.setAttribute('aria-label','Komut ara'); input.placeholder='Komut yazın…';
      const list=document.createElement('div'); list.id='commandPaletteList';
      host.append(input,list);
      const app=document.querySelector('.app')||document.body; app.appendChild(host);
      input.addEventListener('input',()=>render(input.value));
      input.addEventListener('keydown',e=>{
        if(e.key==='Escape'){ host.hidden=true; }
        if(e.key==='Enter'){
          const first=list.querySelector('button'); if(first){ first.click(); host.hidden=true; }
        }
      });
    }
    host.hidden=!host.hidden;
    if(!host.hidden) render('');
  }
  function render(query){
    const list=$('commandPaletteList'); if(!list) return;
    list.innerHTML='';
    commands.filter(c=>!query||c.label.toLocaleLowerCase('tr').includes(query.toLocaleLowerCase('tr')))
      .forEach(c=>{
        const b=document.createElement('button'); b.type='button'; b.className='small';
        b.textContent=c.label; b.addEventListener('click',()=>{hostHidden();c.run();});
        list.appendChild(b);
      });
  }
  function hostHidden(){ const host=$('commandPalette'); if(host) host.hidden=true; }
  document.addEventListener('keydown',e=>{
    if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k'){ e.preventDefault(); palette(); }
    if(e.key==='Escape') hostHidden();
  });
  async function importClipboard(){
    try{
      const text=await navigator.clipboard.readText();
      const d=await api('/api/clipboard/import',{text:text});
      if(d&&d.ok&&d.kind==='fen'&&d.fen){
        const input=$('fenInput')||$('editorFen')||$('studioFen');
        if(input) input.value=d.fen;
      }
      toast(d&&d.noteTr||'Panodaki içerik algılanamadı');
      return d;
    }catch(e){ toast('Pano erişimi yok'); return null; }
  }
  window.GSCommandPalette={palette:palette,commands:commands,importClipboard:importClipboard};
})();

// V40-47: advanced archive filtering. Rows are re-derived from the server
// export on every filter change so a stale cached row can never survive.
(function(){
  const $=id=>document.getElementById(id);
  const api=(p,body)=>(window.GS&&window.GS.api?window.GS.api(p,body):Promise.resolve({ok:false}));
  let archiveCache=[];
  function value(id){ const el=$(id); return el?(el.value||'').trim():''; }
  function filtered(){
    const variant=value('archiveVariant'), result=value('archiveResult'), tc=value('archiveTime');
    const eco=value('archiveEco').toLocaleLowerCase('tr'), date=value('archiveDate');
    return archiveCache.filter(row=>{
      if(variant&&row.variant!==variant) return false;
      if(result&&row.result!==result) return false;
      if(tc&&row.timeControl!==tc) return false;
      if(eco&&!(row.eco||'').toLocaleLowerCase('tr').includes(eco)) return false;
      if(date&&!(row.createdAt||'').startsWith(date)) return false;
      return true;
    }).sort((a,b)=>String(b.createdAt||'').localeCompare(String(a.createdAt||'')));
  }
  function render(rows){
    const host=$('archiveList'); if(!host) return;
    host.innerHTML='';
    rows.forEach(row=>{
      const el=document.createElement('div'); el.className='hrow'; el.tabIndex=0;
      el.textContent=[row.createdAt||'',row.variant||'',row.result||'',row.eco||''].filter(Boolean).join(' · ');
      host.appendChild(el);
    });
    const count=$('archiveCount'); if(count) count.textContent=rows.length+' oyun';
  }
  async function load(){
    const d=await api('/api/export?format=json');
    archiveCache=((d&&d.games)||[]).map(g=>({
      variant:g.variant,result:g.result,timeControl:g.timeControl,eco:g.eco||'',
      createdAt:g.createdAt||'',id:g.id
    }));
    render(filtered());
    return archiveCache;
  }
  const btn=$('archiveFilterBtn'); if(btn) btn.addEventListener('click',load);
  ['archiveVariant','archiveResult','archiveTime','archiveEco','archiveDate'].forEach(id=>{
    const el=$(id); if(el) el.addEventListener('change',load);
  });
  window.GSArchiveFilters={load:load,filtered:filtered,render:render};
})();
