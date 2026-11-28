// stdlib-only VM smoke test for service-worker update safety.
const fs = require('node:fs');
const vm = require('node:vm');

const deleted = [];
const installedCaches = new Set(['go-satranc-old']);
const handlers = {};
const sandbox = {
  console,
  URL,
  Response: { error: () => ({}) },
  fetch: async () => { throw new Error('offline'); },
  caches: {
    open: async () => ({ put: async () => {} }),
    keys: async () => Array.from(installedCaches),
    delete: async (name) => { deleted.push(name); installedCaches.delete(name); },
    match: async () => undefined,
  },
  self: {
    location: { origin: 'https://example.test' },
    addEventListener: (name, fn) => { handlers[name] = fn; },
    skipWaiting: async () => {},
    clients: { claim: async () => {} },
  },
};
sandbox.self.addEventListener = sandbox.self.addEventListener;
vm.createContext(sandbox);
vm.runInContext(fs.readFileSync('web/sw.js', 'utf8'), sandbox);

(async () => {
  if (!handlers.install || !handlers.activate) {
    console.error('FAIL: install/activate handlers missing');
    process.exit(1);
  }
  await new Promise((resolve) => handlers.install({ waitUntil: (p) => p.then(resolve, resolve) }));
  await new Promise((resolve) => handlers.activate({ waitUntil: (p) => p.then(resolve, resolve) }));
  if (deleted.includes('go-satranc-old')) {
    console.error('FAIL: a failed update deleted a valid cache');
    process.exit(1);
  }
  console.log('service worker cache smoke: PASS');
})();
