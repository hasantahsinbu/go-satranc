// stdlib-only VM smoke test: every page controller must register a callable
// GSPages entry and survive being invoked with a minimal fake DOM.
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');

const root = path.resolve(__dirname, '..');
const pagesDir = path.join(root, 'web', 'pages');
const expected = [
  'play', 'analysis', 'puzzles', 'endgame', 'tournaments',
  'editor', 'archive', 'account', 'settings', 'export', 'lessons', 'explorer', 'leaderboard', 'studio', 'articles',
  'battle', 'simul', 'openings', 'tv', 'coordinates', 'studies',
  'variant-maker', 'lan', 'leagues', 'scanner', 'report', 'puzzle-studio',
];

const initNames = {
  play: 'initPlayPage', analysis: 'initAnalysisPage', puzzles: 'initPuzzlesPage',
  endgame: 'initEndgamePage', tournaments: 'initTournamentsPage', editor: 'initEditorPage',
  archive: 'initArchivePage', account: 'initAccountPage', settings: 'initSettingsPage',
  export: 'initExportPage', lessons: 'initLessonsPage', explorer: 'initExplorerPage', leaderboard: 'initLeaderboardPage', studio: 'initStudioPage', articles: 'initArticlesPage',
  battle: 'initBattlePage', simul: 'initSimulPage', openings: 'initOpeningsPage',
  tv: 'initTVPage', coordinates: 'initCoordinatesPage', studies: 'initStudiesPage',
};

const files = fs.readdirSync(pagesDir).filter(f => f.endsWith('.js')).sort();
assert.deepEqual(files.map(f => path.basename(f, '.js')).sort(), expected.slice().sort(),
  'page controller set changed');

function makeElement(id) {
  return {
    id, hidden: false, textContent: '', innerHTML: '', value: '', style: {}, children: [],
    addEventListener() {}, appendChild() {}, append() {}, setAttribute() {},
    querySelector() { return null; }, querySelectorAll() { return []; },
    classList: { add() {}, remove() {}, toggle() {} },
    dataset: {}, files: [], width: 0, height: 0, src: '', srcObject: null,
    getContext() { return { drawImage() {} }; }, toBlob() {}, play() { return Promise.resolve(); },
    focus() {}, remove() {},
  };
}

for (const page of expected) {
  const listeners = {};
  const elements = new Map();
  const GS = {};
  for (const name of Object.values(initNames)) GS[name] = () => undefined;
  GS.api = () => Promise.resolve({ ok: false });
  const location = { href: '/', origin: 'http://localhost', search: '' };
  const window = {
    GS, location,
    addEventListener(type, fn) { listeners[type] = fn; },
    dispatchEvent() { return true; },
  };
  window.window = window;
  window.GSBoardCustom = { toFEN: () => '8/8/8/8/8/8/8/8 w - - 0 1', parseFEN: () => Array.from({ length: 8 }, () => Array(8).fill('')), render() {} };
  const document = {
    body: { dataset: { page } },
    readyState: 'complete',
    getElementById(id) { if (!elements.has(id)) elements.set(id, makeElement(id)); return elements.get(id); },
    querySelector() { return null; }, querySelectorAll() { return []; },
    createElement: () => makeElement('dynamic'),
    addEventListener() {}, documentElement: makeElement('html'),
  };
  const sandbox = {
    window, document, console, setTimeout, clearTimeout, setInterval, clearInterval,
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    indexedDB: undefined,
    navigator: { clipboard: { writeText: () => Promise.resolve() }, mediaDevices: undefined },
    Promise, URLSearchParams, URL, FormData: class { append() {} },
    fetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve({}) }),
    confirm: () => false, location,
  };
  sandbox.globalThis = sandbox;
  vm.createContext(sandbox);

  const shell = fs.readFileSync(path.join(root, 'web', 'shared-shell.js'), 'utf8');
  vm.runInContext(shell, sandbox, { filename: 'web/shared-shell.js' });
  const shellHost = elements.get('sharedShell');
  assert.ok(shellHost && shellHost.innerHTML.includes('topNav'), `${page}: shell not rendered`);

  const file = path.join(pagesDir, page + '.js');
  vm.runInContext(fs.readFileSync(file, 'utf8'), sandbox, { filename: 'web/pages/' + page + '.js' });

  const registry = window.GSPages;
  assert.ok(registry && typeof registry[page] === 'function', `${page}: no GSPages.${page} registered`);
  assert.doesNotThrow(() => registry[page](), `${page}: controller threw when invoked`);
}

// Repertoire practice: the hint arrow gate is present, and the server enforces
// the same rule (TestSpacedRepetitionQueueAndHint). No DOM is needed here.
{
  const src=fs.readFileSync(path.join(root,'web','repertoire.js'),'utf8');
  assert.match(src,/if\(attempts===0\)\{[^}]*önce/, 'hint gate before first attempt missing');
  assert.match(src,/requestHint:requestHint/, 'hint action not exported');
  assert.match(src,/mistakeQueue\.length>maxMistakeQueue/, 'mistake queue is not bounded');
  assert.match(src,/core\.storage\.repertoire/, 'IndexedDB cache helper missing');
  console.log('repertoire practice gate: PASS');
}

console.log('page smoke: PASS (' + expected.length + ' controllers)');
