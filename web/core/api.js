(function(){
  const core=window.GSCore=(window.GSCore||{});
  core.api={
    request:(path,body,opts)=>window.GS?window.GS.api(path,body,opts):Promise.reject(new Error('GS unavailable')),
    post:(path,body)=>core.api.request(path,body||{})
  };
})();
