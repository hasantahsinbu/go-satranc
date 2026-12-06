// Invite/PGN/summary clipboard fallback and privacy regression.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
class El{constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.attrs={};this.style={};this.listeners={};this.hidden=false;this._text='';this.value='';}set textContent(v){this._text=String(v);this.children=[];}get textContent(){return this._text+this.children.map(c=>c.textContent).join('');}appendChild(c){this.children.push(c);c.parentNode=this;return c;}append(...cs){cs.forEach(c=>this.appendChild(c));}remove(){if(this.parentNode)this.parentNode.children=this.parentNode.children.filter(c=>c!==this);}setAttribute(k,v){this.attrs[k]=String(v);}removeAttribute(k){delete this.attrs[k];}addEventListener(t,f){(this.listeners[t]||(this.listeners[t]=[])).push(f);}focus(){}select(){this.selected=true;}setSelectionRange(){}click(){this.clicked=true;}}
const ids=['inviteUrl','copyInvite','copySummaryBtn','downloadSummaryBtn','matchSummary','matchSummaryCard','pgn'];
const els=Object.fromEntries(ids.map(id=>[id,new El('div')]));const body=new El('body');
const state={status:'white_won',resultReason:'checkmate',variant:'standard',timeControl:'3+0',ecoCode:'C47',openingName:'Four Knights',moves:['e4','e5'],pgn:'[Result "1-0"]\n\n1. e4 e5 1-0\n',playerColor:'w',personaName:'Positional Master'};
const GS={$:id=>els[id],mode:'ai',state,APP:{session:{roomId:'room123'}},toast:()=>{}};
const document={getElementById:id=>els[id],createElement:t=>new El(t),body,execCommand:cmd=>cmd==='copy'};
const navigator={clipboard:{writeText:async()=>{throw new Error('denied');}}};let objectURLs=0;
const window={GS};
const sandbox={window,document,navigator,location:{origin:'http://localhost:9999'},URL:{createObjectURL:()=>{objectURLs++;return 'blob:test';},revokeObjectURL(){}},Blob:class{constructor(parts){this.parts=parts;}},setTimeout:fn=>fn(),console};
vm.createContext(sandbox);vm.runInContext(fs.readFileSync('web/sharing.js','utf8'),sandbox);
(async()=>{
  assert.equal(await window.GSSharing.copyInvite(),true);assert.equal(els.inviteUrl.value,'http://localhost:9999/?room=room123');assert.ok(!els.inviteUrl.value.includes('token'));
  assert.equal(window.GSSharing.safeFilename('../secret path'),'secret-path');
  assert.equal(window.GSSharing.downloadPGN(),true,'clipboard failure broke download');assert.ok(objectURLs>0);
  window.GSSharing.onState(state);window.GSSharing.onReview({summary:{whiteAccuracy:91.25,blackAccuracy:80,counts:{'Blunder ??':1}}});
  assert.match(els.matchSummaryCard.textContent,/91.25%/);assert.match(els.matchSummaryCard.textContent,/Positional Master/);
  assert.ok(!els.matchSummaryCard.textContent.includes('room123'));
  console.log('sharing smoke: PASS');
})().catch(e=>{console.error(e);process.exit(1);});
