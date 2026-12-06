// ECO cache, stale-response, accessibility and click-to-play regression.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
class El{constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.attrs={};this.listeners={};this.style={};this.hidden=false;this.disabled=false;this._text='';this.className='';}set textContent(v){this._text=String(v);this.children=[];}get textContent(){return this._text+this.children.map(c=>c.textContent).join('');}appendChild(c){this.children.push(c);return c;}append(...cs){cs.forEach(c=>this.appendChild(c));}setAttribute(k,v){this.attrs[k]=String(v);}addEventListener(t,f){(this.listeners[t]||(this.listeners[t]=[])).push(f);}async click(){for(const f of this.listeners.click||[])await f({});}}
const ids=['openingBadge','openingExplorerList','openingExplorerMeta','studioOpeningList','studioOpeningMeta','liveOpeningList','liveOpeningMeta'];
const els=Object.fromEntries(ids.map(id=>[id,new El('div')]));
const fenA='fen-a',fenB='fen-b';
const data=fen=>({ok:true,found:true,ecoCode:fen===fenA?'C20':'C47',name:fen,games:10,continuations:[{uci:'e2e4',san:'e4',name:'Line '+fen,games:10,rates:{white:40,draw:30,black:30}}]});
const pending=new Map();let requests=0,played='',analysisPlayed='';
let current={fen:fenB,legalMoves:[{from:'e2',to:'e4',san:'e4'}]};
const GS={$:id=>els[id],mode:'analysis',state:null,APP:{review:{view:null},session:{}},api:(path,body,opts)=>{requests++;const fen=path.includes(fenA)?fenA:fenB;return new Promise(resolve=>pending.set(fen,{resolve,opts}));},playMove:async(from,to,promo)=>{played=from+to+promo;return true;}};
const document={getElementById:id=>els[id],createElement:t=>new El(t)};const window={GS,LiveAnalysis:{current:()=>current,playUCI:async u=>{analysisPlayed=u;}},addEventListener(){}};
const sandbox={window,document,console,setTimeout:fn=>{fn();return 1;},clearTimeout(){},AbortController:class{constructor(){this.signal={};}abort(){this.signal.aborted=true;}}};vm.createContext(sandbox);vm.runInContext(fs.readFileSync('web/openings.js','utf8'),sandbox);
const flush=()=>new Promise(r=>setImmediate(r));
(async()=>{
  window.GSOpenings.onAnalysisPosition({fen:fenA},true);
  window.GSOpenings.onAnalysisPosition({fen:fenB},true);
  pending.get(fenB).resolve(data(fenB));await flush();await flush();
  assert.match(els.openingExplorerMeta.textContent,/C47/);
  pending.get(fenA).resolve(data(fenA));await flush();await flush();
  assert.match(els.openingExplorerMeta.textContent,/C47/,'stale response replaced latest position');
  assert.equal(els.openingExplorerList.children.length,1);
  const continuation=els.openingExplorerList.children[0].children[0];assert.equal(continuation.disabled,false);await continuation.click();assert.equal(analysisPlayed,'e2e4');
  GS.mode='ai';GS.state={status:'playing',fen:fenB,turn:'w',playerColor:'w',legalMoves:[{from:'e2',to:'e4'}]};GS.APP.session.seat='';
  const before=requests;window.GSOpenings.onPlayState(GS.state,null);await flush();assert.equal(requests,before,'position cache missed');
  assert.equal(await window.GSOpenings.play('play',data(fenB).continuations[0],fenB),true);assert.equal(played,'e2e4');
  window.GSOpenings.renderBadge({});assert.match(els.openingBadge.textContent,/Kitap dışı/);
  console.log('openings smoke: PASS');
})().catch(e=>{console.error(e);process.exit(1);});
