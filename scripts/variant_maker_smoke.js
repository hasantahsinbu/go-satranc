const {exists,hasAll,ok}=require('./_p10check');
exists('internal/chess/custom/types.go'); exists('internal/chess/custom/spec.go'); exists('web/variant-maker.html');
hasAll('internal/server/handlers.go',['/api/variant/validate','/api/variant/create','/api/variant-game/move']);
hasAll('web/variant-maker.html',['variantBoard','variantFen','variantPalette','variantValidateBtn']);
hasAll('web/pages/variant-maker.js',['textContent','/api/variant/validate']);
ok('variant-maker');
