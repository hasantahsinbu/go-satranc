// Phase 9 Polyglot book UI smoke (stdlib-only static checks).
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

const openings = read('web/openings.html');
const analysis = read('web/analysis.html');
const js = read('web/openings.js');
const css = read('web/shared.css');

for (const id of ['openingBookCard', 'openingBookMeta', 'openingBookBody']) {
  assert.ok(openings.includes('id="' + id + '"'), 'openings book panel missing ' + id);
}
for (const id of ['analysisBook', 'analysisBookMeta', 'analysisBookBody']) {
  assert.ok(analysis.includes('id="' + id + '"'), 'analysis book panel missing ' + id);
}
assert.ok(js.includes('renderBook'), 'book renderer missing');
assert.ok(js.includes('data.book'), 'lookup book object not consumed');
assert.ok(js.includes('book.moves'), 'weighted moves missing');
assert.ok(js.includes('book.entries'), 'entry count missing');
assert.ok(js.includes('book.source'), 'book source missing');
assert.ok(js.includes('book-track') && js.includes('book-fill'), 'weighted move bars missing');
assert.ok(js.includes('probability'), 'probability weights missing');
assert.ok(js.includes('card.hidden=!found'), 'book card does not hide when no entry');
assert.ok(js.includes('textContent'), 'book labels must be textContent');
assert.ok(!/innerHTML\s*=\s*[^;]*(book|move\.san|data\.name)/.test(js), 'book user text must not be innerHTML');
assert.ok(css.includes('.book-row') && css.includes('.book-fill'), 'book bar styling missing');
assert.ok(css.includes('@media (max-width:520px)') && css.includes('.book-uci{display:none}'), 'mobile book layout missing');
console.log('polyglot_ui_smoke: PASS');
