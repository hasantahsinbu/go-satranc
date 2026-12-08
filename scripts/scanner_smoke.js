const {exists,hasAll,ok}=require('./_p10check');
exists('internal/server/scanner_image.go'); exists('web/scanner.html'); exists('web/pages/scanner.js');
hasAll('internal/server/scanner_handlers.go',['8 MiB','scannerSlots','multipart']);
hasAll('web/scanner.html',['scannerFile','scannerGrid','scannerFen','scannerCameraBtn']);
hasAll('web/pages/scanner.js',['getUserMedia','textContent','stopCamera']);
ok('scanner');
