// V40-47: archive filter smoke (stdlib only).
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const html=fs.readFileSync(path.join(root,'web/archive.html'),'utf8');
const js=fs.readFileSync(path.join(root,'web/shared.js'),'utf8');
for(const id of ['archiveVariant','archiveResult','archiveTime','archiveEco','archiveDate','archiveFilterBtn']){
  assert.ok(html.includes('id="'+id+'"'),'missing archive filter '+id);
}
assert.ok(js.includes('GSArchiveFilters'),'archive filter facade missing');
assert.ok(js.includes('/api/export?format=json'),'archive filters do not refresh from server');
for(const label of ['Varyant','Sonuç','Süre','ECO','Tarih','Filtrele']){
  assert.ok(html.includes(label),'missing Turkish filter label '+label);
}
console.log('archive_filter_smoke: PASS');
