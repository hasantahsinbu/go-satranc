const {exists,hasAll,ok}=require('./_p10check');
exists('internal/stress/stress.go');
hasAll('internal/stress/stress.go',['stress-players','stress-cpu','stress-heap','pprof.StartCPUProfile']);
hasAll('main.go',['--stress','stress.RunCLI']);
const h=require('./_p10check').read('internal/server/handlers.go');
if(h.includes('/debug/pprof'))throw new Error('pprof route exposed');
ok('stress');
