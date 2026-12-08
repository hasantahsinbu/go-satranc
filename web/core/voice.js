(function(){
  const pieceWords={
    'at':'N','şah':'K','sah':'K','fil':'B','kale':'R','vezir':'Q','piyon':'P',
    'knight':'N','king':'K','bishop':'B','rook':'R','queen':'Q','pawn':'P'
  };
  const promoWords={'vezir':'Q','kale':'R','fil':'B','at':'N','queen':'Q','rook':'R','bishop':'B','knight':'N'};
  function norm(s){
    return String(s||'').toLocaleLowerCase('tr-TR').replace(/[.,!?;]/g,' ').replace(/\s+/g,' ').trim();
  }
  function square(name){ return /^[a-j][1-9]$|^[a-j]10$/.test(name||''); }
  function parseSquareToken(token){
    const t=String(token||'').toLowerCase();
    if(/^[a-j][1-9]$/.test(t)||/^[a-j]10$/.test(t)) return t;
    return '';
  }
  function moveInfo(m){
    if(typeof m==='string') return {uci:m,from:m.slice(0,2),to:m.slice(2,4),promo:m.length>4?m[4]:''};
    if(m&&typeof m==='object') return {uci:m.uci||((m.from||'')+(m.to||'')+(m.promo||'')),from:m.from||'',to:m.to||'',promo:m.promo||'',piece:m.piece||''};
    return null;
  }
  function parse(text, legalMoves, opts){
    const raw=norm(text);
    const moves=(legalMoves||[]).map(moveInfo).filter(Boolean);
    const pieceAt=opts&&typeof opts.pieceAt==='function'?opts.pieceAt:null;
    if(!raw) return {kind:'none'};
    if(raw==='geri al'||raw==='geri'||raw==='undo') return {kind:'undo'};
    if(raw==='beraberlik'||raw==='draw'||raw==='berabere') return {kind:'draw'};
    if(raw==='istifa'||raw==='resign') return {kind:'resign'};
    if(raw==='tahtayı çevir'||raw==='tahtayi cevir'||raw==='flip') return {kind:'flip'};
    if(raw==='son hamleyi söyle'||raw==='son hamleyi soyle'||raw==='repeat last') return {kind:'repeatLast'};
    if(raw==='sesli hamleyi kapat'||raw==='sesli hamleyi kapat'||raw==='disable voice'||raw==='voice off') return {kind:'disable'};
    if(raw==='kısa rok'||raw==='kisa rok'||raw==='o-o'||raw==='kısa castling') return {kind:'castle',side:'K'};
    if(raw==='uzun rok'||raw==='o-o-o'||raw==='uzun castling') return {kind:'castle',side:'Q'};
    const promoMatch=raw.match(/^terfi (vezir|kale|fil|at|queen|rook|bishop|knight)$/);
    if(promoMatch) return {kind:'promotion',piece:promoWords[promoMatch[1]]};
    // Direct UCI: e2e4 or e2 e4.
    let m=raw.match(/^([a-j][1-9]|[a-j]10)\s*([a-j][1-9]|[a-j]10)([qrbn])?$/);
    if(m){
      const from=m[1], to=m[2], promo=(m[3]||'').toUpperCase();
      const cands=moves.filter(x=>x.from===from&&x.to===to&&(!promo||(x.promo||'').toUpperCase()===promo));
      if(cands.length===1) return {kind:'move',from,to,promo:promo||cands[0].promo||''};
      if(cands.length>1) return {kind:'ambiguous',candidates:cands.map(x=>x.uci)};
      return {kind:'illegal',text:raw};
    }
    // Piece + destination: "at f3".
    m=raw.match(/^(at|şah|sah|fil|kale|vezir|piyon|knight|king|bishop|rook|queen|pawn)\s+([a-j][1-9]|[a-j]10)$/);
    if(m){
      const piece=pieceWords[m[1]], to=m[2];
      let cands=moves.filter(x=>x.to===to);
      if(pieceAt) cands=cands.filter(x=>String(pieceAt(x.from)||'').toUpperCase()===piece);
      else cands=cands.filter(x=>x.piece?String(x.piece).toUpperCase()===piece:true);
      if(cands.length===1) return {kind:'move',from:cands[0].from,to,promo:cands[0].promo||''};
      if(cands.length>1) return {kind:'ambiguous',candidates:cands.map(x=>x.uci)};
      return {kind:'illegal',text:raw};
    }
    return {kind:'unknown',text:raw};
  }
  const GSVoice={
    parse,
    supported:typeof window!=='undefined'&&!!(window.SpeechRecognition||window.webkitSpeechRecognition),
    synth:typeof window!=='undefined'&&!!window.speechSynthesis,
    recognition:null,
    enabled:false,
    utterances:[],
    init(options){
      this.options=options||{};
      return this;
    },
    enable(){
      if(!this.supported||this.enabled) return !!this.supported;
      const Ctor=window.SpeechRecognition||window.webkitSpeechRecognition;
      const rec=new Ctor();
      rec.lang='tr-TR'; rec.continuous=true; rec.interimResults=false;
      rec.onresult=ev=>{
        for(let i=ev.resultIndex;i<ev.results.length;i++){
          const text=ev.results[i][0]&&ev.results[i][0].transcript;
          if(!text)continue;
          const cmd=parse(text,this.options.legalMoves?this.options.legalMoves():[],{pieceAt:this.options.pieceAt});
          if(cmd.kind==='disable'){ this.disable(); break; }
          if(this.options.onCommand) this.options.onCommand(cmd,text);
        }
      };
      rec.onerror=()=>{ if(this.options.onError) this.options.onError(); };
      rec.onend=()=>{ if(this.enabled&&!document.hidden&&this.options.active!==false){ try{rec.start();}catch(e){} } };
      this.recognition=rec; this.enabled=true;
      try{rec.start();}catch(e){ this.enabled=false; return false; }
      return true;
    },
    disable(){
      this.enabled=false;
      if(this.recognition){ try{this.recognition.stop();}catch(e){} this.recognition=null; }
      this.cancelSpeech();
      if(this.options&&this.options.onDisable) this.options.onDisable();
    },
    stop(){ if(this.recognition){ try{this.recognition.stop();}catch(e){} } },
    announce(text){
      if(!this.synth||!text||!this.enabled) return;
      if(this.utterances.length>=2){ this.utterances.shift(); window.speechSynthesis.cancel(); }
      const u=new SpeechSynthesisUtterance(String(text));
      u.lang='tr-TR'; this.utterances.push(u);
      u.onend=()=>{ this.utterances=this.utterances.filter(x=>x!==u); };
      window.speechSynthesis.speak(u);
    },
    cancelSpeech(){ this.utterances=[]; if(this.synth) window.speechSynthesis.cancel(); }
  };
  if(typeof window!=='undefined') window.GSVoice=GSVoice;
  if(typeof module!=='undefined'&&module.exports) module.exports=GSVoice;
})();
