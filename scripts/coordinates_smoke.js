// Phase 9 coordinate trainer smoke (stdlib-only node:vm).
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

const sandbox = { console };
sandbox.window = sandbox;
sandbox.globalThis = sandbox;
vm.createContext(sandbox);
vm.runInContext(read('web/coordinates.js'), sandbox, { filename: 'web/coordinates.js' });
const C = sandbox.window.GSCoordinates;
assert.ok(C && typeof C.pickTarget === 'function');
assert.equal(C.SQUARES.length, 64);
assert.equal(C.DURATION_MS, 30000);

// Target selection never repeats the previous square, even with a constant RNG.
for (let i = 0; i < 64; i++) {
  const previous = C.SQUARES[i];
  const next = C.pickTarget(previous, () => 0);
  assert.notEqual(next, previous, 'target must advance');
  assert.ok(C.SQUARES.includes(next), 'target is a real square');
}
let seed = 12345;
const rng = () => { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; };
const seen = new Set();
for (let i = 0; i < 500; i++) seen.add(C.pickTarget(C.SQUARES[i % 64], rng));
assert.ok(seen.size > 20, 'picker covers the board');

// Pure scoring: correct hits add reaction time, wrong taps do not advance.
let state = C.newState(1000, 'w');
state.target = 'e4';
state = C.scoreAttempt(state, 'e4', 1250);
assert.equal(state.hits, 1);
assert.equal(state.misses, 0);
assert.equal(state.totalMs, 250);
assert.equal(state.lastReaction, 250);
state.target = 'd5';
state = C.scoreAttempt(state, 'a1', 1500);
assert.equal(state.hits, 1);
assert.equal(state.misses, 1);
assert.equal(state.attempts, 2);
assert.equal(state.target, 'd5', 'wrong tap leaves target untouched');
state.target = 'd5';
state = C.scoreAttempt(state, 'd5', 1750);
assert.equal(state.hits, 2);
assert.equal(state.totalMs, 750);
assert.equal(state.lastCorrect, true);

const result = C.finalize(state, 5000);
assert.equal(result.score, 2);
assert.equal(result.accuracy, 66.7);
assert.equal(result.avgMs, 375);
assert.equal(C.finalize(state).elapsedMs, 30000, 'finalize(state) uses the hard deadline');
assert.equal(result.hits, 2);
assert.equal(result.misses, 1);

const fresh = C.newState(0, 'b');
assert.equal(C.timeLeft(fresh, 0), 30000);
assert.equal(C.timeLeft(fresh, 15000), 15000);
assert.equal(C.timeLeft(fresh, 31000), 0, 'deadline clamps to zero');
const late = C.scoreAttempt(fresh, C.SQUARES[0], 30001);
assert.equal(late.late, true, 'attempts after the deadline are rejected');
assert.equal(C.finalize(C.newState(0, 'w'), 30000).accuracy, 0);

// Storage keys and malformed-value fallback.
assert.equal(C.storageKey('w'), 'coordinates.best.w');
assert.equal(C.storageKey('b'), 'coordinates.best.b');
assert.equal(C.parseBest(null), 0);
assert.equal(C.parseBest('garbage'), 0);
assert.equal(C.parseBest('-4'), 0);
assert.equal(C.parseBest('17'), 17);

const html = read('web/coordinates.html');
const page = read('web/pages/coordinates.js');
for (const id of ['coordBoard', 'coordTimer', 'coordTarget', 'coordStartBtn', 'coordOrientation', 'coordScore', 'coordAccuracy', 'coordAvg', 'coordBest', 'coordLast', 'coordStatus']) {
  assert.ok(html.includes('id="' + id + '"'), 'missing coordinate control ' + id);
}
assert.ok(page.includes('pagehide'), 'timer cleanup on pagehide missing');
assert.ok(page.includes('setInterval') && page.includes('clearInterval'), 'countdown interval missing');
assert.ok(page.includes('30000') || page.includes('DURATION_MS'), 'thirty-second deadline missing');
const css = read('web/shared.css');
assert.ok(css.includes('#coordBoard .coord-wrong'), 'wrong-tap flash style missing');
assert.ok(css.includes('.coord-target-label'), 'target label style missing');
console.log('coordinates_smoke: PASS');
