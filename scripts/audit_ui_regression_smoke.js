// Forensic UI regression gate for defects reproduced in a real Chromium session.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const read=p=>fs.readFileSync(path.join(root,p),'utf8');
const shared=read('web/shared.js'), analysis=read('web/analysis.js'), css=read('web/shared.css');

// Evaluation requests must respect the server's 30/minute strict bucket and
// stop entirely once the current position has a completed deep evaluation.
assert.ok(shared.includes('pollEval:3000'),'evaluation polling is still aggressive');
assert.ok(shared.includes('state.evaluation.depth>0'),'completed evaluations are still re-polled');

// Private-room credentials are required by HTTP and both realtime transports.
assert.ok(shared.includes('function roomCredential(){ return spectatorId||seatToken||clientId||\'\'; }'),
  'missing central room credential selection');
assert.ok(shared.includes('clientId:roomCredential()'),'room POST still sends the public id');
assert.ok(shared.includes("'/stream?clientId='+encodeURIComponent(roomCredential())"),
  'direct SSE still sends the public id');
assert.ok(shared.includes("roomPost('ping').catch(()=>{})"),'background ping has an unhandled rejection');

// Pointer capture begins only after the drag threshold; capturing pointerdown
// retargets the compatibility click and breaks tap-to-move.
const playDown=shared.match(/if\(e\.pointerType==='mouse'&&e\.button!==0\) return;[\s\S]*?\n  \}\);/);
assert.ok(playDown&&!playDown[0].includes('setPointerCapture'),'play board captures plain taps');
assert.ok(shared.includes("dragState.moved=true;")&&shared.includes("boardEl.classList.add('dragging')")&&shared.includes("try{ boardEl.setPointerCapture"),
  'play board does not capture a real drag');
const analysisDown=analysis.match(/analysisBoard\.addEventListener\('pointerdown',[\s\S]*?\n    \}\);/);
assert.ok(analysisDown&&!analysisDown[0].includes('setPointerCapture'),'analysis board captures plain taps');
assert.ok(analysis.includes("analysisDrag.moved=true;")&&analysis.includes("try{ analysisBoard.setPointerCapture"),
  'analysis board does not capture a real drag');
for(const event of ['pointercancel','lostpointercapture']){
  assert.ok(analysis.includes(`addEventListener('${event}',cancelAnalysisDrag)`),`analysis ${event} leaves a ghost`);
}
assert.ok(analysis.includes("window.addEventListener('blur',cancelAnalysisDrag)"),'analysis blur is not cancelled');

// Match-start failure must leave a retryable control; chat delivery is
// idempotent, preserves drafts, follows scroll conditionally and persists
// preferences through the GS facade.
const start=shared.match(/on\('startMatchBtn',[\s\S]*?\n  \}\);/);
assert.ok(start&&start[0].includes('finally{')&&start[0].includes('roomPanel.hidden=false'),
  'match start failure can strand controls');
for(const token of ['const chatSeen=new Map()','m.id?\'id:\'+m.id','if(follow) log.scrollTop=log.scrollHeight',
                    'if(await sendChat(text',"storageGet=k=>window.GS"]){
  assert.ok(shared.includes(token),'missing chat regression guard: '+token);
}
assert.ok(analysis.includes('let coachWired=false;')&&analysis.includes('if(coachWired) return;'),
  'coach handlers are not idempotent');

// The FEN reset clears orientation before applying the server-assigned seat.
const fen=shared.match(/gameId=d\.gameId;[\s\S]*?applyState\(d\.state\);/);
assert.ok(fen&&fen[0].indexOf('APP.game.reset()')<fen[0].indexOf("orientation=d.state.playerColor"),
  'FEN initialization loses Black orientation');
assert.ok(css.includes('flex-wrap:wrap; row-gap:6px;')&&css.includes('overflow:visible; flex-wrap:wrap'),
  'narrow header badges can still be clipped');
assert.ok(shared.includes('showGame(); if(roomPanel) roomPanel.hidden=true;'),
  'puzzle initialization assumes the play-only room panel exists');
const puzzleInit=shared.match(/function initPuzzlesPage\(\)\{[\s\S]*?\n  \}/);
assert.ok(puzzleInit&&puzzleInit[0].includes('loadPuzzleSet')&&!puzzleInit[0].includes("toast('Puzzles unavailable offline')"),
  'puzzle DOM failures are still hidden behind an offline message');
assert.ok(shared.includes("const select=$('timeControl');\n    const id=select?select.value:'3+0';"),
  'timeControl assumes lobby-only elements exist');
const render=read('web/board/render.js');
assert.ok(render.includes("pc===0?'boş':board.pieceNameTr(pc)"),
  'empty squares must be labelled boş, pieces by their Turkish name');
assert.ok(render.includes("setAttribute('aria-label','Satranç tahtası')"),'board label must be Turkish');
assert.ok(render.includes("indexOf('anno-arrow')"),'drawArrows must not erase drawSquares annotations (hint bug)');
for(const [file,label] of [['web/pages/lessons.js','lessons'],['web/pages/articles.js','articles'],
                            ['web/pages/studio.js','studio'],['web/pages/leaderboard.js','leaderboard']]){
  assert.ok(read(file).includes('const api=(p,body)=>'),label+' page api wrapper drops request bodies');
}
const studio=read('web/pages/studio.js');
for(const token of ['n.san','node.variations','el.dataset.sq','classList.toggle(\'highlight\'']){
  assert.ok(studio.includes(token),'studio tree/highlight regression: '+token);
}
assert.ok(read('web/articles.html').includes('id="articleModeration"'),'moderation view is unreachable');
assert.ok(read('web/editor.html').includes('id="promoModal"'),'editor games cannot promote');
assert.ok(shared.includes('applyState(rs.game);')&&!shared.includes('state=rs.game;\n      applyState(rs.game);'),
  'room state is assigned before the move-count comparison');
assert.ok(read('web/index.html').includes('id="lobbyList"'),'public lobby has no container');
console.log('audit_ui_regression_smoke: PASS');
