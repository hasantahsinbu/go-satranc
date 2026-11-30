// V30-36/37/39: theme, embedded piece set and cross-tab settings smoke.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const read=p=>fs.readFileSync(path.join(root,p),'utf8');
const css=read('web/shared.css'), shared=read('web/shared.js'), events=read('web/core/events.js');
assert.ok(css.includes('--board-light')&&css.includes('--board-dark'),'board CSS variables missing');
assert.ok(shared.includes("indexedDB.open('go-satranc-theme',5)"),'IDB v5 migration missing');
assert.ok(shared.includes('puzzleRush\')')||shared.includes("'puzzleRush'"),'puzzleRush store missing');
assert.ok(events.includes('publishSettings')&&events.includes('subscribeSettings'),'cross-tab settings events missing');
assert.ok(shared.includes('id="pieceSetSelect"')||read('web/settings.html').includes('id="pieceSetSelect"'),'piece set picker missing');
console.log('theme_smoke: PASS');
