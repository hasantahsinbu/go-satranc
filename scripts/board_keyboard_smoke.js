// stdlib-only VM smoke test: board/render.js must export enableKeyboard.
const fs = require('node:fs');
const vm = require('node:vm');

const host = {
  dataset: {},
  setAttribute() {},
  addEventListener(name, fn) { this.handler = fn; },
  querySelectorAll() { return []; },
};
const sandbox = {
  window: {},
  document: { createElementNS: () => ({ setAttribute() {} }) },
};
sandbox.window.document = sandbox.document;
vm.createContext(sandbox);
vm.runInContext(fs.readFileSync('web/board/render.js', 'utf8'), sandbox);
if (typeof sandbox.window.GSBoard?.enableKeyboard !== 'function') {
  console.error('FAIL: GSBoard.enableKeyboard is not a function');
  process.exit(1);
}
sandbox.window.GSBoard.enableKeyboard(host, () => {});
if (typeof host.handler !== 'function') {
  console.error('FAIL: keyboard handler was not installed');
  process.exit(1);
}
console.log('board keyboard smoke: PASS');
