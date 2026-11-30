// V40-48: QoL regression smoke (stdlib only).
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const html=fs.readFileSync(path.join(root,'web/index.html'),'utf8');
const shared=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
const settings=fs.readFileSync(path.join(root,'web/settings.html'),'utf8');
const go=fs.readFileSync(path.join(root,'internal/server/qol.go'),'utf8')+fs.readFileSync(path.join(root,'internal/server/handlers.go'),'utf8');
for(const id of ['keyboardMoveInput','keyboardMoveSubmit','commandPalette','autoQueenToggle','timePulseToggle']){
  assert.ok(html.includes('id="'+id+'"')||shared.includes(id),'missing QoL control '+id);
}
for(const route of ['/api/clipboard/import','/api/traps','/api/preferences']){
  assert.ok(go.includes(route),'QoL route missing '+route);
}
assert.ok(shared.includes('GSCommandPalette'),'command palette missing');
assert.ok(shared.includes('importClipboard'),'clipboard auto-detect missing');
assert.ok(settings.includes('Otomatik vezir')&&settings.includes('Düşük sürede nabız'),'Turkish preference labels missing');
console.log('qol_smoke: PASS');
