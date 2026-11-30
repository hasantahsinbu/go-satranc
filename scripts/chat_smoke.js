// V40-33: stdlib-only chat/profanity/quick-chat smoke.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const html=fs.readFileSync(path.join(root,'web/index.html'),'utf8');
const shared=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
const profanity=fs.readFileSync(path.join(root,'internal/server/profanity.go'),'utf8');
for(const id of ['chatPills','quickChatOnlyToggle','chatMuteBtn','chatInput','chatSendBtn']){
  assert.ok(html.includes('id="'+id+'"'),'missing chat control '+id);
}
assert.ok(shared.includes('GSChatPrefs'),'quick-chat facade missing');
assert.ok(shared.includes('setMuted'),'mute control missing');
for(const fn of ['NormalizeChatText','ClassifyChatText','ApplyChatPolicy']){
  assert.ok(profanity.includes('func '+fn),'profanity engine missing '+fn);
}
assert.ok(html.includes('Sadece hızlı mesaj'),'quick-only label missing');
console.log('chat_smoke: PASS');
