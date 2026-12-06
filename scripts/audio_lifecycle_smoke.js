// Web Audio gesture/master-volume/lifecycle tests with a deterministic fake context.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const source=fs.readFileSync('web/shared.js','utf8');
const functions=source.slice(source.indexOf('function syncAudioGain'),source.indexOf('function haptic'));
let contexts=0,oscillators=0;
const param=()=>({value:0,setTargetAtTime(v){this.value=v;},setValueAtTime(v){this.value=v;},exponentialRampToValueAtTime(v){this.value=v;}});
function node(kind){return {kind,gain:param(),frequency:param(),Q:param(),connect(target){this.target=target;return target;},disconnect(){this.disconnected=true;},start(){this.started=true;},stop(){this.stopped=true;if(this.onended)this.onended();},set type(v){this._type=v;},get type(){return this._type;}};}
class FakeContext{
  constructor(){contexts++;this.currentTime=0;this.sampleRate=1000;this.state='running';this.destination=node('destination');}
  createGain(){return node('gain');}createOscillator(){oscillators++;return node('oscillator');}
  createBiquadFilter(){return node('filter');}createBuffer(){return {getChannelData:()=>new Float32Array(100)};}
  createBufferSource(){return node('buffer');}resume(){this.state='running';return Promise.resolve();}close(){this.state='closed';return Promise.resolve();}
}
const appearance={muted:false,masterVolume:70,soundPreset:'classic'};
const pack={id:'classic',tones:[180,260],type:'triangle',noiseFreq:1500,noiseQ:.8,noiseGain:.13,bodyGain:.16,decay:.14,tick:[520,.04]};
const listeners={};
const sandbox={appearance,audioCtx:null,audioMaster:null,audioUnlocked:false,
  window:{AudioContext:FakeContext},document:{addEventListener:(type,fn)=>{listeners[type]=fn;}},
  packById:()=>pack,console,setTimeout:fn=>{fn();},Math};
vm.createContext(sandbox);vm.runInContext('let audioCtx=null,audioMaster=null,audioUnlocked=false;\n'+functions,sandbox);
vm.runInContext("sound('move')",sandbox);
assert.equal(contexts,0,'network-style cue created AudioContext before a gesture');
assert.equal(vm.runInContext('audioUnlocked',sandbox),false);
listeners.pointerdown();
assert.equal(contexts,1);assert.equal(vm.runInContext('audioUnlocked',sandbox),true);
appearance.muted=true;vm.runInContext('syncAudioGain()',sandbox);
assert.equal(vm.runInContext('audioMaster.gain.value',sandbox),0);
vm.runInContext("playPreview('classic')",sandbox);
assert.equal(contexts,1,'preview created a second context');assert.equal(oscillators,0,'muted preview produced tones');
appearance.muted=false;appearance.masterVolume=25;vm.runInContext("syncAudioGain();sound('move')",sandbox);
assert.equal(vm.runInContext('audioMaster.gain.value',sandbox),.25);assert.ok(oscillators>0);
for(const token of ["activeLocal=clockRef.active===local",'!document.hidden','if(!hadState)',"sound('illegal')","name:'Wood'","name:'Mechanical'","name:'Minimal'"]){
  assert.ok(source.includes(token),'missing audio lifecycle contract '+token);
}
assert.ok(!source.includes("const low=Math.min(topMs,botMs)"),'ticks still use either player clock');
console.log('audio lifecycle smoke: PASS');
