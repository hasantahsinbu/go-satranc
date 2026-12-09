// Phase 9 blindfold smoke: state machine, budget/cooldown, persistence and the
// incremental 64-square renderer invariant (stdlib-only node:vm).
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

function classList() {
  const set = new Set();
  return {
    add: name => set.add(name),
    remove: name => set.delete(name),
    contains: name => set.has(name),
    toggle: (name, force) => {
      const next = force === undefined ? !set.has(name) : !!force;
      if (next) set.add(name); else set.delete(name);
      return next;
    },
    forEach: fn => set.forEach(fn),
    get value() { return Array.from(set).join(' '); }
  };
}
function element(tag) {
  return {
    tagName: tag, children: [], parentNode: null, className: '', textContent: '',
    hidden: false, dataset: {}, style: {}, attributes: {}, classList: classList(),
    firstChild: null,
    appendChild(child) { const at = this.children.indexOf(child); if (at >= 0) this.children.splice(at, 1); this.children.push(child); child.parentNode = this; this.firstChild = this.children[0] || null; return child; },
    removeChild(child) { const at = this.children.indexOf(child); if (at >= 0) this.children.splice(at, 1); this.firstChild = this.children[0] || null; return child; },
    setAttribute(key, value) { this.attributes[key] = String(value); },
    getAttribute(key) { return Object.prototype.hasOwnProperty.call(this.attributes, key) ? this.attributes[key] : null; },
    querySelector() { return null; },
    querySelectorAll() { return []; }
  };
}

async function blindfoldState() {
  const store = new Map();
  const body = element('body');
  const doc = { body, documentElement: element('html'), getElementById: () => null };
  let now = 1000;
  let timerFn = null;
  const sandbox = {
    console,
    window: null,
    document: doc,
    setTimeout: fn => { timerFn = fn; return 1; },
    clearTimeout: () => { timerFn = null; }
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(read('web/core/blindfold.js'), sandbox, { filename: 'web/core/blindfold.js' });
  const options = {
    document: doc,
    now: () => now,
    storage: { get: k => store.get(k) || null, set: (k, v) => store.set(k, v) },
    setTimeout: fn => { timerFn = fn; return 1; },
    clearTimeout: () => { timerFn = null; },
    budget: 3,
    revealMs: 1500,
    cooldownMs: 2000
  };
  const b = sandbox.window.GSCore.blindfold.create(options);
  b.init();
  assert.equal(b.enabled, false, 'blindfold defaults off');
  assert.equal(body.classList.contains('blindfold'), false);
  b.setEnabled(true);
  assert.equal(store.get('blindfoldMode'), '1', 'setting persisted');
  assert.equal(body.classList.contains('blindfold'), true, 'body receives blindfold class');

  let result = b.peek();
  assert.equal(result.ok, true);
  assert.equal(result.remaining, 2);
  assert.equal(body.classList.contains('peek'), true, 'peek reveals glyphs');
  assert.equal(b.peek().reason, 'revealing', 'second peek during reveal is blocked');
  timerFn(); // 1.5s reveal ends
  assert.equal(body.classList.contains('peek'), false);
  now += 500;
  assert.equal(b.peek().reason, 'cooldown', 'cooldown blocks an immediate second peek');
  now += 1600;
  result = b.peek(); assert.equal(result.ok, true); timerFn();
  now += 2100;
  result = b.peek(); assert.equal(result.ok, true); assert.equal(result.remaining, 0); timerFn();
  now += 2100;
  assert.equal(b.peek().reason, 'empty', 'peek budget is capped at three');
  b.reset();
  assert.equal(b.remaining, 3, 'new game resets the peek budget');
  const b2 = sandbox.window.GSCore.blindfold.create(options);
  b2.init();
  assert.equal(b2.enabled, true, 'stored setting survives a reload');
  return sandbox;
}

async function incremental() {
  const host = element('div');
  const sandbox = {
    console, document: { createElement: element, createElementNS: (ns, tag) => element(tag) },
    window: null
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(read('web/board/render.js'), sandbox, { filename: 'web/board/render.js' });
  const board = sandbox.window.GSBoard;
  assert.ok(board && typeof board.renderSquares === 'function');
  board.renderSquares(host, new Array(64).fill(0), { orientation: 'w' });
  const first = board.squareNodes(host);
  assert.equal(first.length, 64, '64 square nodes rendered');
  assert.ok(first.every(node => node.dataset.sq), 'squares keep data-sq for pointer input');
  const flat = new Array(64).fill(0); flat[0] = 1;
  board.renderSquares(host, flat, { orientation: 'b', selected: 'a1', targets: ['a2'], lastMove: { from: 'e2', to: 'e4' } });
  const second = board.squareNodes(host);
  assert.equal(second.length, 64);
  for (let i = 0; i < 64; i++) assert.equal(first[i], second[i], 'blindfold never replaces square nodes');
  assert.equal(host.children.length, 8, 'host keeps exactly 8 row wrappers');
  assert.equal(new Set(second).size, 64, 'host keeps exactly 64 unique square cells');
}

(async () => {
  await blindfoldState();
  await incremental();
  const index = read('web/index.html');
  const analysis = read('web/analysis.html');
  const settings = read('web/settings.html');
  const css = read('web/shared.css');
  assert.ok(index.includes('id="playBlindfoldToggle"'), 'play toggle missing');
  assert.ok(index.includes('id="playPeekBtn"'), 'play peek control missing');
  assert.ok(index.includes('id="blindfoldMoves"'), 'algebraic move list missing');
  assert.ok(analysis.includes('id="analysisBlindfoldToggle"'), 'analysis toggle missing');
  assert.ok(analysis.includes('id="analysisPeekBtn"'), 'analysis peek control missing');
  assert.ok(settings.includes('id="blindfoldToggle"') && settings.includes('Körle oyna'), 'settings default toggle missing');
  assert.ok(css.includes('body.blindfold .board .piece-holder > *') && css.includes('body.blindfold.peek'), 'blindfold CSS missing');
  assert.ok(!/innerHTML\s*=\s*[^;]*blindfold/i.test(index + analysis), 'blindfold must not rebuild board markup');
  console.log('blindfold_smoke: PASS');
})().catch(err => { console.error(err); process.exit(1); });
