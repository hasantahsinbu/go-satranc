(function(){
  const board=window.GSBoard=(window.GSBoard||{});
  const ns='http://www.w3.org/2000/svg';
  const make=(tag,attrs)=>{
    const el=document.createElementNS(ns,tag);
    Object.keys(attrs).forEach(k=>el.setAttribute(k,String(attrs[k])));
    return el;
  };
  board.xy=(sq,flip)=>{
    const f=sq.charCodeAt(0)-97, r=parseInt(sq[1],10)-1;
    return flip?{x:7-f,y:r}:{x:f,y:7-r};
  };
  board.renderSquares=(host,flat,opts,pieceEl)=>{
    if(!host) return;
    opts=opts||{};
    const flip=opts.orientation==='b';
    host.setAttribute('role','grid');
    host.setAttribute('aria-label','Chessboard');
    host.innerHTML='';
    for(let row=0;row<8;row++){
      for(let col=0;col<8;col++){
        const rank=flip?row:7-row, file=flip?7-col:col;
        const sq=String.fromCharCode(97+file)+String(rank+1);
        const pc=flat[rank*8+file]||0;
        const cell=document.createElement('div');
        cell.className='sq '+((rank+file)%2===0?'dark':'light');
        cell.dataset.sq=sq;
        cell.setAttribute('role','gridcell');
        cell.setAttribute('aria-label',sq+(pc>0?' white':' black')+' piece');
        cell.tabIndex=-1;
        if(opts.lastMove&&(opts.lastMove.from===sq||opts.lastMove.to===sq)) cell.classList.add('last');
        if(opts.checkSq===sq) cell.classList.add('check');
        if(opts.selected===sq) cell.classList.add('selected');
        if((opts.targets||[]).includes(sq)) cell.classList.add(pc!==0?'capture':'target');
        (opts.premoves||[]).forEach((m,i)=>{
          if(m.from===sq||m.to===sq){
            cell.classList.add('premove');
            cell.dataset.premoveIndex=String(i+1);
          }
        });
        if((opts.premoveSrc||'')===sq||(opts.premoves&&opts.premoves[0]&&opts.premoves[0].from===sq)) cell.classList.add('premove-src');
        if(pc!==0&&pieceEl) cell.appendChild(pieceEl(pc));
        if(cell.dataset.premoveIndex){
          const num=document.createElement('span'); num.className='premove-num';
          num.textContent=cell.dataset.premoveIndex; cell.appendChild(num);
        }
        if(col===0){const c=document.createElement('span');c.className='coord coord-rank';c.textContent=String(rank+1);cell.appendChild(c);}
        if(row===7){const c=document.createElement('span');c.className='coord coord-file';c.textContent=String.fromCharCode(97+file);cell.appendChild(c);}
        host.appendChild(cell);
      }
    }
  };
  board.drawArrows=(svg,arrows,orientation,width)=>{
    if(!svg) return;
    svg.innerHTML='';
    width=width||0.11;
    (arrows||[]).forEach(a=>{
      const p=board.xy(a.from,orientation==='b'), q=board.xy(a.to,orientation==='b');
      const mx=p.x+0.5,my=p.y+0.5,tx=q.x+0.5,ty=q.y+0.5;
      const dx=tx-mx,dy=ty-my,len=Math.hypot(dx,dy)||1,ux=dx/len,uy=dy/len;
      const ex=tx-ux*0.34,ey=ty-uy*0.34;
      const color=a.color||'#ff5a3c';
      const line=make('line',{x1:mx,y1:my,x2:ex,y2:ey,stroke:color,'stroke-width':a.width||width,'stroke-linecap':'round','stroke-opacity':'0.9'});
      svg.appendChild(line);
      const sx=tx-ux*0.34,sy=ty-uy*0.34,px=-uy,py=ux;
      const points=[[tx,ty],[sx+px*0.18,sy+py*0.18],[sx-px*0.18,sy-py*0.18]].map(v=>v[0].toFixed(3)+','+v[1].toFixed(3)).join(' ');
      svg.appendChild(make('polygon',{points:points,fill:color,'fill-opacity':'0.9'}));
    });
  };
  board.drawSquares=(svg,squares,orientation)=>{
    if(!svg) return;
    (squares||[]).forEach(a=>{
      const p=board.xy(a.sq,orientation==='b');
      svg.appendChild(make('rect',{x:p.x,y:p.y,width:1,height:1,fill:a.color||'#ffd23f','fill-opacity':'0.35'}));
    });
  };
  board.enableKeyboard=(host,activate)=>{
    if(!host||host.dataset.keyboardReady) return;
    host.dataset.keyboardReady='1';
    host.setAttribute('tabindex','0');
    host.addEventListener('keydown',e=>{
      const cells=Array.from(host.querySelectorAll('[role="gridcell"]'));
      if(!cells.length) return;
      const current=document.activeElement&&document.activeElement.dataset&&document.activeElement.dataset.sq;
      let idx=current?cells.findIndex(c=>c.dataset.sq===current):0;
      if(idx<0) idx=0;
      let next=idx;
      switch(e.key){
        case 'ArrowLeft': next=Math.max(0,idx-1); break;
        case 'ArrowRight': next=Math.min(cells.length-1,idx+1); break;
        case 'ArrowUp': next=Math.max(0,idx-8); break;
        case 'ArrowDown': next=Math.min(cells.length-1,idx+8); break;
        case 'Home': next=0; break;
        case 'End': next=cells.length-1; break;
        case 'Enter': case ' ': e.preventDefault(); if(activate&&cells[idx].dataset.sq) activate(cells[idx].dataset.sq); return;
        default: return;
      }
      e.preventDefault(); cells[next].focus();
    });
  };
})();
