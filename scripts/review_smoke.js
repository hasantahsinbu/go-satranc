// Post-game review graph/scrub and detached Retry Mistakes regression.
const fs=require('node:fs');
const vm=require('node:vm');
const assert=require('node:assert/strict');
class ClassList{constructor(el){this.el=el;this.set=new Set();}add(...xs){xs.forEach(x=>this.set.add(x));}remove(...xs){xs.forEach(x=>this.set.delete(x));}toggle(x,on){if(on===undefined)on=!this.set.has(x);on?this.set.add(x):this.set.delete(x);return on;}contains(x){return this.set.has(x);}}
class El{
  constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.listeners={};this.attrs={};this.hidden=false;this.classList=new ClassList(this);this.style={};this.dataset={};this._text='';this.parentNode=null;}
  set textContent(v){this._text=String(v);this.children=[];}get textContent(){return this._text+this.children.map(c=>c.textContent).join('');}
  set className(v){this.classList.set=new Set(String(v).split(/\s+/).filter(Boolean));}get className(){return [...this.classList.set].join(' ');}
  setAttribute(k,v){this.attrs[k]=String(v);}getAttribute(k){return this.attrs[k];}
  appendChild(c){c.parentNode=this;this.children.push(c);return c;}append(...cs){cs.forEach(c=>this.appendChild(c));}
  removeChild(c){this.children=this.children.filter(x=>x!==c);}get firstChild(){return this.children[0]||null;}
  addEventListener(type,fn){(this.listeners[type]||(this.listeners[type]=[])).push(fn);}
  async emit(type,event={}){event.preventDefault=event.preventDefault||(()=>{});event.target=event.target||this;for(const fn of this.listeners[type]||[])await fn(event);}
  click(){return this.emit('click');}
}
const ids=['gameReviewStatus','gameReviewRetryBtn','gameReviewPanel','gameReviewSummary','gameReviewGraphWrap','gameReviewGraph','gameReviewGraphDetail','retryMistakeQueue','retryMistakes','retryDrill','retryDrillMeta','retryBoard','retryFeedback','gameReviewBtn','gameReviewCloseBtn','retryAttemptBtn','retryRevealBtn','retryNextBtn','retryExitBtn'];
const elements=Object.fromEntries(ids.map(id=>[id,new El(id.includes('Graph')?'svg':'div')]));
const originalFen='rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const postFen='rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq - 0 1';
const review={gameId:'g1',revision:'r1',variant:'standard',initialFen:originalFen,engine:{name:'test'},
  summary:{whiteAccuracy:87.5,blackAccuracy:null,whiteMoves:1,blackMoves:0,counts:{'Mistake ?':1}},
  plies:[{ply:1,color:'white',preFen:originalFen,postFen,playedUci:'e2e4',playedSan:'e4',bestMoveUci:'e2e4',bestMoveSan:'e4',classification:'Mistake ?',before:{centipawns:20,mate:0,depth:2,whiteWinChance:51.25},after:{centipawns:0,mate:0,depth:2,whiteWinChance:50}}]};
let selected=0,rendered=0;
const GS={
  $:id=>elements[id],mode:'ai',state:{status:'white_won',fen:postFen,moves:['e4']},reviewIndex:0,
  APP:{game:{id:'g1'},session:{roomId:'',seat:''},review:{snapshots:[]}},
  parseFENBoard:()=>Array(64).fill(0),makePieceEl:()=>new El('span'),renderHistory:()=>{rendered++;},
  setReviewIndex:ply=>{selected=ply;GS.reviewIndex=ply;},
  api:async(path,body)=>{
    if(path.endsWith('/review'))return {ok:true,status:'complete',review};
    if(path==='/api/analysis/move'){
      if(body&&body.from)return {ok:true,fen:postFen,uci:body.from+body.to+(body.promo||'')};
      return {ok:true,fen:originalFen,legalMoves:[{from:'e2',to:'e4',san:'e4'},{from:'d2',to:'d4',san:'d4'}]};
    }
    throw new Error('unexpected '+path);
  }
};
const document={getElementById:id=>elements[id],createElement:tag=>new El(tag),createElementNS:(ns,tag)=>new El(tag)};
const window={GS,GSBoard:{renderSquares(){},enableKeyboard(){}},addEventListener(){}};
const sandbox={window,document,console,URLSearchParams,setTimeout:(fn)=>{fn();return 1;},clearTimeout(){},AbortController:class{abort(){this.signal={aborted:true};}constructor(){this.signal={aborted:false};}}};
vm.createContext(sandbox);vm.runInContext(fs.readFileSync('web/review.js','utf8'),sandbox);
(async()=>{
  const controller=window.GSGameReview;
  controller.onState(GS.state);
  await controller.start();
  assert.equal(controller.review.revision,'r1');
  assert.equal(elements.gameReviewGraph.children.filter(x=>x.attrs&&x.attrs.role==='button').length,2,'each graph point is one focusable group with a large hit circle');
  assert.ok(rendered>0);
  elements.gameReviewGraph.children.filter(x=>x.attrs&&x.attrs.role==='button')[1].click();
  assert.equal(selected,1,'graph must select the same authoritative ply');
  await controller.selectMistake(1);
  const before=GS.state.fen;
  await controller.attemptSquare('e2');await controller.attemptSquare('e4');
  assert.equal(controller.drill.solved,true);
  assert.equal(GS.state.fen,before,'drill mutated the original game');
  assert.match(elements.retryFeedback.textContent,/Doğru/);
  controller.retryAttempt();
  await controller.attemptSquare('d2');await controller.attemptSquare('d4');
  assert.equal(controller.drill.solved,false);
  assert.equal(GS.state.fen,before);
  console.log('review smoke: PASS');
})().catch(e=>{console.error(e);process.exit(1);});
