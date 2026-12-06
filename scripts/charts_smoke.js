// SVG progress chart empty/single/normal state regression.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
class El{constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.attrs={};this.style={};this._text='';}set textContent(v){this._text=String(v);this.children=[];}get textContent(){return this._text+this.children.map(c=>c.textContent).join('');}setAttribute(k,v){this.attrs[k]=String(v);}appendChild(c){this.children.push(c);return c;}append(...cs){cs.forEach(c=>this.appendChild(c));}addEventListener(){}}
const ids=['progressCharts','progressStatus','progressVariant','ratingChart','ratingChartTable','wdlChart','wdlChartTable','variantChart','variantChartTable'];
const els=Object.fromEntries(ids.map(id=>[id,new El(id.endsWith('Chart')?'svg':'div')]));els.progressVariant.value='standard';
const document={getElementById:id=>els[id],createElementNS:(ns,t)=>new El(t),createElement:t=>new El(t)};
const window={GS:{api:async()=>({ok:true,results:{games:0,wins:0,draws:0,losses:0},ratingHistory:[],variants:[]}),config:{registered:true}},addEventListener(){}};
const sandbox={window,document,console};vm.createContext(sandbox);vm.runInContext(fs.readFileSync('web/charts.js','utf8'),sandbox);
function finiteAttributes(){for(const id of ['ratingChart','wdlChart','variantChart'])for(const child of els[id].children)for(const [k,v] of Object.entries(child.attrs))assert.ok(!/NaN|Infinity/.test(v),id+' '+k+'='+v);}
window.GSCharts.render(null);assert.match(els.ratingChart.textContent,/Henüz/);assert.match(els.variantChart.textContent,/Henüz/);finiteAttributes();
window.GSCharts.render({results:{games:0,wins:0,draws:0,losses:0},variants:[],ratingHistory:[{at:'2026-01-01',variant:'standard',rating:1500,deviation:80,current:true}]});
assert.equal(els.ratingChart.children.filter(x=>x.tagName==='CIRCLE').length,1);assert.equal(els.ratingChart.children.filter(x=>x.tagName==='PATH').length,0);finiteAttributes();
window.GSCharts.render({results:{games:3,wins:1,draws:1,losses:1},variants:[{variant:'standard',games:2,wins:1,draws:1,losses:0,winRate:50},{variant:'atomic',games:1,wins:0,draws:0,losses:1,winRate:0}],ratingHistory:[{at:'2026-01-01',variant:'standard',rating:1500,deviation:80},{at:'2026-01-02',variant:'standard',rating:1520,deviation:70}]});
assert.ok(els.ratingChart.children.some(x=>x.tagName==='PATH'));assert.equal(els.ratingChart.children.filter(x=>x.tagName==='CIRCLE').length,2);assert.match(els.variantChartTable.textContent,/50.00%/);finiteAttributes();
console.log('charts smoke: PASS');
