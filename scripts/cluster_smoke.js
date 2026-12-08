const {exists,hasAll,ok}=require('./_p10check');
exists('internal/ai/cluster/protocol.go'); exists('internal/ai/cluster/worker.go');
hasAll('internal/ai/cluster/protocol.go',['MaxFrameBytes','gs-cluster-v1','ProtocolVersion']);
hasAll('main.go',['--worker','--master-listen','cluster.RunWorker']);
hasAll('internal/server/handlers.go',['/api/cluster/status','/api/cluster/jobs']);
ok('cluster');
