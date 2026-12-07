/*
 * Coordinate speed trainer shared helpers.
 *
 * These functions are deliberately pure (no DOM, no clocks, no storage) so the
 * node:vm smoke test can drive every scoring edge case deterministically. The
 * page controller in web/pages/coordinates.js owns rendering and persistence.
 */
(function(){
  const ROOT = window.GSCoordinates = window.GSCoordinates || {};
  const FILES = 'abcdefgh';
  const SQUARES = [];
  for(let rank=1;rank<=8;rank++){
    for(let file=0;file<8;file++) SQUARES.push(FILES[file] + rank);
  }
  const DURATION_MS = 30000;
  const clamp = (value,min,max) => Math.max(min,Math.min(max,value));

  ROOT.SQUARES = SQUARES.slice();
  ROOT.DURATION_MS = DURATION_MS;
  ROOT.storageKey = orientation => 'coordinates.best.' + (orientation === 'b' ? 'b' : 'w');

  // pickTarget never returns the square the user has just hit, so a correct
  // tap always visibly advances the drill.
  ROOT.pickTarget = function(previousSquare, rng){
    const random = typeof rng === 'function' ? rng : Math.random;
    const roll = () => clamp(Number(random()) || 0, 0, 0.999999);
    let index = Math.floor(roll() * 64);
    if(SQUARES[index] === previousSquare){
      index = (index + 1 + Math.floor(roll() * 63)) % 64;
      if(SQUARES[index] === previousSquare) index = (index + 1) % 64;
    }
    return SQUARES[index];
  };

  ROOT.newState = function(now, orientation){
    return {
      startedAt: now,
      deadline: now + DURATION_MS,
      target: '',
      promptAt: now,
      hits: 0,
      misses: 0,
      attempts: 0,
      totalMs: 0,
      lastReaction: 0,
      lastCorrect: null,
      orientation: orientation === 'b' ? 'b' : 'w',
      finished: false
    };
  };

  // scoreAttempt returns a new state object; the input state is never mutated.
  ROOT.scoreAttempt = function(state, square, now){
    if(!state || state.finished || now >= state.deadline) return Object.assign({}, state, {late:true});
    const correct = !!square && square === state.target;
    const next = Object.assign({}, state);
    next.attempts = (state.attempts || 0) + 1;
    next.lastCorrect = correct;
    next.lastResult = correct ? 'hit' : 'miss';
    if(correct){
      const reaction = Math.max(0, Number(now) - Number(state.promptAt || now));
      next.hits = (state.hits || 0) + 1;
      next.totalMs = (state.totalMs || 0) + reaction;
      next.lastReaction = reaction;
      next.promptAt = now;
    }else{
      next.misses = (state.misses || 0) + 1;
      next.lastReaction = 0;
    }
    next.accuracy = next.attempts ? Math.round((next.hits / next.attempts) * 1000) / 10 : 0;
    next.avgMs = next.hits ? Math.round(next.totalMs / next.hits) : 0;
    return next;
  };

  ROOT.timeLeft = function(state, now){
    if(!state) return 0;
    return clamp(Number(state.deadline) - Number(now), 0, DURATION_MS);
  };

  ROOT.finalize = function(state, now){
    const at = now == null ? (state && Number.isFinite(state.deadline) ? state.deadline : Date.now()) : now;
    const hits = state ? (state.hits || 0) : 0;
    const misses = state ? (state.misses || 0) : 0;
    const attempts = hits + misses;
    const avgMs = hits ? Math.round((state.totalMs || 0) / hits) : 0;
    const accuracy = attempts ? Math.round((hits / attempts) * 1000) / 10 : 0;
    return {
      score: hits,
      hits: hits,
      misses: misses,
      attempts: attempts,
      accuracy: accuracy,
      avgMs: avgMs,
      avgReactionMs: avgMs,
      avgReaction: avgMs,
      elapsedMs: state ? clamp(Number(at) - Number(state.startedAt), 0, DURATION_MS) : 0,
      best: hits
    };
  };

  ROOT.parseBest = function(raw){
    const value = parseInt(raw, 10);
    return Number.isFinite(value) && value >= 0 ? value : 0;
  };
})();
