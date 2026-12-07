// Phase 9 multi-chapter study notebook smoke (stdlib-only node:vm).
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
vm.runInContext(read('web/studies.js'), sandbox, { filename: 'web/studies.js' });
const S = sandbox.window.GSStudies;
assert.ok(S && typeof S.normalizeTree === 'function');

const study = S.emptyStudy('study-1', 'Açılış Çalışması');
const chapter1 = S.emptyChapter('ch-1', 'Bölüm 1');
const chapter2 = S.emptyChapter('ch-2', 'Bölüm 2');
study.chapters = [chapter1, chapter2];
assert.equal(study.chapters.length, 2, 'two chapters created');

// Mainline: 1.e4 e5, plus a side variation 2.Nf3 after 1.e4.
const e4 = S.newNode('e4', 1);
const e5 = S.newNode('e5', 2);
const nf3 = S.newNode('Nf3', 2);
assert.equal(S.attachMainline(chapter1.tree, null, e4), true);
assert.equal(S.attachMainline(chapter1.tree, e4, e5), true);
assert.equal(S.attachVariation(chapter1.tree, e4, nf3), true);
assert.equal(chapter1.tree[0], e4, 'first move is the mainline root');
assert.equal(e4.variations[0], e5, 'mainline continuation attached');
assert.equal(e4.sideVariations[0], nf3, 'side variation attached separately');

// Comment, NAG, arrow, highlight round-trip through serialize -> normalize.
e4.comment = 'Klasik merkez hamlesi.';
const nf3b = S.newNode('Nf3', 2);
S.addArrow(e4, 'e2', 'e4', 'orange');
S.addHighlight(e4, 'e4');
S.addHighlight(e4, 'd5');
S.toggleNag(e4, '!');
assert.equal(e4.arrows.length, 1);
assert.equal(e4.highlights.length, 2);
assert.ok(e4.nags.includes('!'));

const payload = S.chapterPayload(chapter1);
assert.equal(payload.startFen, S.START_FEN);
assert.equal(payload.tree[0].comment, 'Klasik merkez hamlesi.');
assert.equal(payload.tree[0].nags[0], '!');
assert.equal(payload.tree[0].arrows[0].from, 'e2');
assert.equal(payload.tree[0].highlights.length, 2);
assert.equal(payload.tree[0].variations[0].san, 'e5');
assert.equal(payload.tree[0].sideVariations[0].san, 'Nf3');
assert.ok(!('_ui' in payload.tree[0]), 'UI metadata stripped');

const reloaded = S.normalizeTree(payload.tree);
const reloadedE4 = reloaded[0];
assert.equal(reloadedE4.comment, 'Klasik merkez hamlesi.');
assert.deepEqual(Array.from(reloadedE4.nags), ['!']);
assert.equal(reloadedE4.arrows.length, 1);
assert.equal(reloadedE4.arrows[0].from, 'e2');
assert.equal(reloadedE4.arrows[0].to, 'e4');
assert.equal(reloadedE4.arrows[0].color, 'orange');
assert.deepEqual(Array.from(reloadedE4.highlights), ['e4', 'd5']);
assert.equal(S.countNodes(reloaded), 3, 'reload keeps mainline and variation nodes');

// SAN paths drive /api/analysis/move replay.
const parents = S.buildParentMap(reloaded);
const e5Reloaded = reloadedE4.variations[0];
const nf3Reloaded = reloadedE4.sideVariations[0];
assert.deepEqual(Array.from(S.sanPath(e5Reloaded, parents)), ['e4', 'e5']);
assert.deepEqual(Array.from(S.sanPath(nf3Reloaded, parents)), ['e4', 'Nf3']);

// Delete subtree removes the selected node and every child.
assert.equal(S.removeNode(reloaded, reloadedE4), true);
assert.equal(reloaded.length, 0, 'subtree deleted');
assert.equal(S.countNodes(reloaded), 0);

// Validation and caps.
assert.equal(S.isSquare('e4'), true);
assert.equal(S.isSquare('j9'), false);
assert.equal(S.validArrow('e2', 'e4'), true);
assert.equal(S.validArrow('e2', 'e2'), false);
assert.equal(S.normalizeSan('  Nf3  '), 'Nf3');
const capped = S.newNode('e4', 1);
for (let i = 0; i < 20; i++) S.addArrow(capped, 'e2', 'e4', 'orange');
assert.equal(capped.arrows.length, 16, 'arrow cap enforced');
for (let i = 0; i < 20; i++) S.addHighlight(capped, 'e4');
assert.equal(capped.highlights.length, 1, 'duplicate highlights collapse');
assert.equal(S.addArrow(capped, 'zz', 'e4'), false, 'invalid arrows rejected');
assert.equal(S.addHighlight(capped, 'zz'), false, 'invalid highlights rejected');

// XSS payloads stay plain strings; the controller must never innerHTML them.
chapter1.name = '<img src=x onerror=alert(1)>';
e4.comment = '"><script>alert(1)</script>';
const pageSrc = read('web/pages/studies.js');
const helperSrc = read('web/studies.js');
assert.ok(!/innerHTML\s*=/.test(pageSrc), 'study controller never assigns innerHTML');
assert.ok(!/innerHTML\s*=/.test(helperSrc), 'study helper never assigns innerHTML');
assert.ok(pageSrc.includes('textContent'), 'study controller renders user text with textContent');
assert.ok(pageSrc.includes('readOnly') && pageSrc.includes('disabled'), 'read-only mode disables editing');
assert.ok(pageSrc.includes('beforeunload'), 'unsaved-change prompt missing');

// Layout and tab contract.
const html = read('web/studies.html');
const css = read('web/shared.css');
for (const id of ['studiesList', 'studiesChapters', 'studiesBoard', 'studiesOverlay', 'studiesTree', 'studiesTabChapters', 'studiesTabBoard', 'studiesTabTree', 'studiesSaveBtn', 'studiesShareBtn', 'studiesShareLink', 'studiesStartFen', 'studiesPgn', 'studiesNodeComment', 'studiesArrowFrom', 'studiesArrowTo', 'studiesArrowColor', 'studiesHighlight']) {
  assert.ok(html.includes('id="' + id + '"'), 'missing study control ' + id);
}
assert.ok((html.match(/data-tab=/g) || []).length >= 3, 'three mobile tab panes missing');
assert.ok(html.includes('data-nag="!"') && html.includes('data-nag="?!"'), 'NAG buttons missing');
assert.ok(css.includes('@media (min-width:900px)') && css.includes('.studies-layout'), 'three-pane desktop layout missing');
assert.ok(css.includes('@media (max-width:899px)') && css.includes('.studies-pane.active'), 'mobile stacked tabs missing');
assert.ok(css.includes('min-height:44px'), '44px mobile targets missing');
assert.ok(css.includes('.studies-node'), 'tree styling missing');
console.log('studies_smoke: PASS');
