(function(){
  const GS = window.GS;
  const pages = window.GSPages = window.GSPages || {};
  const page = document.body && document.body.dataset.page || '';

  pages.coordinates = function(){
    const $ = id => document.getElementById(id);
    const C = window.GSCoordinates;
    if(!C) return { error: 'coordinates helpers missing' };
    const board = $('coordBoard');
    const orientationSelect = $('coordOrientation');
    const startBtn = $('coordStartBtn');
    const targetEl = $('coordTarget');
    const timerEl = $('coordTimer');
    const scoreEl = $('coordScore');
    const accuracyEl = $('coordAccuracy');
    const avgEl = $('coordAvg');
    const bestEl = $('coordBest');
    const lastEl = $('coordLast');
    const statusEl = $('coordStatus');

    let state = null;
    let timer = null;
    let target = '';
    let finished = false;
    let flashTimer = null;

    const clock = () => (window.performance && typeof performance.now === 'function' ? performance.now() : Date.now());
    const orientation = () => (orientationSelect && orientationSelect.value === 'b' ? 'b' : 'w');
    const setText = (el, text) => { if(el) el.textContent = text; };
    const safeGet = key => (GS && GS.safeStorageGet ? GS.safeStorageGet(key) : null);
    const safeSet = (key, value) => { if(GS && GS.safeStorageSet) GS.safeStorageSet(key, value); };
    const bestFor = o => C.parseBest(safeGet(C.storageKey(o)));

    function renderBoard(){
      if(!board || !window.GSBoard || !window.GSBoard.renderSquares) return;
      // While training is active all visual rank/file labels are hidden so
      // the player must find squares from memory, not by reading labels.
      const training = !!(state && !finished);
      window.GSBoard.renderSquares(board, new Array(64).fill(0), { orientation: orientation(), hideCoords: training }, null);
      board.setAttribute('aria-label', 'Koordinat tahtası');
      // Live states must survive a re-render because renderSquares diffs in place.
      if(target){
        const cell = board.querySelector('[data-sq="' + target + '"]');
        if(cell) cell.classList.add('coord-target');
      }
    }
    function renderTarget(){
      if(targetEl) targetEl.textContent = target || '—';
      if(board){
        board.querySelectorAll('.coord-target').forEach(el => el.classList.remove('coord-target'));
        if(target){
          const cell = board.querySelector('[data-sq="' + target + '"]');
          if(cell) cell.classList.add('coord-target');
        }
      }
    }
    function renderStats(next){
      const s = next || { hits: 0, misses: 0, totalMs: 0 };
      setText(scoreEl, String(s.hits || 0));
      const attempts = (s.hits || 0) + (s.misses || 0);
      setText(accuracyEl, attempts ? Math.round(((s.hits || 0) / attempts) * 1000) / 10 + '%' : '—');
      setText(avgEl, s.hits ? Math.round((s.totalMs || 0) / s.hits) + ' ms' : '—');
    }
    function renderBest(){
      setText(bestEl, String(bestFor(orientation())));
    }
    function setStatus(text, kind){
      if(!statusEl) return;
      statusEl.textContent = text || '';
      statusEl.className = 'muted' + (kind ? ' ' + kind : '');
    }
    function flash(cell, ok){
      if(!cell) return;
      cell.classList.remove('coord-hit', 'coord-wrong');
      // Force a reflow so a repeated quick answer re-triggers the flash.
      void cell.offsetWidth;
      cell.classList.add(ok ? 'coord-hit' : 'coord-wrong');
      if(flashTimer) clearTimeout(flashTimer);
      flashTimer = setTimeout(() => {
        flashTimer = null;
        if(cell) cell.classList.remove('coord-hit', 'coord-wrong');
      }, 220);
    }
    function clearTimer(){
      if(timer){ clearInterval(timer); timer = null; }
    }
    function newTarget(){
      target = C.pickTarget(target, Math.random);
      if(state) state.target = target;
      renderTarget();
    }
    function start(){
      clearTimer();
      const now = clock();
      state = C.newState(now, orientation());
      target = '';
      finished = false;
      newTarget();
      renderStats(state);
      renderBest();
      setText(timerEl, (C.DURATION_MS / 1000).toFixed(1) + 's');
      setText(lastEl, '');
      setStatus('Hedef kareyi bul · 30 saniye', '');
      if(startBtn) startBtn.textContent = 'Yeniden Başlat';
      if(orientationSelect) orientationSelect.disabled = true;
      renderBoard();
      renderTarget();
      timer = setInterval(() => {
        if(!state) return;
        const remaining = C.timeLeft(state, clock());
        setText(timerEl, (remaining / 1000).toFixed(1) + 's');
        if(remaining <= 0) finish();
      }, 100);
    }
    function finish(){
      if(finished) return;
      finished = true;
      clearTimer();
      const now = clock();
      const result = C.finalize(state, now);
      setText(timerEl, '0.0s');
      const previous = bestFor(orientation());
      if(result.score > previous){
        safeSet(C.storageKey(orientation()), String(result.score));
        setStatus('Yeni rekor! ' + result.score + ' puan', 'success');
      }else{
        setStatus('Süre bitti · ' + result.score + ' puan', '');
      }
      setText(lastEl, 'Son: ' + result.score + ' puan · %' + result.accuracy + ' isabet · ' + (result.avgMs ? result.avgMs + ' ms ort.' : '—'));
      renderBest();
      renderStats(state);
      target = '';
      if(state) state.target = '';
      renderTarget();
      renderBoard();
      if(startBtn) startBtn.textContent = 'Tekrar Dene';
      if(orientationSelect) orientationSelect.disabled = false;
      flashAllDone();
    }
    function flashAllDone(){
      if(!board) return;
      board.classList.add('coord-done');
      setTimeout(() => { if(board) board.classList.remove('coord-done'); }, 450);
    }
    function handleSquare(square){
      // A tap must never leave the tapped square focused: on touch devices
      // a focused gridcell swallows the next tap, freezing the drill.
      if(document.activeElement && board && board.contains(document.activeElement) && document.activeElement.blur) document.activeElement.blur();
      if(!state || finished) { setStatus('Başlamak için "Başlat" düğmesine basın', ''); return; }
      const now = clock();
      const next = C.scoreAttempt(state, square, now);
      if(next.late){ finish(); return; }
      const correct = next.hits > (state.hits || 0);
      state = next;
      const cell = board && board.querySelector('[data-sq="' + square + '"]');
      if(correct){
        flash(cell, true);
        renderStats(state);
        newTarget();
        setStatus('Doğru!', 'success');
      }else{
        flash(cell, false);
        renderStats(state);
        setStatus('Yanlış kare · hedef değişmedi', 'error');
      }
    }

    if(board){
      // Score on pointerup for a genuine tap: a focused gridcell may delay
      // or swallow the compatibility click on touch screens. The trailing
      // click is then suppressed so one tap scores exactly once.
      let downAt = null, suppressClickUntil = 0;
      board.addEventListener('pointerdown', event => {
        const cell = event.target && event.target.closest ? event.target.closest('[data-sq]') : null;
        downAt = cell && board.contains(cell) ? { sq: cell.dataset.sq, x: event.clientX, y: event.clientY } : null;
      });
      board.addEventListener('pointerup', event => {
        if(!downAt) return;
        const down = downAt; downAt = null;
        if(Math.hypot(event.clientX - down.x, event.clientY - down.y) > 12) return;
        const el = document.elementFromPoint(event.clientX, event.clientY);
        const cell = el && el.closest ? el.closest('[data-sq]') : null;
        if(!cell || !board.contains(cell) || cell.dataset.sq !== down.sq) return;
        suppressClickUntil = Date.now() + 400;
        handleSquare(cell.dataset.sq);
      });
      board.addEventListener('pointercancel', () => { downAt = null; });
      board.addEventListener('click', event => {
        if(Date.now() < suppressClickUntil) return;
        const cell = event.target && event.target.closest ? event.target.closest('[data-sq]') : null;
        if(cell && board.contains(cell)) handleSquare(cell.dataset.sq);
      });
      if(window.GSBoard && window.GSBoard.enableKeyboard){
        window.GSBoard.enableKeyboard(board, square => handleSquare(square));
      }
    }
    if(startBtn) startBtn.addEventListener('click', start);
    if(orientationSelect) orientationSelect.addEventListener('change', () => {
      renderBoard();
      renderTarget();
      renderBest();
      if(state) state.orientation = orientation();
      setStatus(orientation() === 'b' ? 'Siyah yönü · hedef etiket aynı' : 'Beyaz yönü · hedef etiket aynı', '');
    });
    window.addEventListener('pagehide', () => {
      clearTimer();
      if(flashTimer){ clearTimeout(flashTimer); flashTimer = null; }
    });

    renderBoard();
    renderStats(null);
    renderBest();
    setText(timerEl, (C.DURATION_MS / 1000).toFixed(1) + 's');
    setText(lastEl, '');
    setStatus('Başlamak için "Başlat" düğmesine basın', '');

    return {
      start, finish, handleSquare,
      get state(){ return state; },
      get target(){ return target; }
    };
  };

  if(page === 'coordinates' && typeof pages.coordinates === 'function') pages.coordinates();
})();
