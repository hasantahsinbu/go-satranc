// V30-25: stdlib-only DOM/markup smoke for the coach panel.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const html=fs.readFileSync(path.join(root,'web/analysis.html'),'utf8');
const js=fs.readFileSync(path.join(root,'web/analysis.js'),'utf8');
for(const id of ['coachThreatsBtn','coachRefutationBtn','coachTurningBtn','coachPanel','coachOutput','coachArrows']){
  assert.ok(html.includes('id="'+id+'"'),'missing coach control '+id);
}
for(const route of ['/api/coach/threats','/api/coach/refutation','/api/coach/turning-points']){
  assert.ok(js.includes(route),'coach UI does not call '+route);
}
for(const label of ['Tehditler','Karşılık','Dönüm Noktaları','Koç Paneli','Tahmini']){
  assert.ok(html.includes(label)||js.includes(label),'missing Turkish label '+label);
}
for(const bad of ['Threats','Refutation','Turning points']){
  assert.ok(!html.includes('>'+bad+'<'),'untranslated coach label '+bad);
}
assert.ok(html.includes('aria-label="Tehdit oklarını göster"'),'coach control not accessible');
console.log('coach_dom_smoke: PASS');
