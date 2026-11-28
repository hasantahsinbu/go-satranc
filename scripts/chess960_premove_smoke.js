// stdlib-only smoke test for the Chess960 premove ghost board.
const fs = require('node:fs');
const src = fs.readFileSync('web/shared.js', 'utf8');
if (!src.includes('for(let f=kingFile+1;f<8;f++)')) {
  console.error('FAIL: ghost board does not scan for the real castling rook');
  process.exit(1);
}
if (src.includes("const rookFile=m.to[0]==='g'?7:0")) {
  console.error('FAIL: hard-coded a/h rook assumption remains');
  process.exit(1);
}
console.log('chess960 premove smoke: PASS');
