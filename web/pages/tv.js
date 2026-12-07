(function(){
  const pages = window.GSPages = window.GSPages || {};
  const page = document.body && document.body.dataset.page || '';
  pages.tv = function(){
    return window.GSTV && typeof window.GSTV.mount === 'function' ? window.GSTV.mount() : false;
  };
  if(page === 'tv' && typeof pages.tv === 'function') pages.tv();
})();
