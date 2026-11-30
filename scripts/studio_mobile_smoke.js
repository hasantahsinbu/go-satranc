// V30-40: static mobile-ergonomics assertions (device matrix is UNVERIFIED —
// no Android/Chrome device is available in this environment).
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const css=fs.readFileSync(path.join(root,'web/shared.css'),'utf8');
const html=fs.readFileSync(path.join(root,'web/settings.html'),'utf8');
assert.ok(css.includes('env(safe-area-inset-left)'),'left safe area missing');
assert.ok(css.includes('env(safe-area-inset-bottom)'),'bottom safe area missing');
assert.ok(css.includes('min-height:44px'),'touch targets below 44px');
assert.ok(css.includes('prefers-reduced-motion'),'reduced motion not respected');
assert.ok(html.includes('viewport'),'viewport meta missing');
console.log('studio_mobile_smoke: PASS (static checks only; device matrix UNVERIFIED)');
