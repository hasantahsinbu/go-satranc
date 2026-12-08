const {exists,hasAll,ok}=require('./_p10check');
exists('internal/server/puzzle_studio.go'); exists('web/puzzle-studio.html'); exists('web/pages/puzzle-studio.js');
hasAll('internal/server/puzzle_studio.go',['VerifyPuzzleUnique','studioRateAllow','studioCode']);
hasAll('internal/server/handlers.go',['/api/puzzle-studio/validate','/api/puzzle-studio/publish']);
hasAll('web/puzzle-studio.html',['studioFen','studioSolution','studioValidateBtn','studioMine']);
ok('puzzle-studio');
