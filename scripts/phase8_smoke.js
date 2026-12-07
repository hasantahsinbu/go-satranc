#!/usr/bin/env node
'use strict';
const fs=require('fs');
const path=require('path');
const root=path.resolve(__dirname,'..');
function read(p){return fs.readFileSync(path.join(root,p),'utf8');}
let failures=0;
function ok(cond,msg){ if(!cond){console.error('FAIL: '+msg);failures++;} }
const manifest=JSON.parse(read('web/manifest.json'));
ok(manifest.display==='standalone','manifest display');
ok(Array.isArray(manifest.icons)&&manifest.icons.length>=3,'manifest icons');
for(const icon of manifest.icons.filter(i=>i.src.startsWith('/icons/'))){
  const p=path.join(root,'web',icon.src.replace(/^\//,''));
  ok(fs.existsSync(p),'icon exists '+icon.src);
}
ok(Array.isArray(manifest.shortcuts)&&manifest.shortcuts.length>=2,'manifest shortcuts');
for(const file of ['web/index.html','web/battle.html','web/simul.html','web/openings.html']){
  const html=read(file);
  ok(html.includes('rel="manifest"'),file+' manifest link');
  for(const m of html.matchAll(/<script[^>]*src="(\/[^"]+)"/g)){
    const u=m[1].split('?')[0];
    ok(fs.existsSync(path.join(root,'web',u.replace(/^\//,''))),file+' script '+u);
  }
}
const sw=read('web/sw.js');
for(const token of ['install','activate','fetch','assets-manifest.json','precache asset failed']) ok(sw.includes(token),'sw token '+token);
const shared=read('web/shared.js');
for(const token of ['crazyhouse','pocketSelected','sendDrop','fairPlayPanel']) ok(shared.includes(token),'shared token '+token);
for(const [file,tokens] of [['web/battle.js',['/api/battle/events','/api/battle/answer']],['web/simul.js',['/api/simul/events','/api/simul/move']],['web/opening-drill.js',['/api/openings/drills']]]) for(const token of tokens) ok(read(file).includes(token),file+' token '+token);
const rs=read('internal/server/handlers.go');
for(const token of ['/api/battle/create','/api/simul/create','/api/tablebase/probe','/api/openings/drills','/fairplay','/telemetry']) ok(rs.includes(token),'route '+token);
if(failures){process.exit(1);}console.log('phase8 smoke: OK');
