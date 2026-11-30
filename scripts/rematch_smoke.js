// V40-40: rematch UI/state-machine static contract.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const html=fs.readFileSync(path.join(root,'web/index.html'),'utf8');
const js=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
const go=fs.readFileSync(path.join(root,'internal/server/rematch.go'),'utf8');
for(const id of ['rematchBtn','rematchAcceptBtn','rematchDeclineBtn','rematchStatus','seriesBadge']){
  assert.ok(html.includes('id="'+id+'"'),'missing rematch control '+id);
}
for(const route of ['/api/rematch/offer','/api/rematch/accept','/api/rematch/decline','/api/rematch/state']){
  assert.ok(js.includes(route),'rematch UI missing '+route);
}
for(const state of ['offered','accepted','declined']){
  assert.ok(go.includes('"'+state+'"'),'state machine missing '+state);
}
assert.ok(go.includes('room.Host.Color, room.Guest.Color = guestColor, hostColor'),'color reversal missing');
assert.ok(go.includes('nonce != offer.Nonce'),'nonce validation missing');
console.log('rematch_smoke: PASS');
