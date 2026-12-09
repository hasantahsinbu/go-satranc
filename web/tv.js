/*
 * Live Chess TV shared controller.
 *
 * One module instance owns at most one EventSource for both `/tv` and the
 * compact `#tvCard` on `/`. Rendering uses textContent and GSBoard's
 * incremental square renderer; the board itself is never an interactive
 * surface and the reaction overlay never receives pointer events.
 */
(function(){
  const GSTV = window.GSTV = window.GSTV || {};
  const REACTIONS = ['🔥', '👏', '😱', '🤔', '👑'];
  const REACTION_LABELS = { '🔥': 'Ateş', '👏': 'Alkış', '😱': 'Şaşkınlık', '🤔': 'Düşünüyor', '👑': 'Kral' };
  const MAX_BURSTS = 24;

  let source = null;
  let pollTimer = null;
  let connected = false;
  let snapshot = null;
  let snapshotAt = 0;
  let lastTickAt = 0;
  let reactionCount = 0;
  let summaryTimer = null;
  let dest = null;

  const $ = id => (typeof document !== 'undefined' ? document.getElementById(id) : null);
  const clockNow = () => Date.now();

  function pageIsTV(){
    return !!(document.body && document.body.dataset && document.body.dataset.page === 'tv') || !!$('tvContent');
  }
  function setText(id, text){
    const el = $(id);
    if(el) el.textContent = text == null ? '' : String(text);
  }
  function setHidden(id, hidden){
    const el = $(id);
    if(el) el.hidden = !!hidden;
  }
  function formatClock(ms){
    if(ms == null) return '—';
    const value = Math.max(0, Math.floor(Number(ms) || 0));
    if(value >= 3600000){
      const h = Math.floor(value / 3600000);
      const m = Math.floor((value % 3600000) / 60000);
      return h + ':' + String(m).padStart(2, '0') + ':' + String(Math.floor((value % 60000) / 1000)).padStart(2, '0');
    }
    return Math.floor(value / 60000) + ':' + String(Math.floor((value % 60000) / 1000)).padStart(2, '0');
  }
  function featured(snap){
    return !!(snap && typeof snap === 'object' && (snap.roomId || snap.fen || snap.board));
  }
  function currentClock(side){
    if(!snapshot || !snapshot.clocks) return null;
    const clocks = snapshot.clocks;
    let value = clocks[side];
    if(value == null) return null;
    const active = clocks.active === 'w' || clocks.active === 'b' ? clocks.active : snapshot.turn;
    const running = clocks.running !== false;
    if(running && active === side && snapshotAt){
      const elapsed = Math.max(0, clockNow() - snapshotAt);
      value = Math.max(0, value - elapsed);
    }
    return value;
  }
  function renderBoardInto(id, lastMove, orientation){
    const host = $(id);
    if(!host || !window.GSBoard || !window.GSBoard.renderSquares) return;
    const board = snapshot && Array.isArray(snapshot.board) ? snapshot.board : new Array(64).fill(0);
    const pieceEl = window.GS && window.GS.makePieceEl ? window.GS.makePieceEl : null;
    window.GSBoard.renderSquares(host, board, {
      orientation: orientation || 'w',
      lastMove: lastMove || null
    }, pieceEl);
    if(id==='tvBoard'&&window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(host,()=>{});
  }
  function renderMoves(){
    const host = $('tvMoves');
    if(!host) return;
    host.textContent = '';
    const moves = snapshot && Array.isArray(snapshot.moves) ? snapshot.moves : [];
    if(!moves.length){
      const empty = document.createElement('span');
      empty.className = 'muted';
      empty.textContent = 'Henüz hamle yok';
      host.appendChild(empty);
      return;
    }
    moves.forEach((san, index) => {
      if(index % 2 === 0){
        const num = document.createElement('span');
        num.className = 'tv-move-num';
        num.textContent = (index / 2 + 1) + '.';
        host.appendChild(num);
      }
      const cell = document.createElement('span');
      cell.className = 'tv-move-san';
      cell.textContent = String(san == null ? '' : san);
      host.appendChild(cell);
    });
  }
  function renderStatus(){
    const parts = [];
    if(snapshot.variant) parts.push(String(snapshot.variant));
    if(snapshot.timeControl) parts.push(String(snapshot.timeControl));
    if(snapshot.status) parts.push(String(snapshot.status));
    if(snapshot.resultReason) parts.push(String(snapshot.resultReason));
    const text = parts.join(' · ') || 'Canlı';
    setText('tvStatus', text);
    setText('tvStatusSide', snapshot.status ? (snapshot.status + (snapshot.resultReason ? ' · ' + snapshot.resultReason : '')) : text);
    setText('tvCardStatus', text);
    setText('tvVariant', snapshot.variant || 'standard');
    setText('tvTimeControl', snapshot.timeControl || '—');
    const spectators = Number(snapshot.spectatorCount);
    setText('tvSpectators', (Number.isFinite(spectators) ? Math.max(0, spectators) : 0) + ' izleyici');
  }
  function renderPlayers(){
    const white = snapshot.white || {}, black = snapshot.black || {};
    const rating = p => (Number(p.rating) > 0 ? p.rating : 1500);
    setText('tvWhiteName', white.name || 'Beyaz');
    setText('tvWhiteRating', rating(white));
    setText('tvBlackName', black.name || 'Siyah');
    setText('tvBlackRating', rating(black));
    setText('tvCardWhite', (white.name || 'Beyaz') + ' · ' + rating(white));
    setText('tvCardBlack', (black.name || 'Siyah') + ' · ' + rating(black));
    const clockText = formatClock(currentClock('w')) + ' / ' + formatClock(currentClock('b'));
    setText('tvCardClock', clockText);
    ['tvWhiteName', 'tvBlackName'].forEach((id, i) => {
      const el = $(id);
      if(el) el.title = (i === 0 ? 'Beyaz' : 'Siyah') + ' oyuncu';
    });
    // Berserk markers are text, never colour-only.
    setBadge('tvWhiteBerserk', !!(white.berserk || white.onFire === true));
    setBadge('tvBlackBerserk', !!(black.berserk || black.onFire === true));
  }
  function setBadge(id, show){
    const el = $(id);
    if(!el) return;
    el.hidden = !show;
    if(show) el.textContent = '⚡';
  }
  function renderClocks(){
    setText('tvWhiteClock', formatClock(currentClock('w')));
    setText('tvBlackClock', formatClock(currentClock('b')));
    const active = snapshot.clocks && snapshot.clocks.active;
    const top = $('tvWhiteClock'), bottom = $('tvBlackClock');
    if(top) top.classList.toggle('active', active === 'w');
    if(bottom) bottom.classList.toggle('active', active === 'b');
    setText('tvCardClock', formatClock(currentClock('w')) + ' / ' + formatClock(currentClock('b')));
  }
  function renderRoomLink(){
    const href = snapshot.roomId ? '/?room=' + encodeURIComponent(String(snapshot.roomId)) : null;
    ['tvRoomLink'].forEach(id => {
      const el = $(id);
      if(!el) return;
      if(href){ el.href = href; el.hidden = false; } else { el.removeAttribute('href'); el.hidden = true; }
    });
    ['tvWhiteName', 'tvBlackName'].forEach(id => {
      const el = $(id);
      if(!el) return;
      el.dataset.roomHref = href || '';
      el.tabIndex = href ? 0 : -1;
      el.style.cursor = href ? 'pointer' : '';
      el.title = href ? 'Masaya git' : '';
      if(href && !el.dataset.playerLink){
        el.dataset.playerLink = '1';
        const go = () => { if(el.dataset.roomHref) location.href = el.dataset.roomHref; };
        el.addEventListener('click', go);
        el.addEventListener('keydown', event => {
          if(event.key === 'Enter' || event.key === ' '){ event.preventDefault(); go(); }
        });
      }
    });
  }
  function render(){
    const has = featured(snapshot);
    setHidden('tvContent', !has);
    setHidden('tvEmpty', has);
    setHidden('tvReactionBar', !has);
    setHidden('tvCard', !has);
    if(!has){
      setText('tvStatus', 'Şu anda canlı maç yok');
      reactionCount = 0;
      const host = $('tvReactions');
      if(host) host.textContent = '';
      return;
    }
    renderBoardInto('tvBoard', snapshot.lastMove, 'w');
    renderBoardInto('tvCardBoard', snapshot.lastMove, 'w');
    renderPlayers();
    renderClocks();
    renderMoves();
    renderStatus();
    renderRoomLink();
    const summary = $('tvLiveSummary');
    if(summary && !reactionCount) summary.textContent = 'İzleyici tepkileri hazır';
  }
  function applySnapshot(next){
    snapshot = featured(next) ? next : null;
    snapshotAt = clockNow();
    lastTickAt = snapshotAt;
    render();
  }
  function handleFeatured(payload){
    if(payload && Object.prototype.hasOwnProperty.call(payload, 'featured')) applySnapshot(payload.featured);
    else applySnapshot(payload);
  }
  function handleTick(payload){
    if(!snapshot) return;
    if(payload && payload.roomId && snapshot.roomId && payload.roomId !== snapshot.roomId) return;
    lastTickAt = clockNow();
    renderClocks();
  }
  function reactionAllowed(emoji){
    return REACTIONS.indexOf(emoji) >= 0;
  }
  function burstX(value){
    const n = Number(value);
    if(!Number.isFinite(n)) return 50;
    if(n >= 0 && n <= 1) return n * 100;
    return Math.max(4, Math.min(96, n));
  }
  function showBurst(emoji, x){
    if(!pageIsTV()) return;
    const host = $('tvReactions');
    if(!host) return;
    while(host.childElementCount > MAX_BURSTS) host.removeChild(host.firstChild);
    const burst = document.createElement('span');
    burst.className = 'tv-burst';
    burst.textContent = String(emoji);
    burst.style.left = burstX(x) + '%';
    host.appendChild(burst);
    setTimeout(() => { if(burst.parentNode) burst.parentNode.removeChild(burst); }, 2000);
  }
  function scheduleSummary(){
    if(summaryTimer) return;
    summaryTimer = setTimeout(() => {
      summaryTimer = null;
      const el = $('tvLiveSummary');
      if(el) el.textContent = reactionCount + ' izleyici tepkisi';
    }, 350);
  }
  function handleReaction(payload){
    if(!payload) return;
    if(snapshot && payload.roomId && snapshot.roomId && payload.roomId !== snapshot.roomId) return;
    const emoji = String(payload.emoji || '');
    if(!reactionAllowed(emoji)) return;
    reactionCount++;
    showBurst(emoji, payload.x);
    scheduleSummary();
  }
  function parseEvent(event){
    try{ return JSON.parse(event.data); }catch(e){ return null; }
  }
  function closeSource(){
    if(source){ try{ source.close(); }catch(e){} source = null; }
    if(pollTimer){ clearTimeout(pollTimer); pollTimer = null; }
    if(summaryTimer){ clearTimeout(summaryTimer); summaryTimer = null; }
    connected = false;
  }
  function fetchSnapshot(){
    const api = window.GS && window.GS.api;
    const request = api ? api('/api/tv/featured') : fetch('/api/tv/featured').then(r => r.json());
    return Promise.resolve(request).then(data => {
      if(data && data.ok) handleFeatured(data);
      return data;
    }).catch(() => null);
  }
  function connect(){
    if(connected) return;
    connected = true;
    if(typeof EventSource === 'undefined'){
      const loop = () => { fetchSnapshot(); pollTimer = setTimeout(loop, 3000); };
      loop();
      return;
    }
    try{
      source = new EventSource('/api/tv/events');
      source.addEventListener('tv_featured', event => handleFeatured(parseEvent(event)));
      source.addEventListener('tv_tick', event => handleTick(parseEvent(event)));
      source.addEventListener('tv_reaction', event => handleReaction(parseEvent(event)));
      source.onerror = () => {
        // The browser reconnects EventSource automatically; a snapshot fetch
        // keeps the card fresh if the stream cannot be established at all.
        if(source && source.readyState === 2) fetchSnapshot();
      };
    }catch(e){
      connected = false;
      fetchSnapshot();
    }
  }
  function disconnect(){
    closeSource();
  }
  function sendReaction(emoji){
    if(!reactionAllowed(emoji)) return Promise.resolve({ ok: false, error: 'Geçersiz tepki' });
    if(!snapshot || !snapshot.roomId) {
      toast('Canlı maç yok');
      return Promise.resolve({ ok: false, error: 'Canlı maç yok' });
    }
    const body = { roomId: snapshot.roomId, emoji: emoji };
    const api = window.GS && window.GS.api;
    const request = api ? api('/api/tv/reaction', body) : fetch('/api/tv/reaction', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
    }).then(r => r.json());
    return Promise.resolve(request).then(data => {
      if(!data || !data.ok){
        const message = data && data.error ? data.error : 'Tepki gönderilemedi';
        toast(message);
      }
      return data;
    }).catch(() => {
      toast('Tepki gönderilemedi');
      return { ok: false, error: 'network' };
    });
  }
  function bubble(emoji){
    showBurst(emoji, 45 + Math.random() * 10);
  }
  function toast(message){
    if(window.GS && window.GS.toast) { window.GS.toast(message); return; }
    const el = $('tvLiveSummary');
    if(el) el.textContent = message;
  }
  function wireReactions(){
    const host = $('tvReactionBar');
    if(!host || host.dataset.wired) return;
    host.dataset.wired = '1';
    if(!host.querySelector('[data-tv-emoji]')){
      REACTIONS.forEach(emoji => {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'tv-reaction-btn';
        button.setAttribute('data-tv-emoji', emoji);
        button.setAttribute('aria-label', REACTION_LABELS[emoji] + ' tepkisi gönder');
        button.title = REACTION_LABELS[emoji];
        button.textContent = emoji;
        host.appendChild(button);
      });
    }
    host.addEventListener('click', event => {
      const button = event.target && event.target.closest ? event.target.closest('[data-tv-emoji]') : null;
      if(!button) return;
      const emoji = button.getAttribute('data-tv-emoji');
      bubble(emoji);
      sendReaction(emoji);
    });
  }
  function mount(){
    if(!$('tvContent') && !$('tvCard')) return false;
    dest = pageIsTV() ? 'tv' : 'card';
    wireReactions();
    render();
    fetchSnapshot();
    connect();
    return true;
  }
  window.addEventListener('pagehide', disconnect);
  window.addEventListener('beforeunload', disconnect);

  GSTV.connect = connect;
  GSTV.disconnect = disconnect;
  GSTV.mount = mount;
  GSTV.sendReaction = sendReaction;
  GSTV.applySnapshot = applySnapshot;
  GSTV.handleFeatured = handleFeatured;
  GSTV.handleTick = handleTick;
  GSTV.handleReaction = handleReaction;
  GSTV.reactionAllowed = reactionAllowed;
  GSTV.formatClock = formatClock;
  GSTV.isFeatured = featured;
  GSTV.REACTIONS = REACTIONS.slice();
  Object.defineProperty(GSTV, 'snapshot', { get: () => snapshot });
  Object.defineProperty(GSTV, 'connected', { get: () => connected });

  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', mount, { once: true });
  else mount();
})();
