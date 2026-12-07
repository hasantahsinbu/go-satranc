(function(){
  "use strict";
  const GS=window.GS;if(!GS)return;
  const NS="http://www.w3.org/2000/svg";
  const $=id=>document.getElementById(id);
  const el=(name,attrs,text)=>{const node=document.createElementNS(NS,name);Object.keys(attrs||{}).forEach(k=>node.setAttribute(k,String(attrs[k])));if(text!==undefined)node.textContent=text;return node;};
  const clear=node=>{if(node)node.textContent="";};
  const finite=(value,fallback)=>Number.isFinite(Number(value))?Number(value):fallback;
  const CHART_WIDTH=640,CHART_HEIGHT=220;
  let currentData=null;
  function prepare(svg,height){
    if(!svg)return;
    svg.setAttribute("viewBox","0 0 "+CHART_WIDTH+" "+(height||CHART_HEIGHT));
    svg.setAttribute("preserveAspectRatio","xMidYMid meet");
  }
  function message(svg,text){
    if(!svg)return;prepare(svg);clear(svg);
    svg.appendChild(el("text",{x:CHART_WIDTH/2,y:110,"text-anchor":"middle",fill:"currentColor","font-size":16},text));
  }
  function table(host,headers,rows){
    if(!host)return;host.textContent="";
    const tableEl=document.createElement("table");tableEl.className="chart-data-table";
    const thead=document.createElement("thead"),tr=document.createElement("tr");
    headers.forEach(h=>{const th=document.createElement("th");th.scope="col";th.textContent=h;tr.appendChild(th);});thead.appendChild(tr);tableEl.appendChild(thead);
    const tbody=document.createElement("tbody");
    if(!rows.length){const row=document.createElement("tr"),cell=document.createElement("td");cell.colSpan=headers.length;cell.textContent="Henüz dereceli oyun yok";row.appendChild(cell);tbody.appendChild(row);}
    rows.forEach(values=>{const row=document.createElement("tr");values.forEach(v=>{const cell=document.createElement("td");cell.textContent=String(v);row.appendChild(cell);});tbody.appendChild(row);});
    tableEl.appendChild(tbody);host.appendChild(tableEl);
  }
  function ratingPoints(data,variant){return (data&&data.ratingHistory||[]).filter(p=>!variant||p.variant===variant);}
  function renderRating(data,variant){
    const svg=$("ratingChart"),points=ratingPoints(data,variant);if(!svg)return;
    prepare(svg);
    if(!points.length){message(svg,"Henüz derece geçmişi yok");table($("ratingChartTable"),["Tarih","Varyant","Derece","Sapma"],[]);return;}
    clear(svg);
    const values=points.map(p=>finite(p.rating,1500));let min=Math.min(...values),max=Math.max(...values);
    if(min===max){min-=50;max+=50;}else{const pad=Math.max(20,(max-min)*.1);min-=pad;max+=pad;}
    const x=i=>points.length===1?320:45+(575*i/(points.length-1));
    const y=v=>185-(155*(v-min)/(max-min));
    svg.appendChild(el("line",{x1:45,y1:185,x2:620,y2:185,stroke:"#778197"}));
    svg.appendChild(el("text",{x:8,y:25,fill:"currentColor","font-size":11},Math.round(max)));
    svg.appendChild(el("text",{x:8,y:185,fill:"currentColor","font-size":11},Math.round(min)));
    if(points.length>1)svg.appendChild(el("path",{d:points.map((p,i)=>(i?"L":"M")+x(i)+","+y(finite(p.rating,1500))).join(" "),fill:"none",stroke:"#79a7ff","stroke-width":3}));
    points.forEach((point,i)=>{
      const label=(point.at||"").slice(0,10)+" · "+point.variant+" · "+point.rating+(point.current?" · güncel":"");
      const circle=el("circle",{cx:x(i),cy:y(finite(point.rating,1500)),r:6,fill:"#79a7ff",tabindex:0,role:"img","aria-label":label});
      circle.appendChild(el("title",{},label));svg.appendChild(circle);
    });
    table($("ratingChartTable"),["Tarih","Varyant","Derece","Sapma"],points.map(p=>[(p.at||"—").slice(0,10),p.variant,p.rating,p.deviation]));
  }
  function renderResults(data){
    const svg=$("wdlChart"),result=data&&data.results||{games:0,wins:0,draws:0,losses:0};if(!svg)return;
    prepare(svg);
    if(!result.games){message(svg,"Henüz W/D/L verisi yok");}else{
      clear(svg);let x=20;const width=600;
      [["Galibiyet",result.wins,"#55c98a"],["Berabere",result.draws,"#8c95a3"],["Yenilgi",result.losses,"#df7272"]].forEach(([label,count,color])=>{
        const w=width*count/result.games;svg.appendChild(el("rect",{x,y:55,width:w,height:65,fill:color}));
        if(w>45)svg.appendChild(el("text",{x:x+w/2,y:93,"text-anchor":"middle",fill:"#fff","font-size":13},label+" "+count));x+=w;
      });
      svg.appendChild(el("text",{x:20,y:165,fill:"currentColor","font-size":13},result.games+" dereceli oyun"));
    }
    table($("wdlChartTable"),["Sonuç","Oyun"],[["Galibiyet",result.wins],["Berabere",result.draws],["Yenilgi",result.losses],["Toplam",result.games]]);
  }
  function renderVariants(data){
    const svg=$("variantChart"),variants=data&&data.variants||[];if(!svg)return;
    prepare(svg);
    if(!variants.length){message(svg,"Henüz varyant karşılaştırması yok");}else{
      clear(svg);variants.forEach((v,i)=>{
        const y=18+i*45,rate=Math.max(0,Math.min(100,finite(v.winRate,0)));
        svg.appendChild(el("text",{x:8,y:y+16,fill:"currentColor","font-size":12},v.variant));
        svg.appendChild(el("rect",{x:105,y,width:480,height:22,rx:4,fill:"#252c38"}));
        svg.appendChild(el("rect",{x:105,y,width:480*rate/100,height:22,rx:4,fill:"#79a7ff"}));
        svg.appendChild(el("text",{x:590,y:y+16,fill:"currentColor","font-size":12,"text-anchor":"end"},rate.toFixed(2)+"%"));
      });
    }
    table($("variantChartTable"),["Varyant","Oyun","G","B","Y","Kazanma"],variants.map(v=>[v.variant,v.games,v.wins,v.draws,v.losses,Number(v.winRate).toFixed(2)+"%"]));
  }
  function render(data,variant){renderRating(data,variant);renderResults(data);renderVariants(data);}
  async function loadRequest(){
    const panel=$("progressCharts");if(!panel)return null;
    const status=$("progressStatus");
    if(GS.ready) await GS.ready;
    if(GS.config&&GS.config.registered===false){if(status)status.textContent="Derece grafikleri için giriş yapın";render(null);return null;}
    try{
      const data=await GS.api("/api/progress");
      if(!data||!data.ok){if(status)status.textContent=data&&data.error||"Derece grafikleri için giriş yapın";render(null);return data;}
      panel.hidden=false;if(status)status.textContent=data.results.games?data.results.games+" dereceli oyun":"Henüz dereceli oyun yok";
      currentData=data;
      const select=$("progressVariant");render(data,select&&select.value||"standard");return data;
    }catch(e){if(status)status.textContent="Çevrimdışı: grafikler bağlantı sonrası tekrar denenebilir";render(null);return null;}
  }
  let inFlight=null;
  function load(){if(inFlight)return inFlight;inFlight=loadRequest().finally(()=>{inFlight=null;});return inFlight;}
  const select=$("progressVariant");if(select)select.addEventListener("change",()=>{if(currentData)render(currentData,select.value);});
  let authTimer=null;
  const scheduleAuthReload=()=>{clearTimeout(authTimer);authTimer=setTimeout(load,60);};
  window.addEventListener("gsaccount:changed",scheduleAuthReload);
  window.addEventListener("gs:auth-changed",scheduleAuthReload);
  window.GSCharts={load:load,render:render,ratingPoints:ratingPoints};
})();
