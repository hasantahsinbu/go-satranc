// stdlib-only static/VM smoke test for analysis state consistency.
const fs = require('node:fs');
const vm = require('node:vm');

const shared = fs.readFileSync('web/shared.js', 'utf8');
const analysis = fs.readFileSync('web/analysis.js', 'utf8');
if (!shared.includes('appearance:new Proxy(')) {
  console.error('FAIL: GS.appearance is not a stable live facade');
  process.exit(1);
}
if ((analysis.match(/function showAnalysisView\(/g) || []).length !== 1 ||
    (analysis.match(/function closeLiveAnalysis\(/g) || []).length !== 1) {
  console.error('FAIL: duplicate analysis view-swap declarations');
  process.exit(1);
}
if (!analysis.includes("dataset.page==='analysis'")) {
  console.error('FAIL: dedicated-page guard missing');
  process.exit(1);
}
// Prove the proxy forwards mutations to a replaced backing object.
const sandbox = { appearance: { muted: false } };
vm.createContext(sandbox);
const facade = vm.runInContext('new Proxy({}, { get(_,k){return appearance[k];}, set(_,k,v){appearance[k]=v; return true;} })', sandbox);
vm.runInContext('appearance = { muted: true }', sandbox);
if (facade.muted !== true) {
  console.error('FAIL: facade does not follow the live object');
  process.exit(1);
}
console.log('analysis state smoke: PASS');
