// stdlib-only VM smoke test for service-worker update safety.
const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const source = fs.readFileSync('web/sw.js', 'utf8');

async function scenario(name, assetResult) {
  const handlers = {};
  const deleted = [];
  const puts = [];
  const installedCaches = new Set(['go-satranc-old']);
  let skipped = 0;
  const sandbox = {
    console, URL,
    Response: { error: () => ({}) },
    fetch: async (url) => {
      if (url === '/assets-manifest.json') {
        return { ok: true, type: 'basic', json: async () => ({ hash: 'new', assets: ['/a.js', '/b.js'] }) };
      }
      const result = assetResult(url);
      if (result instanceof Error) throw result;
      return result;
    },
    caches: {
      open: async () => ({ put: async (key) => { puts.push(key); } }),
      keys: async () => Array.from(installedCaches),
      delete: async (key) => { deleted.push(key); installedCaches.delete(key); },
      match: async () => undefined,
    },
    self: {
      location: { origin: 'https://example.test' },
      addEventListener: (type, fn) => { handlers[type] = fn; },
      skipWaiting: async () => { skipped++; },
      clients: { claim: async () => {} },
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(source, sandbox);
  let installError = null;
  let installPromise;
  handlers.install({ waitUntil: (promise) => { installPromise = promise; } });
  await installPromise.catch((err) => { installError = err; });
  await handlers.activate({ waitUntil: (promise) => promise });
  return { deleted, puts, skipped, installError, name };
}

(async () => {
  for (const test of [
    { name: 'network failure', result: () => new Error('offline') },
    { name: 'HTTP failure', result: () => ({ ok: false, type: 'basic' }) },
    { name: 'partial failure', result: (url) => url === '/a.js' ? { ok: true, type: 'basic', clone() { return this; } } : new Error('offline') },
  ]) {
    const run = await scenario(test.name, test.result);
    assert.ok(run.installError, test.name + ': incomplete install was acknowledged');
    assert.equal(run.skipped, 0, test.name + ': failed worker called skipWaiting');
    assert.ok(!run.deleted.includes('go-satranc-old'), test.name + ': valid old cache deleted');
  }
  const success = await scenario('complete update', () => ({ ok: true, type: 'basic', clone() { return this; } }));
  assert.equal(success.installError, null);
  assert.deepEqual(success.puts.sort(), ['/a.js', '/b.js']);
  assert.equal(success.skipped, 1);
  assert.ok(success.deleted.includes('go-satranc-old'), 'complete update did not prune old cache');
  console.log('service worker cache smoke: PASS (failure, HTTP, partial, complete scenarios)');
})().catch((err) => { console.error(err); process.exit(1); });
