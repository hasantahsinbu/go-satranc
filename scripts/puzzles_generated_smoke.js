// Phase 9 puzzle source/generation UI smoke (stdlib-only static/VM checks).
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

const html = read('web/puzzles.html');
const shared = read('web/shared.js');
const review = read('web/review.js');
const css = read('web/shared.css');

assert.ok(html.includes('id="puzzleSource"'), 'source selector missing');
assert.ok(html.includes('value="all"') && html.includes('value="bank"') && html.includes('value="generated"'), 'source options missing');
assert.ok(html.includes('id="puzzleSourceBadge"'), 'source badge missing');
assert.ok(html.includes('id="puzzleMotif"'), 'motif selector missing');

assert.ok(shared.includes('/api/tactics/puzzles?source='), 'server puzzle source request missing');
assert.ok(shared.includes('&motif=') || shared.includes('\'&motif=\''), 'motif query missing');
assert.ok(shared.includes("fetch('/puzzles.json'"), 'offline/bank JSON fallback removed');
assert.ok(shared.includes('loadPuzzleSet'), 'filter reload helper missing');
assert.ok(shared.includes('puzzleLoadGeneration'), 'stale filter response guard missing');
assert.ok(shared.includes("params.get('source')"), 'puzzle page ignores ?source= deep link');
assert.ok(shared.includes('solvedPuzzleIds'), 'solved state is not preserved across filter reloads');
assert.ok(shared.includes('Maçtan üretildi'), 'generated badge text missing');
assert.ok(shared.includes('puzzleSourceBadge'), 'badge update missing');
assert.ok(shared.includes('source:p._source') || shared.includes("_source"), 'generated source normalization missing');
assert.ok(shared.includes('textContent'), 'puzzle text must be rendered with textContent');
assert.ok(!/badge\.innerHTML|promptText\.innerHTML/.test(shared), 'puzzle strings must never be innerHTML');

assert.ok(review.includes('/api/puzzles/generated?gameId='), 'generated puzzle polling missing');
assert.ok(review.includes('/puzzles?source=generated'), 'generated puzzle link missing');
assert.ok(review.includes('bulmaca üretildi'), 'review generated count status missing');
assert.ok(review.includes('gameReviewGenerated'), 'review generated host missing');
assert.ok(review.includes('setTimeout'), 'gentle retry polling missing');

assert.ok(css.includes('.source-badge'), 'generated badge styling missing');
assert.ok(css.includes('.puzzle-filter-row'), 'puzzle filter row styling missing');
assert.ok(css.includes('flex-wrap:wrap'), 'mobile filter wrapping missing');
console.log('puzzles_generated_smoke: PASS');
