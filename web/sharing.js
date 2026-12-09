(function(){
  "use strict";
  const GS=window.GS;if(!GS)return;
  const $=GS.$||((id)=>document.getElementById(id));
  const busy=new WeakSet();
  let summaryState=null,summaryReview=null;
  function toast(message){if(GS.toast)GS.toast(message);}
  async function fallbackCopy(text,input){
    let target=input||null,temporary=false;
    try{
      if(!target){target=document.createElement("textarea");temporary=true;target.style.position="fixed";target.style.left="-9999px";target.setAttribute("aria-hidden","true");document.body.appendChild(target);}
      target.value=text;target.focus();target.select();target.setSelectionRange(0,text.length);
      if(document.execCommand&&document.execCommand("copy")){toast("Kopyalandı");return true;}
    }catch(e){}
    finally{if(temporary&&target)target.remove();}
    if(input){input.focus();input.select();toast("Metni seçip kopyalayın");}else toast("Kopyalama kullanılamıyor");
    return false;
  }
  async function copyText(text,input){
    if(!text){toast("Kopyalanacak içerik yok");return false;}
    try{
      if(navigator.clipboard&&navigator.clipboard.writeText){await navigator.clipboard.writeText(text);toast("Kopyalandı");return true;}
    }catch(e){}
    return fallbackCopy(text,input);
  }
  function guarded(button,task){if(!button||busy.has(button))return Promise.resolve(false);busy.add(button);button.disabled=true;button.setAttribute("aria-busy","true");return Promise.resolve().then(task).finally(()=>{busy.delete(button);button.disabled=false;button.removeAttribute("aria-busy");});}
  function inviteLink(){
    const id=GS.APP.session.roomId;if(!id)return "";
    return location.origin+"/?room="+encodeURIComponent(id);
  }
  function copyInvite(){const input=$("inviteUrl"),url=inviteLink();if(input)input.value=url;return copyText(url,input);}
  function safeFilename(value){
    const clean=String(value||"game").replace(/[^A-Za-z0-9._-]+/g,"-").replace(/^[-.]+|[-.]+$/g,"").slice(0,64);
    return clean||"game";
  }
  function downloadBlob(blob,filename){
    const url=URL.createObjectURL(blob),a=document.createElement("a");a.href=url;a.download=safeFilename(filename);document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
  }
  function currentPGN(){return GS.state&&GS.state.pgn||$("pgn")&&$("pgn").value||"";}
  function copyPGN(){return copyText(currentPGN(),$("pgn"));}
  function downloadPGN(){
    const text=currentPGN();if(!text){toast("PGN yok");return false;}
    try{const variant=GS.state&&GS.state.variant||"standard";downloadBlob(new Blob([text],{type:"application/x-chess-pgn"}),"go-satranc-"+safeFilename(variant)+".pgn");toast("PGN indirildi");return true;}catch(e){toast("İndirme kullanılamıyor");return false;}
  }
  function resultLabel(state){
    const result=state.status==="white_won"?"1-0 · Beyaz kazandı":state.status==="black_won"?"0-1 · Siyah kazandı":"1/2-1/2 · Berabere";
    return result+(state.resultReason?" · "+state.resultReason:"");
  }
  function personaTr(name){
    return String(name||"Balanced Engine").replace("Balanced Engine","Dengeli Motor").replace("Aggressive Tactician","Agresif Taktisyen")
      .replace("Positional Master","Konum Ustası").replace("Human Club Player","İnsan Kulüp Oyuncusu");
  }
  function players(state){
    if(GS.mode==="online")return {white:"Ev Sahibi",black:"Misafir"};
    const engine="Motor ("+personaTr(state.personaName)+")";
    return state.playerColor==="b"?{white:engine,black:"İnsan"}:{white:"İnsan",black:engine};
  }
  function summaryLines(){
    if(!summaryState)return [];
    const state=summaryState,names=players(state),lines=[names.white+" — "+names.black,
      (state.variant||"standard")+" · "+(state.timeControl||"Casual"),resultLabel(state),
      (state.ecoCode||"ECO yok")+(state.openingName?" · "+state.openingName:""),(state.moves||[]).length+" hamle"];
    if(summaryReview&&summaryReview.summary){
      lines.push("Doğruluk · Beyaz "+(typeof summaryReview.summary.whiteAccuracy==="number"?summaryReview.summary.whiteAccuracy.toFixed(2)+"%":"—")+" · Siyah "+(typeof summaryReview.summary.blackAccuracy==="number"?summaryReview.summary.blackAccuracy.toFixed(2)+"%":"—"));
      const counts=summaryReview.summary.counts||{};lines.push("Kritik hamleler · "+((counts["Inaccuracy ?!"]||0)+(counts["Mistake ?"]||0)+(counts["Blunder ??"]||0)));
    }
    return lines;
  }
  function renderSummary(){
    const section=$("matchSummary"),host=$("matchSummaryCard");if(!section||!host)return;
    const lines=summaryLines();section.hidden=!lines.length;host.textContent="";
    lines.forEach((line,i)=>{const row=document.createElement(i<2?"strong":"div");row.textContent=line;host.appendChild(row);});
  }
  function copySummary(){return copyText(summaryLines().join("\n"));}
  function downloadSummary(){
    if(!summaryState)return false;
    const canvas=document.createElement("canvas");canvas.width=900;canvas.height=Math.max(300,120+summaryLines().length*58);
    const ctx=canvas.getContext&&canvas.getContext("2d");if(!ctx){toast("PNG oluşturulamıyor");return false;}
    ctx.fillStyle="#11151d";ctx.fillRect(0,0,canvas.width,canvas.height);ctx.fillStyle="#79a7ff";ctx.font="bold 30px sans-serif";ctx.fillText("go-satranc · Maç Özeti",40,55);
    ctx.font="24px sans-serif";summaryLines().forEach((line,i)=>{ctx.fillStyle=i<2?"#f2f4f7":"#b8c0ce";ctx.fillText(line.slice(0,70),40,110+i*58);});
    return new Promise(resolve=>canvas.toBlob(blob=>{if(!blob){toast("PNG oluşturulamıyor");resolve(false);return;}downloadBlob(blob,"go-satranc-mac-ozeti.png");toast("Özet indirildi");resolve(true);},"image/png"));
  }
  function onState(state){
    if(!state||state.status==="playing"){summaryState=null;summaryReview=null;}else summaryState=state;
    renderSummary();
  }
  function onReview(review){summaryReview=review||null;renderSummary();}
  const invite=$("copyInvite");if(invite)invite.addEventListener("click",()=>guarded(invite,copyInvite));
  const copySummaryBtn=$("copySummaryBtn");if(copySummaryBtn)copySummaryBtn.addEventListener("click",()=>guarded(copySummaryBtn,copySummary));
  const downloadSummaryBtn=$("downloadSummaryBtn");if(downloadSummaryBtn)downloadSummaryBtn.addEventListener("click",()=>guarded(downloadSummaryBtn,downloadSummary));
  window.GSSharing={copyText:copyText,copyInvite:copyInvite,copyPGN:copyPGN,downloadPGN:downloadPGN,
    copySummary:copySummary,downloadSummary:downloadSummary,onState:onState,onReview:onReview,
    renderSummary:renderSummary,safeFilename:safeFilename,get summaryState(){return summaryState;}};
})();
