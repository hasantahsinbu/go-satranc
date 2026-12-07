// Phase 9 Live TV smoke: singleton EventSource, featured-null hiding, board
// rendering, sanitized moves and the exact spectator reaction allowlist.
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const root = path.resolve(__dirname, '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

function classList() {
  const set = new Set();
  return {
    add: n => set.add(n), remove: n => set.delete(n), contains: n => set.has(n),
    toggle: (n, force) => { const on = force === undefined ? !set.has(n) : !!force; on ? set.add(n) : set.delete(n); return on; }
  };
}
function element(id) {
  return {
    id, hidden: false, textContent: '', className: '', style: {}, dataset: {},
    attributes: {}, title: '', href: '', classList: classList(),
    children: [], listeners: {}, childElementCount: 0, firstChild: null,
    appendChild(child) { this.children.push(child); this.childElementCount = this.children.length; this.firstChild = this.children[0]; return child; },
    removeChild(child) { const at = this.children.indexOf(child); if (at >= 0) this.children.splice(at, 1); this.childElementCount = this.children.length; this.firstChild = this.children[0] || null; return child; },
    setAttribute(key, value) { this.attributes[key] = String(value); },
    getAttribute(key) { return this.attributes[key] === undefined ? null : this.attributes[key]; },
    removeAttribute(key) { delete this.attributes[key]; },
    addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); },
    querySelector() { return null; },
    querySelectorAll() { return []; },
    contains() { return true; },
    closest() { return null; },
    get offsetWidth() { return 10; }
  };
}

const elements = new Map();
const ids = ['tvContent', 'tvEmpty', 'tvBoard', 'tvCardBoard', 'tvWhiteName', 'tvWhiteRating', 'tvWhiteBerserk',
  'tvBlackName', 'tvBlackRating', 'tvBlackBerserk', 'tvWhiteClock', 'tvBlackClock', 'tvMoves', 'tvStatus',
  'tvStatusSide', 'tvSpectators', 'tvVariant', 'tvTimeControl', 'tvRoomLink', 'tvReactionBar', 'tvReactions',
  'tvLiveSummary', 'tvCard', 'tvCardWhite', 'tvCardBlack', 'tvCardClock', 'tvCardStatus', 'tvCardLink'];
ids.forEach(id => elements.set(id, element(id)));

let sourceCount = 0;
let closed = 0;
class FakeEventSource {
  constructor(url) { this.url = url; this.readyState = 1; this.listeners = {}; sourceCount++; }
  addEventListener(type, fn) { (this.listeners[type] = this.listeners[type] || []).push(fn); }
  close() { this.readyState = 2; closed++; }
}

const sandbox = {
  console,
  document: {
    body: { dataset: { page: 'tv' } },
    readyState: 'complete',
    getElementById: id => elements.get(id) || null,
    createElement: tag => element('created-' + tag),
    addEventListener() {}
  },
  Date,
  setTimeout,
  clearTimeout,
  EventSource: FakeEventSource,
  GSBoard: { renderSquares(host, board, opts) { host.dataset.rendered = String(board.length); host.dataset.orientation = opts.orientation; } },
  GS: { api: () => Promise.resolve({ ok: true, featured: null }), toast() {}, makePieceEl: p => element('piece-' + p) }
};
sandbox.window = sandbox;
sandbox.globalThis = sandbox;
sandbox.addEventListener = () => {};
vm.createContext(sandbox);
vm.runInContext(read('web/tv.js'), sandbox, { filename: 'web/tv.js' });
const GSTV = sandbox.window.GSTV;
assert.ok(GSTV, 'GSTV facade missing');

