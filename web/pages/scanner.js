(function(){
  const pages=window.GSPages=(window.GSPages||{});
  const $=id=>document.getElementById(id);
  const state={rows:[],conf:[],stream:null,file:null,blob:null,objectURL:null};
  const glyphs={K:'♔',Q:'♕',R:'♖',B:'♗',N:'♘',P:'♙',k:'♚',q:'♛',r:'♜',b:'♝',n:'♞',p:'♟'};
  function emptyRows(){ return Array.from({length:8},()=>Array(8).fill('')); }
  function parseFEN(fen){
    const rows=emptyRows(); const placement=(fen||'').split(' ')[0]; const raw=placement.split('/');
    for(let r=7;r>=0;r--){ const text=raw[7-r]||''; let f=0; for(let i=0;i<text.length;){const ch=text[i];
      if(ch>='1'&&ch<='9'){f+=parseInt(ch,10);i++;continue;} if(f<8)rows[r][f]=ch; f++; i++; } }
    return rows;
  }
  function toFEN(){
    const parts=[];
    for(let r=7;r>=0;r--){ let text='',empty=0; for(let f=0;f<8;f++){const ch=state.rows[r][f];
      if(!ch){empty++;continue;} if(empty){text+=String(empty);empty=0;} text+=ch;} if(empty)text+=String(empty); parts.push(text); }
    const side=$('scannerSide').value||'w';
    const castling=($('scannerCastling').value||'-').trim()||'-';
    const ep=($('scannerEp').value||'-').trim()||'-';
    return parts.join('/')+' '+side+' '+castling+' '+ep+' 0 1';
  }
  function placeSquare(r,f){
    const value=($('scannerPicker').value||'');
    if(state.rows[r]&&state.rows[r][f]===value) return;
    state.rows[r][f]=value;
    $('scannerFen').value=toFEN();
    renderGrid();
  }
  function renderGrid(){
    const host=$('scannerGrid'); if(!host)return; host.textContent='';
    for(let r=7;r>=0;r--) for(let f=0;f<8;f++){
      const ch=state.rows[r][f]||'';
      const b=document.createElement('button'); b.type='button';
      b.dataset.sq=String.fromCharCode(97+f)+(r+1);
      b.className='scanner-square '+(((f+r)&1)?'dark':'light');
      const c=state.conf[r]&&state.conf[r][f]?' '+((state.conf[r][f]<0.5)?'low':'ok'):'';
      if(c) b.className+=c;
      b.textContent=ch?glyphs[ch]||ch:'';
      const TR={P:'piyon',N:'at',B:'fil',R:'kale',Q:'vezir',K:'şah'};
      b.setAttribute('aria-label',String.fromCharCode(97+f)+(r+1)+' '+(ch?((ch===ch.toUpperCase()?'beyaz ':'siyah ')+(TR[ch.toUpperCase()]||ch)):'boş')+(c.indexOf('low')>=0?', güven düşük':''));
      b.addEventListener('keydown',e=>{
        const kids=Array.from(host.querySelectorAll('.scanner-square')); const cur=kids.indexOf(b); if(cur<0) return;
        const rowStart=cur-(cur%8), rowEnd=rowStart+7; let next=cur;
        if(e.key==='ArrowLeft') next=Math.max(rowStart,cur-1);
        else if(e.key==='ArrowRight') next=Math.min(rowEnd,cur+1);
        else if(e.key==='ArrowUp') next=Math.max(0,cur-8);
        else if(e.key==='ArrowDown') next=Math.min(kids.length-1,cur+8);
        else if(e.key==='Home') next=rowStart;
        else if(e.key==='End') next=rowEnd;
        else return;
        e.preventDefault(); if(kids[next]) kids[next].focus();
      });
      b.addEventListener('click',()=>placeSquare(r,f));
      host.appendChild(b);
    }
  }
  function setStatus(text,isError){ const el=$('scannerStatus'); if(!el)return; el.textContent=text; el.classList.toggle('error',!!isError); }
  function setWarnings(list){ const el=$('scannerWarnings'); if(el) el.textContent=(list||[]).join(' · '); }
  function revokePreview(){
    if(state.objectURL){ try{ URL.revokeObjectURL(state.objectURL); }catch(e){} state.objectURL=null; }
  }
  function stopCamera(){
    if(state.stream){ state.stream.getTracks().forEach(t=>t.stop()); state.stream=null; }
    const v=$('scannerVideo'); if(v){ v.srcObject=null; v.hidden=true; }
    const b=$('scannerCaptureBtn'); if(b) b.hidden=true;
  }
  function classify(data){
    const form=new FormData(); form.append('image',data,'board.png');
    setStatus('Görsel çözümleniyor…');
    fetch('/api/scanner/classify',{method:'POST',body:form,credentials:'same-origin'}).then(r=>r.json()).then(res=>{
      if(!res||!res.ok){ const errText=res&&res.error==='unsupported or corrupt image'?'Desteklenmeyen veya bozuk görsel.':((res&&res.error)||'Görsel çözümlenemedi.'); setStatus(errText,true); return; }
      state.rows=emptyRows(); state.conf=emptyRows();
      (res.squares||[]).forEach(sq=>{ const file=sq.square.charCodeAt(0)-97, rank=parseInt(sq.square.slice(1),10)-1;
        if(file>=0&&file<8&&rank>=0&&rank<8){ state.rows[rank][file]=sq.piece||''; state.conf[rank][file]=sq.confidence||0; } });
      $('scannerFen').value=res.fen||toFEN();
      $('scannerSide').value=res.suggestedSide==='black'?'b':'w';
      setWarnings(res.warnings||[]); renderGrid();
      setStatus('Tarama tamamlandı (güven '+Math.round((res.confidence||0)*100)+'%). Düşük güvenli kareleri elle düzeltin.');
    }).catch(()=>setStatus('Tarama isteği başarısız.',true));
  }
  function init(){
    state.rows=emptyRows(); state.conf=emptyRows(); renderGrid();
    const gridHost=$('scannerGrid');
    if(gridHost&&window.GSBoard&&window.GSBoard.enableDragDrop){
      const cellOf=sq=>({f:sq.charCodeAt(0)-97,r:parseInt(sq.slice(1),10)-1});
      const ghostSpan=text=>{ const span=document.createElement('span'); span.textContent=text||'×'; span.style.cssText='font-size:34px;line-height:52px;text-align:center;display:block'; return span; };
      window.GSBoard.enableDragDrop(gridHost,{
        canDrag:()=>true,
        makeGhost:sq=>{
          const picker=$('scannerPicker').value||'';
          if(picker) return ghostSpan(glyphs[picker]||picker);
          const p=cellOf(sq); const ch=state.rows[p.r]&&state.rows[p.r][p.f];
          return ghostSpan(ch?glyphs[ch]||ch:'');
        },
        onDragMove:sq=>{ const p=cellOf(sq); if(p.f>=0&&p.f<8&&p.r>=0&&p.r<8) placeSquare(p.r,p.f); },
        onDrop:sq=>{ const p=cellOf(sq); if(p.f>=0&&p.f<8&&p.r>=0&&p.r<8) placeSquare(p.r,p.f); }
      });
    }
    $('scannerFile').addEventListener('change',()=>{
      const f=$('scannerFile').files&&$('scannerFile').files[0]; if(!f)return;
      revokePreview(); state.file=f; const url=URL.createObjectURL(f); state.objectURL=url; const img=$('scannerPreview');
      img.src=url; img.hidden=false; setStatus('Görsel seçildi: '+(f.name||'yükleme')+'. “Taramayı çöz”e basın.'); setWarnings([]);
    });
    $('scannerClassifyBtn').addEventListener('click',()=>{
      if(state.blob){ classify(state.blob); return; }
      if(state.file){ classify(state.file); return; }
      const fen=($('scannerFen').value||'').trim(); if(fen){ state.rows=parseFEN(fen); renderGrid(); setStatus('FEN elle yüklendi.'); }
      else setStatus('Önce bir görsel seçin veya FEN girin.',true);
    });
    $('scannerFen').addEventListener('change',()=>{ state.rows=parseFEN($('scannerFen').value); renderGrid(); setStatus('FEN güncellendi.'); });
    $('scannerCopyBtn').addEventListener('click',()=>{
      const fen=toFEN(); $('scannerFen').value=fen;
      if(navigator.clipboard&&navigator.clipboard.writeText) navigator.clipboard.writeText(fen).then(()=>setStatus('FEN kopyalandı.')).catch(()=>setStatus(fen));
      else setStatus(fen);
    });
    $('scannerEditorBtn').addEventListener('click',()=>{ location.href='/editor?fen='+encodeURIComponent(toFEN()); });
    $('scannerNewBtn').addEventListener('click',()=>{
      if(confirm('Bu FEN ile yeni bir oyun başlatılsın mı? Mevcut oyun değişmez.')) location.href='/?fen='+encodeURIComponent(toFEN());
    });
    $('scannerCameraBtn').addEventListener('click',()=>{
      if(!navigator.mediaDevices||!navigator.mediaDevices.getUserMedia){ setStatus('Kamera bu tarayıcıda yok; görsel yükleyebilirsiniz.',true); return; }
      navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'},audio:false}).then(stream=>{
        state.stream=stream; const v=$('scannerVideo'); v.srcObject=stream; v.hidden=false; v.play().catch(()=>{});
        $('scannerCaptureBtn').hidden=false; setStatus('Kamera hazır. Tahtayı çerçeveye alıp fotoğraf çekin.');
      }).catch(()=>setStatus('Kamera izni verilmedi; görsel yükleyebilirsiniz.',true));
    });
    $('scannerCaptureBtn').addEventListener('click',()=>{
      const v=$('scannerVideo'); if(!v||!state.stream)return;
      const canvas=$('scannerCanvas'); const side=Math.min(v.videoWidth||640,v.videoHeight||640)||640;
      canvas.width=side; canvas.height=side;
      const ctx=canvas.getContext('2d'); if(!ctx)return;
      ctx.drawImage(v,0,0,side,side);
      canvas.toBlob(blob=>{ if(!blob)return; state.blob=blob; state.file=null; revokePreview(); state.objectURL=URL.createObjectURL(blob); const img=$('scannerPreview');
        img.src=state.objectURL; img.hidden=false; stopCamera(); classify(blob); },'image/png');
    });
    const stop=()=>{ stopCamera(); revokePreview(); };
    document.addEventListener('visibilitychange',()=>{ if(document.hidden) stop(); });
    window.addEventListener('pagehide',stop);
    window.addEventListener('beforeunload',stop);
  }
  pages.scanner=init; pages['scanner']=init;
  if(document.body&&document.body.dataset.page==='scanner') init();
})();
