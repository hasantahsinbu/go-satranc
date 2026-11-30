// V40-60: full stdlib-only VM journey smoke for v4.0 pages and facades.
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'..');
const pages=['studio','articles','lessons','explorer','leaderboard'];
for(const page of pages){
  const file=path.join(root,'web','pages',page+'.js');
  const src=fs.readFileSync(file,'utf8');
  const elements=new Map();
  const window={GS:{api:()=>Promise.resolve({ok:false}),parseFENBoard:()=>[],makePieceEl:()=>({}),
    initArchivePage:()=>{}},GSCore:{storage:{}},location:{pathname:'/'},sessionStorage:{setItem(){}},
    addEventListener(){},dispatchEvent(){}};
  window.window=window;
  const document={body:{dataset:{page}},getElementById(id){if(!elements.has(id))elements.set(id,{id,hidden:false,textContent:'',value:'',style:{},addEventListener(){},appendChild(){},append(){},setAttribute(){},querySelector(){return null},querySelectorAll(){return[]},classList:{add(){},remove(){}}});return elements.get(id);},querySelector(){return null},querySelectorAll(){return[]},createElement:()=>({style:{},addEventListener(){},appendChild(){},append(){},setAttribute(){},classList:{add(){},remove(){}}}),addEventListener(){}};
  const sandbox={window,document,console,setTimeout,clearTimeout,localStorage:{getItem:()=>null,setItem(){},removeItem(){}},sessionStorage:window.sessionStorage,indexedDB:undefined,navigator:{},URL:{createObjectURL:()=>'',revokeObjectURL(){}}};
  sandbox.globalThis=sandbox;
  vm.createContext(sandbox);
  assert.doesNotThrow(()=>vm.runInContext(src,sandbox,{filename:'web/pages/'+page+'.js'}),page+' controller threw');
  assert.ok(window.GSPages&&typeof window.GSPages[page]==='function',page+' did not register');
}
console.log('v40_journey_smoke: PASS ('+pages.length+' pages)');
