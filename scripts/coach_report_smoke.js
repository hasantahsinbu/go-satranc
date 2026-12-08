const {exists,hasAll,ok}=require('./_p10check');
exists('internal/coach/coach.go'); exists('web/report.html'); exists('web/pages/report.js');
hasAll('internal/server/handlers.go',['/api/coach/report']);
hasAll('web/p10-report.css',['@media print','@page','break-inside']);
hasAll('web/report.html',['reportMoments','reportPrintBtn']);
ok('coach-report');
