const {exists,hasAll,ok}=require('./_p10check');
exists('internal/lan/lan.go'); exists('web/lan.html'); exists('web/pages/lan.js');
hasAll('internal/lan/lan.go',['GSLAN1','239.255.77.77']); hasAll('main.go',['GO_SATRANC_LAN_SECRET']);
hasAll('internal/server/handlers.go',['/api/lan/peers','/api/lan/status']);
hasAll('web/lan.html',['lanPeers','lanManualAddr','lanRefreshBtn']);
hasAll('web/pages/lan.js',['textContent','isPrivateHost']);
ok('lan');
