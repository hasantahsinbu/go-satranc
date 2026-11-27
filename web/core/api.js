(function(){
  const core=window.GSCore=(window.GSCore||{});
  core.api={
    request:(path,body,opts)=>{
      const options=Object.assign({cache:'no-store',credentials:'same-origin'},opts||{});
      return window.GS?window.GS.api(path,body,options):Promise.reject(new Error('GS unavailable'));
    },
    post:(path,body)=>core.api.request(path,body||{})
  };
})();
