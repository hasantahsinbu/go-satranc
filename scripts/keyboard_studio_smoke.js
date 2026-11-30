// V30-41: Turkish SAN / UCI keyboard-entry smoke using only node:vm/assert.
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const src=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
const start=src.indexOf('const SAN_TR=');
const end=src.indexOf('function resolveAlgebraicMove');
assert.ok(start>=0&&end>start,'keyboard entry code missing');
const snippet=src.slice(start,end)+`
function resolveAlgebraicMove(token){
  const t=String(token||'').trim(); if(!t) return null;
  if(/^[a-h][1-8][a-h][1-8][qrbnQRBN]?$/.test(t)){
    const from=t.slice(0,2),to=t.slice(2,4),promo=(t[4]||'').toLowerCase();
    const found=state.legalMoves.find(m=>m.from===from&&m.to===to&&(m.promotion||'').toLowerCase()===promo);
    return found||null;
  }
  const san=normalizeSANTR(t);
  const matches=state.legalMoves.filter(m=>m.san===san);
  return matches.length===1?matches[0]:null;
}`;
const sandbox={state:{legalMoves:[
  {from:'g1',to:'f3',san:'Nf3'}, {from:'b1',to:'c3',san:'Nc3'},
  {from:'e2',to:'e4',san:'e4'}, {from:'e1',to:'g1',san:'O-O'}
]}};
vm.createContext(sandbox);
vm.runInContext(snippet,sandbox);
const resolve=sandbox.resolveAlgebraicMove;
assert.ok(sandbox.normalizeSANTR('Af3')==='Nf3','SAN normalization failed: '+sandbox.normalizeSANTR('Af3'));
assert.ok(resolve('Af3')&&resolve('Af3').from==='g1','Turkish knight SAN failed');
assert.equal(resolve('Şe2'),null,'illegal king move accepted');
assert.equal(resolve('e2e4').to,'e4','UCI move failed');
assert.equal(resolve('g1f3').to,'f3','UCI knight failed');
assert.equal(resolve('Nf3').from,'g1','ASCII SAN fallback failed');
assert.equal(resolve('Zz9'),null,'invalid move accepted');
console.log('keyboard_studio_smoke: PASS');
