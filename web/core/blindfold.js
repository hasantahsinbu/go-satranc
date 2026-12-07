/*
 * Blindfold mode core. Pure state machine plus the tiny DOM side effect that
 * hides pieces with a class; every consumer owns its own storage/clock/timer
 * adapter so the module is deterministic under node:vm smoke tests.
 *
 * Contract:
 *   const b = GSCore.blindfold.create({get,set,document,now,setTimeout,...});
 *   b.init(); b.setEnabled(true); b.peek(); b.reset();
 * Peek budget defaults to 3 per game, the reveal lasts 1.5s and a 2s
 * cooldown follows each reveal. Only the body/documentElement classes change;
 * board square nodes are never touched, so the incremental renderer and all
 * pointer/keyboard targets survive.
 */
(function(){
  const core = window.GSCore = window.GSCore || {};

  function localStorageAdapter(){
    const g = () => (window.GS && window.GS.safeStorageGet) || null;
    return {
      get: k => {
        try{
          const fn = g();
          if(fn) return fn(k);
          return localStorage.getItem(k);
        }catch(e){ return null; }
      },
      set: (k,v) => {
        try{
          const fn = window.GS && window.GS.safeStorageSet;
          if(fn) fn(k,v);
          else localStorage.setItem(k,v);
        }catch(e){}
      }
    };
  }

  function create(options){
    options = options || {};
    const doc = options.document || document;
    const storage = options.storage || (options.get && options.set
      ? { get: options.get, set: options.set }
      : localStorageAdapter());
    const now = options.now || (() => Date.now());
    const setTimer = options.setTimeout || ((fn,ms) => setTimeout(fn,ms));
    const clearTimer = options.clearTimeout || (id => clearTimeout(id));
    const budget = Math.max(1, Number(options.budget) || 3);
    const revealMs = Number(options.revealMs) || 1500;
    const cooldownMs = Number(options.cooldownMs) || 2000;
    const KEY = options.key || 'blindfoldMode';

    let enabled = false;
    let remaining = budget;
    let revealing = false;
    let cooldownUntil = 0;
    let revealTimer = null;

    function root(){
      return doc && doc.body ? doc.body : null;
    }
    function applyClass(){
      const body = root();
      if(body && body.classList) body.classList.toggle('blindfold', enabled);
      if(doc && doc.documentElement && doc.documentElement.classList)
        doc.documentElement.classList.toggle('blindfold', enabled);
      if(!enabled) peekClass(false);
    }
    function peekClass(on){
      const body = root();
      if(body && body.classList) body.classList.toggle('peek', !!on);
    }
    function notify(type, extra){
      const cb = options['on' + type];
      if(typeof cb === 'function'){
        try{ cb(Object.assign({enabled, remaining, revealing, cooldownUntil}, extra || {})); }catch(e){ if(window.console) console.warn('blindfold callback failed', e); }
      }
    }
    function init(){
      let stored = null;
      try{ stored = storage.get(KEY); }catch(e){ stored = null; }
      enabled = stored === '1' || stored === 1 || stored === true;
      remaining = budget;
      applyClass();
      notify('Change');
      return enabled;
    }
    function setEnabled(value, opts){
      enabled = !!value;
      if(!enabled){
        revealing = false;
        if(revealTimer){ clearTimer(revealTimer); revealTimer = null; }
        cooldownUntil = 0;
      }
      applyClass();
      if(!(opts && opts.persist === false)){
        try{ storage.set(KEY, enabled ? '1' : '0'); }catch(e){}
      }
      notify('Change');
      return enabled;
    }
    function toggle(){ return setEnabled(!enabled); }
    function peek(){
      if(!enabled) return {ok:false, reason:'off', remaining, revealing, cooldownUntil};
      if(revealing) return {ok:false, reason:'revealing', remaining, revealing, cooldownUntil};
      if(remaining <= 0) return {ok:false, reason:'empty', remaining, revealing, cooldownUntil};
      const t = now();
      if(t < cooldownUntil)
        return {ok:false, reason:'cooldown', wait:cooldownUntil - t, remaining, revealing, cooldownUntil};
      remaining--;
      revealing = true;
      peekClass(true);
      if(revealTimer) clearTimer(revealTimer);
      revealTimer = setTimer(() => {
        revealTimer = null;
        revealing = false;
        peekClass(false);
        cooldownUntil = now() + cooldownMs;
        notify('RevealEnd');
      }, revealMs);
      notify('Peek');
      return {ok:true, remaining, revealing, cooldownUntil};
    }
    function reset(opts){
      remaining = opts && Number.isFinite(opts.budget) ? Math.max(0, opts.budget) : budget;
      revealing = false;
      cooldownUntil = 0;
      if(revealTimer){ clearTimer(revealTimer); revealTimer = null; }
      peekClass(false);
      notify('Reset');
      return remaining;
    }
    function statusText(){
      if(!enabled) return 'Kör mod kapalı';
      if(revealing) return 'Göz atma açık · ' + (revealMs/1000).toFixed(1) + ' sn';
      if(remaining <= 0) return 'Göz atma hakkı bitti';
      const t = now();
      if(t < cooldownUntil) return 'Göz atma bekliyor · ' + Math.ceil((cooldownUntil - t)/1000) + ' sn';
      return 'Kör mod açık · ' + remaining + ' göz atma hakkı';
    }

    return {
      KEY: KEY,
      init: init,
      setEnabled: setEnabled,
      toggle: toggle,
      peek: peek,
      reset: reset,
      statusText: statusText,
      applyClass: applyClass,
      get enabled(){ return enabled; },
      get remaining(){ return remaining; },
      get revealing(){ return revealing; },
      get cooldownUntil(){ return cooldownUntil; },
      get budget(){ return budget; }
    };
  }

  core.blindfold = { create: create };
})();
