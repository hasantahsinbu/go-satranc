// Mission 4: verify 64 square DOM nodes are created once and updated in place.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');

class El {
  constructor(tag){
    this.tag=tag; this.children=[]; this.className=''; this.dataset={};
    this.attrs={}; this.hidden=false; this.textContent=''; this.parentNode=null;
  }
  setAttribute(k,v){ this.attrs[k]=String(v); }
  getAttribute(k){ return this.attrs[k]||null; }
  appendChild(c){
    if(c.parentNode) c.parentNode.removeChild(c);
    c.parentNode=this; this.children.push(c); return c;
  }
  removeChild(c){
    const i=this.children.indexOf(c);
    if(i>=0) this.children.splice(i,1);
    c.parentNode=null; return c;
  }
  get firstChild(){ return this.children[0]||null; }
  get classList(){
    const self=this;
    return {forEach(fn){ self.className.split(/\s+/).filter(Boolean).forEach(fn); }};
  }
  querySelectorAll(sel){
    const out=[];
    const walk=el=>{ for(const c of el.children){ if(sel==='[role="gridcell"]'&&c.getAttribute('role')==='gridcell') out.push(c); walk(c); } };
    walk(this); return out;
  }
  focus(){}
}

const host=new El('div');
const sandbox={
  window:{},
  document:{createElement:tag=>new El(tag),createElementNS:(ns,tag)=>new El(tag)}
};
sandbox.window.document=sandbox.document;
vm.createContext(sandbox);
vm.runInContext(fs.readFileSync('web/board/render.js','utf8'),sandbox);
const B=sandbox.window.GSBoard;
assert.equal(typeof B.renderSquares,'function','renderSquares missing');

const flat=new Array(64).fill(0);
const pieceEl=code=>{ const el=new El('span'); el.textContent='piece-'+code; return el; };
B.renderSquares(host,flat,{orientation:'w'},pieceEl);
const before=B.squareNodes(host);
assert.equal(before.length,64);
assert.equal(host.children.length,8,'expected exactly 8 row wrappers');
assert.ok(host.children.every(r=>r.getAttribute('role')==='row'&&r.children.length===8),'each row wraps 8 gridcells');
assert.ok(before.every(n=>n.getAttribute('role')==='gridcell'&&n.parentNode&&n.parentNode.getAttribute('role')==='row'),'gridcells keep a row parent (valid grid)');

flat[12]=1; // e2
B.renderSquares(host,flat,{orientation:'w',selected:'e2',targets:['e4'],
  lastMove:{from:'e2',to:'e4'},checkSq:'e1'},pieceEl);
const after=B.squareNodes(host);
for(let i=0;i<64;i++) assert.strictEqual(after[i],before[i],'square node '+i+' was replaced');
assert.equal(host.children.length,8,'square count changed during gameplay');
assert.equal(host.children.reduce((n,r)=>n+r.children.length,0),64,'total cell count changed during gameplay');
assert.ok(before[12].className.includes('selected'),'selected square not updated');
assert.ok(before[28].className.includes('target'),'legal target not updated');
assert.ok(before[12].className.includes('last'),'last-move highlight not updated');
assert.ok(before[4].className.includes('check'),'check highlight not updated');
const holder=before[12].children[0];
assert.equal(holder.children.length,1,'piece node not inserted into persistent holder');
assert.equal(holder.children[0].textContent,'piece-1');

// Drag state owned by other code must survive a clock/spectator re-render.
before[12].className+=' dragging';
B.renderSquares(host,flat,{orientation:'w'},pieceEl);
assert.ok(before[12].className.includes('dragging'),'drag class was destroyed');

// Flipping reorders DOM nodes but keeps the same 64 object identities.
B.renderSquares(host,flat,{orientation:'b'},pieceEl);
const flipped=B.squareNodes(host);
for(let i=0;i<64;i++) assert.strictEqual(flipped[i],before[i],'flip replaced a square');
assert.equal(host.children[0].children[0].dataset.sq,'h1','flip did not reorder squares');
assert.equal(host.children.length,8);
// Mobile viewport polish: dynamic viewport height + all four safe areas.
const css=fs.readFileSync('web/shared.css','utf8');
for(const token of ['100dvh','safe-area-inset-top','safe-area-inset-bottom',
                    'safe-area-inset-left','safe-area-inset-right','max-width:420px']){
  assert.ok(css.includes(token),'CSS missing '+token);
}
console.log('board_incremental_smoke: PASS (64 persistent nodes)');
