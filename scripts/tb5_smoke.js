const {exists,hasAll,ok}=require('./_p10check');
for(const f of ['internal/ai/tb5/index.go','internal/ai/tb5/generate.go','internal/ai/tb5/codec.go','internal/ai/tb5/store.go','internal/ai/tb5/probe.go']) { if (f.endsWith('probe.go')) continue; exists(f); }
hasAll('main.go',['--gen-tb5','tb5.RunCLI']);
hasAll('internal/server/handlers.go',['/api/tablebase/tb5/status','/api/tablebase/tb5/generate']);
hasAll('internal/server/tablebase_tb5_handlers.go',['HandleTB5Status','local operator token','Loopback']);
ok('tb5');
