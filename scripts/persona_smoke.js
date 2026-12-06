// Persona lobby persistence and creation-payload regression.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const source=fs.readFileSync('web/shared.js','utf8');
const block=source.slice(source.indexOf('function settings()'),source.indexOf('async function api'));
const stored={};let listener=null;
const options=['balanced','aggressive','positional','human_club'].map(value=>({value}));
const elements={side:{value:'white'},difficulty:{value:'7'},variant:{value:'standard'},persona:{value:'balanced',options,addEventListener:(type,fn)=>{listener=fn;}}};
const sandbox={timeControl:()=>({timeControl:'casual',baseSeconds:0,incrementSeconds:0}),$:id=>elements[id],safeStorageGet:key=>stored[key]||null,safeStorageSet:(key,value)=>{stored[key]=value;}};
vm.createContext(sandbox);vm.runInContext(block,sandbox);
elements.persona.value='human_club';listener();
const result=vm.runInContext('settings()',sandbox);
assert.equal(result.persona,'human_club');assert.equal(result.difficulty,'7');assert.equal(stored['satranc-persona'],'human_club');
for(const token of ['Persona      string','PersonaName  string'])assert.ok(fs.readFileSync('internal/server/dto.go','utf8').includes(token));
console.log('persona smoke: PASS');
