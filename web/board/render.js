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
  // Squares live inside role="row" wrappers (visual rows) so the host's
  // role="grid" satisfies the ARIA grid pattern: gridcell -> row -> grid.
  const registry=new WeakMap();
  const MANAGED=new Set(['sq','dark','light','last','check','selected','target','capture','premove','premove-1','premove-2','premove-3','premove-src']);
  const sqName=idx=>String.fromCharCode(97+(idx&7))+String((idx>>3)+1);
  const PIECE_TR={1:'piyon',2:'at',3:'fil',4:'kale',5:'vezir',6:'şah'};
  board.pieceNameTr=pc=>{
    const abs=Math.abs(pc||0);
    if(!abs||!PIECE_TR[abs]) return '';
    return (pc>0?'beyaz ':'siyah ')+PIECE_TR[abs];
  };
  let helpSeq=0;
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
    if(entry&&entry.nodes.length===64&&entry.rows.length===8&&
       entry.rows.every(r=>r.parentNode===host)&&
       entry.nodes.every(n=>n.parentNode&&entry.rows.indexOf(n.parentNode)>=0)) return entry;
    entry={nodes:new Array(64),parts:new Array(64),rows:[],state:new Array(64).fill(null),order:''};
    for(let r=0;r<8;r++){
      const row=document.createElement('div');
      row.className='board-row';
      row.setAttribute('role','row');
      row.setAttribute('aria-rowindex',String(r+1));
      host.appendChild(row);
      entry.rows.push(row);
    }
    for(let idx=0;idx<64;idx++){
      const rank=idx>>3,file=idx&7;
      const cell=document.createElement('div');
      cell.className='sq '+((rank+file)%2===0?'dark':'light');
      cell.dataset.sq=sqName(idx);
      cell.setAttribute('role','gridcell');
      cell.setAttribute('aria-colindex',String(file+1));
      cell.tabIndex=-1;
      const holder=document.createElement('span');
      holder.className='piece-holder';
      holder.setAttribute('aria-hidden','true');
      const rankLbl=document.createElement('span');
      rankLbl.className='coord coord-rank'; rankLbl.textContent=String(rank+1);
      rankLbl.setAttribute('aria-hidden','true');
      const fileLbl=document.createElement('span');
      fileLbl.className='coord coord-file'; fileLbl.textContent=String.fromCharCode(97+file);
      fileLbl.setAttribute('aria-hidden','true');
      const preNum=document.createElement('span');
      preNum.className='premove-num'; preNum.hidden=true;
      preNum.setAttribute('aria-hidden','true');
      cell.appendChild(holder); cell.appendChild(rankLbl);
      cell.appendChild(fileLbl); cell.appendChild(preNum);
      entry.nodes[idx]=cell;
      entry.parts[idx]={holder,rankLbl,fileLbl,preNum};
      entry.rows[rank].appendChild(cell);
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
    host.setAttribute('aria-rowcount','8');
    host.setAttribute('aria-colcount','8');
    if(!host.getAttribute('aria-label')||host.getAttribute('aria-label')==='Chessboard') host.setAttribute('aria-label','Satranç tahtası');
    host.setAttribute('aria-keyshortcuts','ArrowUp ArrowDown ArrowLeft ArrowRight Home End PageUp PageDown Enter');
    // One visually-hidden instruction note per host, placed next to the board
    // so it never becomes an invalid extra child of the grid.
    if(!host.dataset||!host.dataset.boardHelp){
      try{
        const help=document.createElement('span');
        help.className='sr-only';
        help.id='boardHelp'+(++helpSeq);
        help.textContent='Satranç tahtası. Ok tuşlarıyla kareler arasında gezinir, Enter ile kareyi seçersiniz. Home ve End satırın başına ve sonuna gider.';
        if(host.parentNode) host.parentNode.appendChild(help);
        host.setAttribute('aria-describedby',help.id);
        if(host.dataset) host.dataset.boardHelp=help.id;
      }catch(e){}
    }
    if(host.classList&&host.classList.toggle) host.classList.toggle('no-coords',!!opts.hideCoords);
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
      let label=sq+' '+(pc===0?'boş':board.pieceNameTr(pc));
      if(state.selected) label+=', seçili';
      if(state.target) label+=', hedef kare';
      if(state.capture) label+=', yakalama hedefi';
      if(state.check) label+=', şah altında';
      if(state.last) label+=', son hamle';
      if(state.premove) label+=', ön hamle '+state.premoveIndex;
      if(cell.getAttribute('aria-label')!==label) cell.setAttribute('aria-label',label);
      const selVal=String(!!state.selected);
      if(cell.getAttribute('aria-selected')!==selVal) cell.setAttribute('aria-selected',selVal);
      const rowVal=String(row+1), colVal=String(col+1);
      if(cell.getAttribute('aria-rowindex')!==rowVal) cell.setAttribute('aria-rowindex',rowVal);
      if(cell.getAttribute('aria-colindex')!==colVal) cell.setAttribute('aria-colindex',colVal);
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
    // Flipping reorders existing row/cell nodes; it never replaces them.
    const key=order.join(',');
    if(entry.order!==key){
      for(let vr=0;vr<8;vr++){
        const rowEl=entry.rows[vr];
        host.appendChild(rowEl);
        for(let vc=0;vc<8;vc++) rowEl.appendChild(entry.nodes[order[vr*8+vc]]);
      }
      entry.order=key;
    }
  };
  board.drawArrows=(svg,arrows,orientation,width)=>{
    if(!svg) return;
    // Remove only previous arrows. Squares drawn by drawSquares must survive
    // (the puzzle-hint bug came from wiping the whole overlay here).
    const kids=svg.childNodes?Array.from(svg.childNodes):(svg.children?Array.from(svg.children):[]);
    kids.forEach(child=>{
      const cls=child.getAttribute?child.getAttribute('class')||'':'';
      if(cls.split(/\s+/).indexOf('anno-arrow')>=0&&svg.removeChild) svg.removeChild(child);
    });
    width=width||0.11;
    (arrows||[]).forEach(a=>{
      const p=board.xy(a.from,orientation==='b'), q=board.xy(a.to,orientation==='b');
      const mx=p.x+0.5,my=p.y+0.5,tx=q.x+0.5,ty=q.y+0.5;
      const dx=tx-mx,dy=ty-my,len=Math.hypot(dx,dy)||1,ux=dx/len,uy=dy/len;
      const ex=tx-ux*0.34,ey=ty-uy*0.34;
      const color=a.color||'#ff5a3c';
      const line=make('line',{x1:mx,y1:my,x2:ex,y2:ey,stroke:color,'stroke-width':a.width||width,'stroke-linecap':'round','stroke-opacity':'0.9','class':'anno-arrow'});
      svg.appendChild(line);
      const sx=tx-ux*0.34,sy=ty-uy*0.34,px=-uy,py=ux;
      const points=[[tx,ty],[sx+px*0.18,sy+py*0.18],[sx-px*0.18,sy-py*0.18]].map(v=>v[0].toFixed(3)+','+v[1].toFixed(3)).join(' ');
      svg.appendChild(make('polygon',{points:points,fill:color,'fill-opacity':'0.9','class':'anno-arrow'}));
    });
  };
  board.drawSquares=(svg,squares,orientation)=>{
    if(!svg) return;
    (squares||[]).forEach(a=>{
      const p=board.xy(a.sq,orientation==='b');
      svg.appendChild(make('rect',{x:p.x,y:p.y,width:1,height:1,fill:a.color||'#ffd23f','fill-opacity':'0.35','class':'anno-square'}));
    });
  };
  // Universal pointer drag-and-drop for every interactive board. A plain
  // tap never captures the pointer, so the compatibility click (and with it
  // tap-to-select + tap-to-move) fires untouched. Once the gesture crosses
  // the drag threshold the host captures the pointer, touch-action is
  // disabled for the duration of the drag only, and the following click is
  // suppressed so a drop cannot also register as a tap.
  board.enableDragDrop=(host,opts)=>{
    if(!host||!opts||host.dataset.dragDropReady) return null;
    host.dataset.dragDropReady='1';
    let drag=null, suppress=false, suppressTimer=null;
    const sqAt=(x,y)=>{
      const el=document.elementFromPoint(x,y);
      const cell=el&&el.closest?el.closest('[data-sq]'):null;
      return cell&&host.contains(cell)?cell.dataset.sq:null;
    };
    const clearDrag=(fireCancel)=>{
      const wasMoved=!!(drag&&drag.moved);
      if(drag&&drag.ghost) drag.ghost.remove();
      drag=null;
      host.style.touchAction='';
      host.classList.remove('dragging');
      // Only a real drag clears a selection. A tap loses its implicit
      // pointer capture right after pointerup; treating that
      // lostpointercapture as a cancellation would erase tap-to-select.
      if(fireCancel&&wasMoved&&opts.onCancel) opts.onCancel();
    };
    host.addEventListener('click',e=>{
      if(!suppress) return;
      suppress=false;
      e.preventDefault(); e.stopPropagation();
    },true);
    host.addEventListener('pointerdown',e=>{
      if(drag) return; // ignore additional touches
      if(e.pointerType==='mouse'&&e.button!==0) return;
      const cell=e.target&&e.target.closest?e.target.closest('[data-sq]'):null;
      if(!cell||!host.contains(cell)) return;
      const from=cell.dataset.sq;
      if(opts.canDrag&&!opts.canDrag(from,e)) return;
      drag={from:from,x:e.clientX,y:e.clientY,id:e.pointerId,moved:false,ghost:null};
      if(e.pointerType!=='mouse') host.style.touchAction='none';
      // Deliberately no setPointerCapture yet: capturing a tap retargets
      // the compatibility click to the host and the square is lost.
    });
    host.addEventListener('pointermove',e=>{
      if(!drag||e.pointerId!==drag.id) return;
      const dx=e.clientX-drag.x, dy=e.clientY-drag.y;
      if(!drag.moved&&Math.hypot(dx,dy)<6) return;
      if(!drag.moved){
        drag.moved=true;
        host.classList.add('dragging');
        try{ host.setPointerCapture(e.pointerId); }catch(err){}
        if(opts.onDragStart) opts.onDragStart(drag.from);
        const ghost=document.createElement('div');
        ghost.className='drag-ghost';
        const piece=opts.makeGhost?opts.makeGhost(drag.from):null;
        if(piece) ghost.appendChild(piece);
        document.body.appendChild(ghost);
        drag.ghost=ghost;
      }
      if(drag.ghost){
        drag.ghost.style.left=(e.clientX-26)+'px';
        drag.ghost.style.top=(e.clientY-26)+'px';
      }
      if(opts.onDragMove){ const sq=sqAt(e.clientX,e.clientY); if(sq) opts.onDragMove(sq); }
    });
    host.addEventListener('pointerup',async e=>{
      if(!drag||e.pointerId!==drag.id) return;
      const finished=drag;
      drag=null;
      host.style.touchAction='';
      host.classList.remove('dragging');
      try{ host.releasePointerCapture(finished.id); }catch(err){}
      if(finished.ghost) finished.ghost.remove();
      if(!finished.moved) return; // plain tap: let the click handler run
      suppress=true;
      clearTimeout(suppressTimer);
      suppressTimer=setTimeout(()=>{ suppress=false; },400);
      const to=sqAt(e.clientX,e.clientY);
      try{
        if(to&&opts.onDrop) await opts.onDrop(finished.from,to);
        else if(opts.onCancel) opts.onCancel();
      }catch(err){
        if(opts.onError) opts.onError(err);
        else if(opts.onCancel) opts.onCancel();
      }
    });
    const cancel=e=>{
      if(!drag) return;
      if(e&&e.pointerId!==undefined&&e.pointerId!==drag.id) return;
      clearDrag(true);
    };
    host.addEventListener('pointercancel',cancel);
    host.addEventListener('lostpointercapture',cancel);
    window.addEventListener('blur',()=>cancel({}));
    document.addEventListener('visibilitychange',()=>{ if(document.hidden) cancel({}); });
    return {cancel:()=>clearDrag(true),get drag(){return drag;}};
  };
  board.enableKeyboard=(host,activate)=>{
    if(!host||host.dataset.keyboardReady) return;
    host.dataset.keyboardReady='1';
    host.setAttribute('tabindex','0');
    host.addEventListener('keydown',e=>{
      const cells=Array.from(host.querySelectorAll('[role="gridcell"]'));
      if(!cells.length) return;
      const current=document.activeElement&&document.activeElement.dataset&&document.activeElement.dataset.sq;
      let idx=current?cells.findIndex(c=>c.dataset.sq===current):-1;
      const handled=['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','Home','End','PageUp','PageDown','Enter',' '];
      if(handled.indexOf(e.key)<0) return;
      e.preventDefault();
      // Focus is still on the board host: enter the grid at the first cell.
      if(idx<0&&e.key!=='Enter'&&e.key!==' '){ cells[0].focus(); return; }
      if(idx<0) idx=0;
      const rowStart=idx-(idx%8), rowEnd=rowStart+7, col=idx%8;
      let next=idx;
      switch(e.key){
        case 'ArrowLeft': next=Math.max(rowStart,idx-1); break;
        case 'ArrowRight': next=Math.min(rowEnd,idx+1); break;
        case 'ArrowUp': next=Math.max(0,idx-8); break;
        case 'ArrowDown': next=Math.min(cells.length-1,idx+8); break;
        case 'Home': next=rowStart; break;
        case 'End': next=rowEnd; break;
        case 'PageUp': next=col; break;
        case 'PageDown': next=cells.length-8+col; break;
        case 'Enter': case ' ': if(activate&&cells[idx].dataset.sq) activate(cells[idx].dataset.sq); return;
        default: return;
      }
      cells[next].focus();
    });
  };
})();
