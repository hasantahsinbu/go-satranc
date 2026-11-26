(function(){
  const GS=window.GS;
  if(!GS) return;
  const pages=window.GSPages=(window.GSPages||{});
  const page=document.body&&document.body.dataset.page||'';
  pages.editor=function(){
    return GS.initEditorPage&&GS.initEditorPage();
  };
  if(page=== 'editor' && typeof pages.editor==='function') pages.editor();
})();
