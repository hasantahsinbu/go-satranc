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

  // One persistent node per board square (rank*8+file). Nodes are created
  // once per host; every subsequent render diffs state in place so pointer
  // drags and event listeners survive clock ticks and spectator updates.
  const registry=new WeakMap();
  const MANAGED=new Set(['sq','dark','light','last','check','selected','target','capture','premove','premove-1','premove-2','premove-3','premove-src']);
  const sqName=idx=>String.fromCharCode(97+(idx&7))+String((idx>>3)+1);
  function visualOrder(flip){
    const order=[];
    for(let row=0;row<8;row++)for(let col=0;col<8;col++){
      const rank=flip?row:7-row, file=flip?7-col:col;
      order.push(rank*8+file);
    }
    return order;
  }
  function ensureBoard(host){
    let entry=registry.get(host);
    if(entry&&entry.nodes.length===64&&entry.nodes.every(n=>n.parentNode===host)) return entry;
    entry={nodes:new Array(64),parts:new Array(64),state:new Array(64).fill(null),order:''};
    for(let idx=0;idx<64;idx++){
      const rank=idx>>3,file=idx&7;
      const cell=document.createElement('div');
      cell.className='sq '+((rank+file)%2===0?'dark':'light');
      cell.dataset.sq=sqName(idx);
      cell.setAttribute('role','gridcell');
      cell.tabIndex=-1;
      const holder=document.createElement('span');
      holder.className='piece-holder';
      const rankLbl=document.createElement('span');
      rankLbl.className='coord coord-rank'; rankLbl.textContent=String(rank+1);
      const fileLbl=document.createElement('span');
      fileLbl.className='coord coord-file'; fileLbl.textContent=String.fromCharCode(97+file);
      const preNum=document.createElement('span');
      preNum.className='premove-num'; preNum.hidden=true;
      cell.appendChild(holder); cell.appendChild(rankLbl);
      cell.appendChild(fileLbl); cell.appendChild(preNum);
      entry.nodes[idx]=cell;
      entry.parts[idx]={holder,rankLbl,fileLbl,preNum};
      host.appendChild(cell);
    }
    registry.set(host,entry);
    return entry;
  }
  board.squareNodes=host=>ensureBoard(host).nodes.slice();

  board.renderSquares=(host,flat,opts,pieceEl)=>{
    if(!host) return;
    opts=opts||{};
    const flip=opts.orientation==='b';
    host.setAttribute('role','grid');
    host.setAttribute('aria-label','Chessboard');
    const entry=ensureBoard(host);
    const order=visualOrder(flip);
    const targets=new Set(opts.targets||[]);
    const last=new Set([opts.lastMove&&opts.lastMove.from,opts.lastMove&&opts.lastMove.to]);
    const preIndex=new Map();
    (opts.premoves||[]).forEach((m,i)=>{
      preIndex.set(m.from,String(i+1));
      preIndex.set(m.to,String(i+1));
    });
    const preSrc=new Set([opts.premoveSrc,(opts.premoves&&opts.premoves[0]&&opts.premoves[0].from)]);

    for(let row=0;row<8;row++)for(let col=0;col<8;col++){
      const rank=flip?row:7-row,file=flip?7-col:col;
      const idx=rank*8+file;
      const cell=entry.nodes[idx],parts=entry.parts[idx];
      const pc=(flat&&flat[idx])||0;
      const sq=sqName(idx);
      const state={
        piece:pc,
        selected:opts.selected===sq,
        target:targets.has(sq)&&pc===0,
        capture:targets.has(sq)&&pc!==0,
        last:last.has(sq),
        check:opts.checkSq===sq,
        premove:preIndex.has(sq),
        premoveIndex:preIndex.get(sq)||'',
        premoveSrc:preSrc.has(sq)
      };
      const prev=entry.state[idx];
      if(prev&&state.piece!==prev.piece&&pieceEl){
        while(parts.holder.firstChild) parts.holder.removeChild(parts.holder.firstChild);
        if(state.piece!==0) parts.holder.appendChild(pieceEl(state.piece));
      }
      if(!prev&&state.piece!==0&&pieceEl) parts.holder.appendChild(pieceEl(state.piece));
      const classes=['sq',(rank+file)%2===0?'dark':'light'];
      if(state.last) classes.push('last');
      if(state.check) classes.push('check');
      if(state.selected) classes.push('selected');
      if(state.target) classes.push('target');
      if(state.capture) classes.push('capture');
      if(state.premove) classes.push('premove');
      if(state.premove) classes.push('premove-'+state.premoveIndex);
      if(state.premoveSrc) classes.push('premove-src');
      // Preserve classes owned by drag/gesture code (managed set is fixed).
      let extras=[];
      if(cell.classList&&cell.classList.forEach){
        cell.classList.forEach(c=>{ if(!MANAGED.has(c)) extras.push(c); });
      }
      const desired=classes.concat(extras).join(' ');
      if(cell.className!==desired) cell.className=desired;
      const label=sq+(pc===0?' empty':pc>0?' white piece':' black piece');
      if(cell.getAttribute('aria-label')!==label) cell.setAttribute('aria-label',label);
      const num=preIndex.get(sq)||'';
      if(parts.preNum.textContent!==num) parts.preNum.textContent=num;
      parts.preNum.hidden=!state.premove;
      parts.rankLbl.hidden=col!==0;
      parts.fileLbl.hidden=row!==7;
      if(parts.rankLbl.textContent!==String(rank+1)) parts.rankLbl.textContent=String(rank+1);
      if(parts.fileLbl.textContent!==String.fromCharCode(97+file)) parts.fileLbl.textContent=String.fromCharCode(97+file);
      if(cell.dataset.premoveIndex!==num){ if(num) cell.dataset.premoveIndex=num; else delete cell.dataset.premoveIndex; }
      entry.state[idx]=state;
    }
    // Flipping reorders existing nodes; it never replaces them.
    const key=order.join(',');
    if(entry.order!==key){
      for(const idx of order) host.appendChild(entry.nodes[idx]);
      entry.order=key;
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
