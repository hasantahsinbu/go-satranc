// Mission 4 (M4-04): ten-step Difficulty slider + live PATCH wiring smoke.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const read=p=>fs.readFileSync(path.join(root,p),'utf8');
const html=read('web/index.html'), js=read('web/core/difficulty.js'),
      css=read('web/shared.css'), shared=read('web/shared.js'),
      server=read('internal/server/web.go'), api=read('internal/server/difficulty.go');

assert.ok(html.includes('id="difficultySlider"'),'lobby slider missing');
assert.ok(html.includes('id="liveDifficultySlider"'),'in-game slider missing');
assert.ok(html.includes('role="slider"') && html.includes('aria-valuemin="1"') &&
          html.includes('aria-valuemax="10"'),'ARIA slider semantics missing');
const select=html.match(/<select id="difficulty"[\s\S]*?<\/select>/);
assert.ok(select,'hidden difficulty select missing');
assert.equal((select[0].match(/<option /g)||[]).length,10,'select must expose exactly ten levels');
for(const fn of ['pointerdown','pointermove','pointerup','pointercancel','lostpointercapture',
                 'setPointerCapture','ArrowRight','ArrowLeft','Home','End']){
  assert.ok(js.includes(fn),'slider missing '+fn);
}
assert.ok(js.includes("new Event('input'"),'live input event missing');
assert.ok(js.includes("new Event('change'"),'final change event missing');
assert.ok(js.includes('updateLobby,updateLobby'),'lobby value and readout must update on input');
assert.ok(css.includes('touch-action:none'),'gesture suppression missing from slider surface');
assert.ok(js.includes("method:'PATCH'"),'live difficulty PATCH not wired');
assert.ok(shared.includes('window.GSDifficulty') && shared.includes('opts.method'),
          'shared.js not integrated with slider');
assert.ok(server.includes('core/difficulty.js'),'slider module not embedded by server');
assert.ok(api.includes('handleSetDifficulty'),'PATCH handler missing');
console.log('difficulty_smoke: PASS');
