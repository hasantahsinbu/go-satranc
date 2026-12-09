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
for (const text of ['3 dakika', '5 dakika', 'Hayatta Kalma (3 hak)', 'Bulmaca Yarışı tamamlandı', 'puan']) {
  assert.ok(puzzles.includes(text) || shared.includes(text), `missing Turkish copy: ${text}`);
}
for (const english of ['Puzzle Rush ended', 'Rush Score', 'Survival Mode']) {
  assert.ok(!puzzles.includes(english) && !shared.includes(english), `untranslated literal: ${english}`);
}
assert.ok(puzzles.includes('id="rushDuration"'), 'duration selector missing');
assert.ok(puzzles.includes('id="puzzleSurvivalBtn"'), 'survival control missing');
assert.ok(shared.includes('const evidence={fen:puzzle.currentFen,from:from,to:to,promo'), 'pre-move proof is not captured');
for (const field of ['fen:evidence.fen', 'from:evidence.from', 'to:evidence.to', 'promo:evidence.promo']) {
  assert.ok(shared.includes(field), 'Rush event missing proof field '+field);
}
assert.ok(shared.includes("reportRushEvent('solved',true,evidence)"), 'solved proof not forwarded');
assert.ok(shared.includes("reportRushEvent('failed',false,evidence)"), 'failed proof not forwarded');
assert.ok(shared.indexOf('const evidence={fen:puzzle.currentFen') < shared.indexOf('puzzle.currentFen=d.nextFen'), 'proof is captured after advancing FEN');
assert.ok(!shared.includes("clientId:safeStorageGet('gs-client')"), 'shared guest identity is still forced');
assert.ok(shared.includes('if(!run||run.ending) return'), 'finish has no in-flight guard');
assert.ok(shared.includes('if(rushStarting||puzzleRush) return'), 'start has no in-flight/active-run guard');
assert.ok(shared.includes('puzzleRush!==run'), 'stale run responses are not rejected');
assert.ok(shared.includes("puzzleRush.mode==='survival'"), 'survival has no distinct unlimited rendering');
assert.ok(!shared.includes('duration:duration||RUSH_SECONDS'), 'survival still inherits a wall-clock deadline');
assert.ok(shared.includes("guardedButton($('puzzleRushBtn')"), 'Rush start button is not in-flight locked');
assert.ok(shared.includes("guardedButton($('puzzleSurvivalBtn')"), 'Survival start button is not in-flight locked');
assert.ok(handlers.includes('authorizeRushSession'), 'Rush routes lack owner authorization');
console.log('rush_studio_smoke: PASS (proof, ownership, generation, survival)');
