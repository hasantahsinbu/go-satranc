// V40-14: studio, PNG and persistence regression (stdlib-only static/VM gate).
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const read=p=>fs.readFileSync(path.join(root,p),'utf8');
const html=read('web/studio.html'), js=read('web/pages/studio.js');
for(const id of ['studioPgn','studioFen','studioBoard','studioTree','studioCanvas','studioPngBtn','studioClipboardPngBtn','studioAnalyzeBtn','studioCopyPgnBtn','studioCopyFenBtn']){
  assert.ok(html.includes('id="'+id+'"'),'missing studio control '+id);
}
for(const route of ['/api/studio/parse','/api/analysis/save','/api/analysis/list']){
  assert.ok(js.includes(route)||read('internal/server/handlers.go').includes(route),'missing route '+route);
}
assert.ok(js.includes('canvas.getContext(\'2d\')')||js.includes("getContext('2d')"),'PNG exporter missing');
assert.ok(js.includes('toBlob'),'PNG blob export missing');
assert.ok(js.includes('ClipboardItem'),'clipboard image handoff missing');
for(const tr of ['Analiz ve Diyagram Atölyesi','İçe Aktar','PGN Kopyala','FEN Kopyala','PNG İndir','Analiz Tahtasında Aç','Hamle ağacı']){
  assert.ok(html.includes(tr),'missing Turkish label '+tr);
}
for(const en of ['Import','Copy PGN','Download PNG','Open in analysis']){
  assert.ok(!html.includes('>'+en+'<'),'untranslated label '+en);
}
assert.ok(html.includes('aria-label'),'studio lacks accessible labels');
console.log('studio_smoke: PASS');
