// Mission 4 (M4-05): zero-reload enforcement + in-flight locking gate.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
function walk(dir){
  return fs.readdirSync(dir,{withFileTypes:true}).flatMap(e=>{
    const p=path.join(dir,e.name);
    return e.isDirectory()?walk(p):[p];
  });
}
const files=[...walk(path.join(root,'web')),...walk(path.join(root,'scripts'))]
  .filter(p=>/\.(js|html)$/.test(p) && !p.endsWith('zero_reload_smoke.js'));
for(const file of files){
  const src=fs.readFileSync(file,'utf8');
  assert.ok(!/window\.location\.reload\s*\(/.test(src),'reload() in '+file);
  assert.ok(!/location\.reload\s*\(/.test(src),'location.reload() in '+file);
  assert.ok(!/history\.go\(\s*0\s*\)/.test(src),'history.go(0) in '+file);
}
const shared=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
assert.ok(shared.includes('async function guardedButton'),'in-flight lock helper missing');
assert.ok(shared.includes("guardedButton($('startBtn')"),'start button not locked');
assert.ok(shared.includes("guardedButton($('chatSendBtn')"),'chat button not locked');
assert.ok(shared.includes("guardedButton(watch"),'spectate button not locked');
assert.ok(shared.includes("el.removeAttribute('aria-busy')"),'buttons not restored after failure');
console.log('zero_reload_smoke: PASS ('+files.length+' files audited)');
