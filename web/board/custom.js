(function(){
  const board=(window.GSBoardCustom=window.GSBoardCustom||{});
  const glyphs={K:'♔',Q:'♕',R:'♖',B:'♗',N:'♘',P:'♙',k:'♚',q:'♛',r:'♜',b:'♝',n:'♞',p:'♟',A:'A',C:'C',M:'M',H:'H'};
  function pieceLetter(code){ return glyphs[code]||code||''; }
  board.render=function(host, opts){
    if(!host) return;
    const width=opts.width|0, height=opts.height|0;
    const rows=opts.board||[];
    host.style.setProperty('--files',String(width));
    host.style.setProperty('--ranks',String(height));
    host.innerHTML='';
    for(let rank=height-1;rank>=0;rank--){
      for(let file=0;file<width;file++){
        const sq=document.createElement('button');
        sq.type='button';
        sq.className='variant-square '+(((file+rank)&1)?'dark':'light');
        if(opts.selected&&opts.selected.file===file&&opts.selected.rank===rank) sq.classList.add('selected');
        sq.dataset.file=String(file); sq.dataset.rank=String(rank);
        sq.dataset.sq=String.fromCharCode(97+file)+(rank+1);
        const code=rows[rank]&&rows[rank][file]?rows[rank][file]:'';
        const TR={P:'piyon',N:'at',B:'fil',R:'kale',Q:'vezir',K:'şah',A:'başpiskopos',C:'şansölye',M:'amazon',H:'gece binicisi'};
        sq.setAttribute('aria-label',String.fromCharCode(97+file)+(rank+1)+' '+(code?((code===code.toUpperCase()?'beyaz ':'siyah ')+(TR[code.toUpperCase()]||code.toUpperCase())):'boş'));
        sq.textContent=rows[rank]&&rows[rank][file]?pieceLetter(rows[rank][file]):'';
        sq.addEventListener('click',()=>{ if(opts.onSquare) opts.onSquare(file,rank); });
        sq.addEventListener('keydown',ev=>{
          let f=file,r=rank;
          if(ev.key==='ArrowLeft')f--; else if(ev.key==='ArrowRight')f++;
          else if(ev.key==='ArrowUp')r++; else if(ev.key==='ArrowDown')r--;
          else if(ev.key==='Home')f=0; else if(ev.key==='End')f=width-1; else return;
          ev.preventDefault();
          const next=host.querySelector('[data-file="'+f+'"][data-rank="'+r+'"]');
          if(next) next.focus();
        });
        host.appendChild(sq);
      }
    }
  };
  board.parseFEN=function(fen,width,height){
    const rows=[];
    const placement=(fen||'').split(' ')[0];
    const raw=placement?placement.split('/'):[];
    for(let rank=height-1;rank>=0;rank--){
      const text=raw[height-1-rank]||'';
      const row=[];
      for(let i=0;i<text.length;){
        const ch=text[i];
        if(ch>='1'&&ch<='9'){ const n=parseInt(ch,10); for(let k=0;k<n;k++) row.push(''); i++; continue; }
        row.push(ch); i++;
      }
      while(row.length<width) row.push('');
      rows[rank]=row.slice(0,width);
    }
    return rows;
  };
  board.toFEN=function(rows,width,height,rest){
    const parts=[];
    for(let rank=height-1;rank>=0;rank--){
      let text='',empty=0;
      for(let file=0;file<width;file++){
        const ch=(rows[rank]&&rows[rank][file])||'';
        if(!ch){empty++;continue;}
        if(empty){text+=String(empty);empty=0;}
        text+=ch;
      }
      if(empty)text+=String(empty);
      parts.push(text);
    }
    return parts.join('/')+' '+(rest||'w - - 0 1');
  };
})();
