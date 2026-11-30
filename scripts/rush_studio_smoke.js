// V30-10: stdlib-only smoke for the Rush/Survival/Studio journeys. Validates
// that the client defers to the server contract and that all new UI copy is
// Turkish. No browser or external dependency is required.
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');

const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');
const shared = read('web/shared.js');
const puzzles = read('web/puzzles.html');
const handlers = read('internal/server/handlers.go') + read('internal/server/rush_handlers.go');
const scoring = read('internal/server/rush_scoring.go');

for (const route of ['/api/rush/start', '/api/rush/event', '/api/rush/finish', '/api/rush/state']) {
  assert.ok(handlers.includes(route), `missing authoritative route ${route}`);
}
assert.ok(scoring.includes('min(streak, rushStreakCap)'), 'scoring formula changed');
assert.ok(shared.includes("api('/api/rush/start'"), 'client does not start a server session');
assert.ok(shared.includes("api('/api/rush/finish'"), 'client does not fetch the server verdict');
assert.ok(shared.includes("api('/api/rush/event'"), 'client does not report verified events');
assert.ok(!shared.includes('puzzleRush.score+='), 'client still computes its own score');
for (const text of ['3 dakika', '5 dakika', 'Hayatta Kalma (3 hak)', 'Puzzle Rush tamamlandı', 'puan']) {
  assert.ok(puzzles.includes(text) || shared.includes(text), `missing Turkish copy: ${text}`);
}
for (const english of ['Puzzle Rush ended', 'Rush Score', 'Survival Mode']) {
  assert.ok(!puzzles.includes(english) && !shared.includes(english), `untranslated literal: ${english}`);
}
assert.ok(puzzles.includes('id="rushDuration"'), 'duration selector missing');
assert.ok(puzzles.includes('id="puzzleSurvivalBtn"'), 'survival control missing');
console.log('rush_studio_smoke: PASS');
