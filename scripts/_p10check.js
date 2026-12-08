// Shared read-only helper for Phase 10 static smoke checks. No dependencies.
const fs=require('fs');
const path=require('path');
function read(p){return fs.readFileSync(path.join(__dirname,'..',p),'utf8');}
function has(p,s){const b=read(p);if(!b.includes(s))throw new Error(p+' missing '+JSON.stringify(s));}
function hasAll(p,list){for(const s of list)has(p,s);}
function exists(p){if(!fs.existsSync(path.join(__dirname,'..',p)))throw new Error(p+' missing');}
function ok(name){console.log('ok '+name);process.exit(0);}
module.exports={read,has,hasAll,exists,ok};
