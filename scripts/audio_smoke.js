// V30-34/35: zero-asset sound contract.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const js=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
for(const kind of ['move','capture','check','castle','end','tick']){
  assert.ok(js.includes("'"+kind+"'"),'missing synthesized sound kind '+kind);
}
assert.ok(js.includes("const SOUND_KINDS=['move','capture','check','castle','end','tick']"),'sound kind registry missing');
const synth=js.slice(js.indexOf('function synthWith'),js.indexOf('function playPreview'));
assert.ok(!synth.includes('fetch('),'audio engine fetches an asset');
assert.ok(!synth.includes('new Audio('),'audio engine plays a file');
const uploadArea=js.slice(js.indexOf('function renderSoundSlots'),js.indexOf('function getAudio'));
assert.ok(uploadArea.includes('choose.disabled=true'),'audio upload not disabled by default');
console.log('audio_smoke: PASS');