(async () => {
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(Array.from(GSTV.REACTIONS), ['🔥', '👏', '😱', '🤔', '👑'], 'exact reaction allowlist');
  assert.equal(GSTV.formatClock(65000), '1:05');
  assert.equal(GSTV.formatClock(3723000), '1:02:03');
  assert.equal(GSTV.isFeatured(null), false);
  assert.equal(GSTV.isFeatured({ roomId: 'r1' }), true);
  assert.equal(GSTV.reactionAllowed('🔥'), true);
  assert.equal(GSTV.reactionAllowed('💩'), false, 'unknown emoji rejected');
  assert.equal(sourceCount, 1, 'exactly one EventSource created');
  GSTV.connect();
  assert.equal(sourceCount, 1, 'connect is idempotent');

  GSTV.applySnapshot(null);
  assert.equal(elements.get('tvContent').hidden, true, 'featured null hides TV content');
  assert.equal(elements.get('tvCard').hidden, true, 'featured null hides the lobby card');
  assert.equal(elements.get('tvEmpty').hidden, false);

  const snapshot = {
    roomId: 'room-1', status: 'playing', variant: 'standard', timeControl: '3+0',
    white: { name: '<b>Beyaz</b>', rating: 1800, berserk: false },
    black: { name: 'Siyah', rating: 1700, berserk: true },
    fen: 'start', board: new Array(64).fill(0), turn: 'w',
    lastMove: { from: 'e2', to: 'e4', san: 'e4' },
    moves: ['e4', 'e5'], clocks: { white: 180000, black: 175000, active: 'w', running: true },
    spectatorCount: 3, status: 'playing'
  };
  GSTV.applySnapshot(snapshot);
  assert.equal(elements.get('tvContent').hidden, false);
  assert.equal(elements.get('tvCard').hidden, false);
  assert.equal(elements.get('tvWhiteName').textContent, '<b>Beyaz</b>', 'names are plain text');
  assert.equal(elements.get('tvCardWhite').textContent.includes('<b>'), true, 'card name is plain text');
  assert.equal(elements.get('tvMoves').children.length, 3, 'move numbers and SAN cells rendered');
  assert.equal(elements.get('tvBoard').dataset.rendered, '64');
  assert.equal(elements.get('tvCardBoard').dataset.rendered, '64');
  assert.equal(elements.get('tvWhiteBerserk').hidden, true);
  assert.equal(elements.get('tvBlackBerserk').hidden, false);
  assert.equal(elements.get('tvSpectators').textContent, '3 izleyici');

  GSTV.handleTick({ roomId: 'room-1', serverNow: Date.now() });
  GSTV.handleTick({ roomId: 'other', serverNow: Date.now() });
  const before = elements.get('tvReactions').childElementCount;
  GSTV.handleReaction({ emoji: '🔥', roomId: 'room-1', x: 0.5 });
  assert.equal(elements.get('tvReactions').childElementCount, before + 1, 'reaction burst rendered');
  GSTV.handleReaction({ emoji: 'nope', roomId: 'room-1', x: 0.5 });
  assert.equal(elements.get('tvReactions').childElementCount, before + 1, 'unknown burst ignored');
  GSTV.disconnect();
  assert.equal(closed, 1, 'pagehide disconnect closes the stream');

  const html = read('web/tv.html');
  const index = read('web/index.html');
  const css = read('web/shared.css');
  const src = read('web/tv.js');
  assert.ok(html.includes('id="tvReactions"') && html.includes('aria-live="polite"'), 'TV page overlay/summary missing');
  for (const emoji of ['🔥', '👏', '😱', '🤔', '👑']) assert.ok(html.includes('data-tv-emoji="' + emoji + '"'), 'missing reaction ' + emoji);
  assert.ok(index.includes('id="tvCard"') && index.includes('id="tvCardBoard"'), 'lobby TV card missing');
  assert.ok(src.includes("new EventSource('/api/tv/events')"), 'SSE endpoint missing');
  assert.ok(src.includes('tv_featured') && src.includes('tv_tick') && src.includes('tv_reaction'), 'TV events missing');
  assert.ok(src.includes('pagehide'), 'pagehide cleanup missing');
  assert.ok(!/innerHTML\s*=/.test(src), 'TV controller must not use innerHTML');
  assert.ok(css.includes('.tv-reaction-btn') && css.includes('min-height:44px'), '44px reaction targets missing');
  assert.ok(css.includes('.tv-reactions') && css.includes('pointer-events:none'), 'reaction overlay must not intercept board input');
  assert.ok(css.includes('prefers-reduced-motion'), 'reduced motion handling missing');
  console.log('tv_smoke: PASS');
})().catch(err => { console.error(err); process.exit(1); });
