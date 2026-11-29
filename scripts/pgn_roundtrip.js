// stdlib-only VM smoke test for the frontend PGN helper and the editor ->
// analysis PGN handoff. No browser or external JS runtime dependency.
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');

const root = path.resolve(__dirname, '..');
const shared = fs.readFileSync(path.join(root, 'web', 'shared.js'), 'utf8');

// pgnStartFen is the single frontend reader of the [FEN "..."] tag. Run the
// real function source in a VM rather than reimplementing it here.
const marker = '  function pgnStartFen(pgn){';
const start = shared.indexOf(marker);
assert.ok(start >= 0, 'pgnStartFen not found in web/shared.js');
const end = shared.indexOf('\n  }', start);
assert.ok(end > start, 'pgnStartFen body not found');
const source = shared.slice(start, end + 4);

const sandbox = { String, RegExp };
vm.createContext(sandbox);
vm.runInContext(source + '\nresult = pgnStartFen;', sandbox);
const pgnStartFen = sandbox.result;
assert.equal(typeof pgnStartFen, 'function', 'pgnStartFen did not evaluate to a function');

const startFen = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const pgn = [
  '[Event "Round trip"]',
  '[Site "Chrome"]',
  '[FEN "' + startFen + '"]',
  '',
  '1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 *',
].join('\n');
assert.equal(pgnStartFen(pgn), startFen, 'FEN tag was not read back');
assert.equal(pgnStartFen('1. e4 e5 *'), '', 'missing FEN tag should yield an empty string');
assert.equal(pgnStartFen(''), '', 'empty PGN should yield an empty string');

// Round-trip the editor -> analysis handoff through a fake sessionStorage,
// preserving both the FEN tag and the move tail verbatim.
const store = new Map();
const sessionStorage = {
  getItem: k => (store.has(k) ? store.get(k) : null),
  setItem: (k, v) => store.set(k, String(v)),
  removeItem: k => store.delete(k),
};
const handoff = {
  moves: ['e2e4', 'e7e5', 'g1f3'], variant: 'standard',
  startFen: pgnStartFen(pgn), pgn, whiteName: 'White', blackName: 'Black',
};
sessionStorage.setItem('pendingAnalysisGame', JSON.stringify(handoff));
const restored = JSON.parse(sessionStorage.getItem('pendingAnalysisGame'));
assert.deepEqual(restored, handoff, 'PGN handoff did not survive the storage round trip');
assert.equal(pgnStartFen(restored.pgn), startFen, 'FEN tag lost after round trip');
assert.ok(restored.pgn.endsWith('3. Bb5 a6 *'), 'move tail lost after round trip');

console.log('pgn roundtrip smoke: PASS');
