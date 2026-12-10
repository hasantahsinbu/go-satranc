(function(){
  const GS = window.GS;
  const pages = window.GSPages = window.GSPages || {};
  const page = document.body && document.body.dataset.page || '';

  pages.studies = function(){
    const $ = id => document.getElementById(id);
    const S = window.GSStudies;
    if(!S) return { error: 'study helpers missing' };
    const api = (path, body) => (GS && GS.api ? GS.api(path, body) : Promise.resolve({ ok: false, error: 'API yok' }));
    const START = S.START_FEN;
    const fmt = san => (GS && GS.formatSanTR ? GS.formatSanTR(san) : String(san == null ? '' : san));
    const genId = prefix => (prefix || 'ch-') + Math.random().toString(36).slice(2, 10);

    const state = {
      studies: [],
      study: null,
      chapter: null,
      chapterIndex: 0,
      selected: null,
      parentMap: new Map(),
      collapsed: new Set(),
      jumpNodes: [],
      fen: START,
      lastMove: null,
      variant: 'standard',
      readOnly: false,
      dirty: false,
      nodeGeneration: 0,
      loadGeneration: 0,
      mobileTab: 'board',
      shareToken: '',
      boardSelected: null,
      boardLegal: [],
      boardLegalFen: ''
    };

    function setStatus(text, kind){
      const el = $('studiesStatus');
      if(!el) return;
      el.textContent = text || '';
      el.className = 'muted studies-status' + (kind ? ' ' + kind : '');
    }
    function markDirty(value){
      state.dirty = value !== false;
      const save = $('studiesSaveBtn');
      if(save) save.textContent = state.dirty ? 'Kaydet *' : 'Kaydet';
    }
    function readOnly(){ return !!state.readOnly; }
    function confirmDiscard(){
      if(!state.dirty) return true;
      return window.confirm('Kaydedilmemiş değişiklikler var. Devam edilsin mi?');
    }
    function normalizeChapter(raw){
      const chapter = S.emptyChapter(raw && raw.id, raw && raw.name || 'Bölüm', raw && raw.startFen || START);
      chapter.pgn = String(raw && raw.pgn || '');
      chapter.tree = S.normalizeTree(raw && raw.tree);
      return chapter;
    }
    function normalizeStudy(raw, options){
      const study = { id: raw && raw.id || '', name: raw && raw.name || 'Çalışma', chapters: [] };
      const chapters = raw && Array.isArray(raw.chapters) ? raw.chapters : [];
      chapters.forEach(ch => study.chapters.push(normalizeChapter(ch)));
      if(!study.chapters.length) study.chapters.push(S.emptyChapter(genId(), 'Bölüm 1'));
      study.chapters.forEach(ch => { if(!ch.id) ch.id = genId(); });
      if(options && options.shareToken) state.shareToken = options.shareToken;
      else state.shareToken = raw && raw.shareToken || '';
      return study;
    }

    /* ---------------------------------------------------------------- load */
    async function fetchStudy(id){
      try{
        const d = await api('/api/study/get?id=' + encodeURIComponent(id));
        const record = d && (d.studyRecord || d.record || d.study);
        if(d && d.ok && record) return record;
      }catch(e){}
      return state.studies.find(s => s.id === id) || null;
    }
    async function refreshStudies(){
      try{
        const d = await api('/api/study');
        state.studies = d && d.ok && Array.isArray(d.studies) ? d.studies : [];
      }catch(e){
        state.studies = [];
        setStatus('Çalışma listesi yüklenemedi', 'error');
      }
      renderStudySelect();
      return state.studies;
    }
    function renderStudySelect(){
      const select = $('studiesList');
      if(!select) return;
      select.textContent = '';
      if(!state.studies.length){
        const option = document.createElement('option');
        option.value = '';
        option.textContent = 'Kayıtlı çalışma yok';
        select.appendChild(option);
        return;
      }
      state.studies.forEach(study => {
        const option = document.createElement('option');
        option.value = study.id;
        option.textContent = study.name || 'Çalışma';
        select.appendChild(option);
      });
      if(state.study && state.study.id) select.value = state.study.id;
    }
    async function loadStudy(raw, options){
      state.loadGeneration++;
      state.study = normalizeStudy(raw, options || {});
      state.readOnly = !!(options && options.readOnly);
      state.selected = null;
      state.collapsed = new Set();
      state.chapterIndex = 0;
      renderStudySelect();
      renderChapters();
      applyReadOnly();
      await selectChapter(0, { initial: true });
      if(state.readOnly){
        setStatus('Salt okunur paylaşılan çalışma', '');
        const link = $('studiesShareLink');
        if(link) link.value = location.href;
        const row = $('studiesShareRow');
        if(row) row.hidden = false;
        const copy = $('studiesCopyShareBtn');
        if(copy) copy.hidden = false;
      }else if(state.shareToken){
        renderShareLink(state.shareToken);
      }else{
        const row = $('studiesShareRow');
        if(row) row.hidden = true;
      }
      markDirty(false);
    }
    async function loadById(id){
      if(!confirmDiscard()) return;
      const raw = await fetchStudy(id);
      if(!raw){ setStatus('Çalışma bulunamadı', 'error'); return; }
      await loadStudy(raw, {});
      setStatus('Çalışma yüklendi', 'success');
    }
    async function loadShared(token){
      try{
        const d = await api('/api/study/shared?token=' + encodeURIComponent(token));
        if(!d || !d.ok || !d.study){
          setStatus(d && d.error || 'Paylaşılan çalışma bulunamadı', 'error');
          return;
        }
        await loadStudy(d.study, { readOnly: true, shareToken: token });
      }catch(e){
        setStatus('Paylaşılan çalışma yüklenemedi', 'error');
      }
    }

    /* ------------------------------------------------------------ chapters */
    function renderChapters(){
      const host = $('studiesChapters');
      if(!host) return;
      host.textContent = '';
      const chapters = state.study ? state.study.chapters : [];
      chapters.forEach((chapter, index) => {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'studies-chapter' + (index === state.chapterIndex ? ' active' : '');
        button.setAttribute('aria-current', index === state.chapterIndex ? 'true' : 'false');
        button.disabled = false;
        const num = document.createElement('span');
        num.className = 'muted';
        num.textContent = (index + 1) + '.';
        const name = document.createElement('span');
        name.textContent = chapter.name || 'Bölüm';
        button.append(num, name);
        button.addEventListener('click', () => { selectChapter(index); });
        host.appendChild(button);
      });
    }
    async function selectChapter(index, options){
      if(!state.study) return;
      if(!(options && options.initial) && !confirmDiscard()) return;
      state.chapterIndex = Math.max(0, Math.min(index, state.study.chapters.length - 1));
      state.chapter = state.study.chapters[state.chapterIndex] || null;
      state.selected = null;
      state.collapsed = new Set();
      state.fen = state.chapter ? (state.chapter.startFen || START) : START;
      state.lastMove = null;
      if(state.chapter) state.variant = state.chapter.variant || 'standard';
      renderChapters();
      renderChapterForm();
      rebuildParents();
      renderTree();
      renderNodeEditor();
      renderBoard();
      const generated = state.loadGeneration;
      if(state.chapter && !state.chapter.tree.length && String(state.chapter.pgn || '').trim()){
        setStatus('PGN ağacı çözülüyor…', '');
        await importPgn(true);
        if(generated !== state.loadGeneration) return;
      }else{
        await selectNode(null, { keepTree: true });
      }
      setMobileTab(state.mobileTab);
    }
    function renderChapterForm(){
      const chapter = state.chapter;
      const name = $('studiesChapterName');
      const fen = $('studiesStartFen');
      const pgn = $('studiesPgn');
      if(name) name.value = chapter ? chapter.name : '';
      if(fen) fen.value = chapter ? (chapter.startFen || START) : START;
      if(pgn) pgn.value = chapter ? (chapter.pgn || '') : '';
    }

    /* ---------------------------------------------------------------- tree */
    function rebuildParents(){
      state.parentMap = S.buildParentMap(state.chapter ? state.chapter.tree : []);
      renderJump();
    }
    function renderJump(){
      const select = $('studiesJump');
      if(!select) return;
      select.textContent = '';
      const root = document.createElement('option');
      root.value = '-1';
      root.textContent = 'Başlangıç';
      select.appendChild(root);
      state.jumpNodes = [];
      const visit = list => (list || []).forEach(node => {
        if(!node) return;
        state.jumpNodes.push(node);
        const option = document.createElement('option');
        option.value = String(state.jumpNodes.length - 1);
        option.textContent = (node.ply ? node.ply + '. ' : '') + fmt(node.san);
        select.appendChild(option);
        visit(node.variations);
        visit(node.sideVariations);
      });
      visit(state.chapter ? state.chapter.tree : []);
    }
    function renderTree(){
      const host = $('studiesTree');
      if(!host) return;
      host.textContent = '';
      const tree = state.chapter ? state.chapter.tree : [];
      if(!tree.length){
        const empty = document.createElement('div');
        empty.className = 'muted';
        empty.textContent = 'Henüz hamle yok. Seçili düğümde SAN girerek ana varyant veya yan varyant ekleyin.';
        host.appendChild(empty);
        return;
      }
      const renderBranch = (node, depth) => {
        if(!node) return;
        const row = document.createElement('div');
        row.className = 'studies-node' + (node === state.selected ? ' selected' : '');
        row.style.paddingLeft = Math.min(10, depth) * 14 + 'px';
        const hasKids = (node.variations && node.variations.length) || (node.sideVariations && node.sideVariations.length);
        const toggle = document.createElement('button');
        toggle.type = 'button';
        toggle.className = 'node-toggle';
        toggle.hidden = !hasKids;
        toggle.setAttribute('aria-label', state.collapsed.has(node) ? 'Varyantı aç' : 'Varyantı kapat');
        toggle.textContent = state.collapsed.has(node) ? '▸' : '▾';
        if(hasKids){
          toggle.addEventListener('click', event => {
            event.stopPropagation();
            if(state.collapsed.has(node)) state.collapsed.delete(node); else state.collapsed.add(node);
            renderTree();
          });
        }
        const label = document.createElement('button');
        label.type = 'button';
        label.className = 'node-san';
        const nag = node.nags && node.nags.length ? ' ' + node.nags.join(' ') : '';
        label.textContent = (node.ply ? node.ply + '. ' : '') + fmt(node.san) + nag;
        label.title = 'Hamleye git' + (node.comment ? ' · not var' : '');
        label.addEventListener('click', () => selectNode(node));
        row.appendChild(toggle);
        row.appendChild(label);
        if(node.comment){
          const badge = document.createElement('span');
          badge.className = 'node-badge';
          badge.textContent = '💬';
          badge.title = 'Not';
          row.appendChild(badge);
        }
        if(node.arrows && node.arrows.length){
          const badge = document.createElement('span');
          badge.className = 'node-badge';
          badge.textContent = '↗';
          badge.title = node.arrows.length + ' ok';
          row.appendChild(badge);
        }
        if(node.highlights && node.highlights.length){
          const badge = document.createElement('span');
          badge.className = 'node-nag';
          badge.textContent = '▧';
          badge.title = node.highlights.length + ' vurgu';
          row.appendChild(badge);
        }
        host.appendChild(row);
        if(state.collapsed.has(node)) return;
        const variations = node.variations || [];
        if(variations[0]) renderBranch(variations[0], depth);
        for(let i = 1; i < variations.length; i++) renderBranch(variations[i], depth + 1);
        (node.sideVariations || []).forEach(side => renderBranch(side, depth + 1));
      };
      tree.forEach(node => renderBranch(node, 0));
    }
    function renderOverlay(){
      const svg = $('studiesOverlay');
      if(!svg || !window.GSBoard) return;
      const node = state.selected;
      const arrows = node && node.arrows ? node.arrows : [];
      const highlights = node && node.highlights ? node.highlights : [];
      window.GSBoard.drawArrows(svg, arrows, 'w', 0.11);
      window.GSBoard.drawSquares(svg, highlights.map(sq => ({ sq: sq, color: '#f6f669' })), 'w');
    }
    function boardIdxOf(sq){ return (sq.charCodeAt(0) - 97) + (parseInt(sq[1], 10) - 1) * 8; }
    function boardFlat(){
      return GS && GS.parseFENBoard ? GS.parseFENBoard(state.fen || START) : S.fenBoard(state.fen || START);
    }
    async function ensureBoardLegal(){
      if(state.boardLegalFen === state.fen && (state.boardLegal || []).length) return state.boardLegal;
      try{
        const d = await api('/api/analysis/move', { fen: state.fen || START, from: '', to: '', variant: state.variant || 'standard' });
        if(d && d.ok){ state.boardLegal = d.legalMoves || []; state.boardLegalFen = state.fen; }
      }catch(e){ state.boardLegal = []; }
      return state.boardLegal;
    }
    async function playBoardMove(from, to){
      if(!state.chapter || readOnly() || !from || !to || from === to) return null;
      const flat = boardFlat();
      const src = flat[boardIdxOf(from)] || 0;
      const rank = parseInt(String(to).slice(1), 10);
      const promo = Math.abs(src) === 1 && (rank === 1 || rank === 8) ? 'q' : '';
      let d = null;
      try{
        d = await api('/api/analysis/move', { fen: state.fen || START, from: from, to: to, promo: promo, variant: state.variant || 'standard' });
      }catch(e){ setStatus('Hamle doğrulanamadı', 'error'); return null; }
      if(!d || !d.ok){ setStatus('Geçersiz hamle', 'error'); state.boardSelected = null; renderBoard(); return null; }
      const parent = state.selected;
      let node = S.newNode(d.san || '', parent ? (Number(parent.ply) || 0) + 1 : 1);
      const existingMain = parent && parent.variations && parent.variations[0] && parent.variations[0].san === (d.san || '');
      const existingRoot = !parent && state.chapter.tree[0] && state.chapter.tree[0].san === (d.san || '');
      if(existingMain) node = parent.variations[0];
      else if(existingRoot) node = state.chapter.tree[0];
      else if(!parent){
        if(!state.chapter.tree.length) state.chapter.tree.push(node);
        else S.attachVariation(state.chapter.tree, null, node);
      }else if(!parent.variations || !parent.variations.length){
        S.attachMainline(state.chapter.tree, parent, node);
      }else{
        parent.sideVariations = parent.sideVariations || [];
        parent.sideVariations.push(node);
      }
      state.boardSelected = null;
      state.boardLegal = d.legalMoves || [];
      state.boardLegalFen = d.fen || '';
      rebuildParents();
      markDirty();
      renderTree();
      await selectNode(node);
      setStatus('Hamle eklendi: ' + fmt(d.san || ''), 'success');
      return d;
    }
    async function handleBoardSquare(sq){
      if(!sq) return;
      const flat = boardFlat();
      const pc = flat[boardIdxOf(sq)] || 0;
      const turn = (String(state.fen || START).split(' ')[1] || 'w');
      const mine = turn === 'w' ? pc > 0 : pc < 0;
      if(readOnly()){
        const name = pc === 0 ? 'boş' : window.GSBoard && window.GSBoard.pieceNameTr ? window.GSBoard.pieceNameTr(pc) : 'taş';
        setStatus(sq + ' · ' + name + ' · paylaşılan çalışma salt okunur', '');
        return;
      }
      if(state.boardSelected === null){
        if(!mine){
          const name = pc === 0 ? 'boş' : window.GSBoard && window.GSBoard.pieceNameTr ? window.GSBoard.pieceNameTr(pc) : 'taş';
          setStatus(sq + ' · ' + name, '');
          return;
        }
        await ensureBoardLegal();
        if(!(state.boardLegal || []).some(m => m.from === sq)){ setStatus(sq + ' · bu taşın hamlesi yok', 'error'); return; }
        state.boardSelected = sq;
        renderBoard();
        return;
      }
      if(sq === state.boardSelected){ state.boardSelected = null; renderBoard(); return; }
      const from = state.boardSelected;
      if((state.boardLegal || []).some(m => m.from === from && m.to === sq)){
        await playBoardMove(from, sq);
        return;
      }
      if(mine && (state.boardLegal || []).some(m => m.from === sq)){ state.boardSelected = sq; renderBoard(); return; }
      state.boardSelected = null;
      renderBoard();
    }
    function renderBoard(){
      const host = $('studiesBoard');
      if(!host) return;
      const flat = boardFlat();
      if(window.GSBoard && window.GSBoard.renderSquares){
        const targets = state.boardSelected ? (state.boardLegal || []).filter(m => m.from === state.boardSelected).map(m => m.to) : [];
        window.GSBoard.renderSquares(host, flat, {
          orientation: 'w',
          selected: state.boardSelected,
          targets: targets,
          lastMove: state.lastMove
        }, GS && GS.makePieceEl ? GS.makePieceEl : null);
        if(window.GSBoard.enableKeyboard) window.GSBoard.enableKeyboard(host, sq => { handleBoardSquare(sq).catch(() => {}); });
      }
      renderOverlay();
    }
    async function selectNode(node, options){
      state.boardSelected = null;
      state.boardLegal = [];
      state.boardLegalFen = '';
      state.selected = node || null;
      renderTree();
      renderNodeEditor();
      renderOverlay();
      const generation = ++state.nodeGeneration;
      const path = node ? S.sanPath(node, state.parentMap) : [];
      const body = { fen: (state.chapter && state.chapter.startFen) || START, variant: state.variant || 'standard' };
      if(path.length) body.moves = path;
      try{
        const d = await api('/api/analysis/move', body);
        if(generation !== state.nodeGeneration) return null;
        if(!d || !d.ok){
          setStatus(d && d.error || 'Pozisyon yüklenemedi', 'error');
          return d;
        }
        state.fen = d.fen;
        state.lastMove = d.uci ? { from: d.uci.slice(0, 2), to: d.uci.slice(2, 4), san: d.san || '' } : null;
        renderBoard();
        const jump = $('studiesJump');
        if(jump && node){
          const index = state.jumpNodes.indexOf(node);
          if(index >= 0) jump.value = String(index);
        }else if(jump) jump.value = '-1';
        if(!(options && options.keepTree)) setStatus(node ? ('Düğüm · ' + (node.ply || '') + '. ' + fmt(node.san)) : 'Başlangıç pozisyonu', '');
        return d;
      }catch(e){
        if(generation === state.nodeGeneration) setStatus('Sunucuya ulaşılamadı', 'error');
      }
      return null;
    }

    /* -------------------------------------------------------- node editor */
    function renderNodeEditor(){
      const node = state.selected;
      const comment = $('studiesNodeComment');
      if(comment){
        comment.value = node ? (node.comment || '') : '';
        comment.disabled = readOnly() || !node;
      }
      document.querySelectorAll('#studiesNagRow [data-nag]').forEach(button => {
        const active = !!(node && node.nags && node.nags.indexOf(button.dataset.nag) >= 0);
        button.classList.toggle('active', active);
        button.setAttribute('aria-pressed', active ? 'true' : 'false');
        button.disabled = readOnly() || !node;
      });
      const arrowList = $('studiesArrowList');
      if(arrowList){
        arrowList.textContent = '';
        (node && node.arrows || []).forEach((arrow, index) => {
          const button = document.createElement('button');
          button.type = 'button';
          button.className = 'secondary small';
          button.textContent = arrow.from + '→' + arrow.to;
          button.title = 'Oku kaldır';
          button.disabled = readOnly();
          button.addEventListener('click', () => {
            S.removeArrow(node, index);
            markDirty();
            renderNodeEditor();
            renderOverlay();
            renderTree();
          });
          arrowList.appendChild(button);
        });
      }
      const highlightList = $('studiesHighlightList');
      if(highlightList){
        highlightList.textContent = '';
        (node && node.highlights || []).forEach(square => {
          const button = document.createElement('button');
          button.type = 'button';
          button.className = 'secondary small';
          button.textContent = square;
          button.title = 'Vurguyu kaldır';
          button.disabled = readOnly();
          button.addEventListener('click', () => {
            S.removeHighlight(node, square);
            markDirty();
            renderNodeEditor();
            renderOverlay();
            renderTree();
          });
          highlightList.appendChild(button);
        });
      }
      const del = $('studiesDeleteNodeBtn');
      if(del) del.disabled = readOnly() || !node;
    }

    /* ------------------------------------------------------------ actions */
    async function importPgn(silent){
      if(!state.chapter) return;
      if(!silent && readOnly()) return;
      const pgn = String(($('studiesPgn') && $('studiesPgn').value) || state.chapter.pgn || '').trim();
      const fen = String(($('studiesStartFen') && $('studiesStartFen').value) || state.chapter.startFen || '').trim();
      if(!pgn && !fen){ setStatus('PGN veya başlangıç FEN girin', 'error'); return; }
      try{
        const d = await api('/api/studio/parse', { fen: fen, pgn: pgn });
        if(!d || !d.ok){ setStatus(d && d.error || 'İçe aktarma başarısız', 'error'); return; }
        state.chapter.startFen = d.fen || fen || START;
        if(d.pgn) state.chapter.pgn = d.pgn;
        else if(pgn) state.chapter.pgn = pgn;
        if(Array.isArray(d.tree)) state.chapter.tree = S.normalizeTree(d.tree);
        state.variant = d.variant || (d.info && d.info.variant) || state.variant;
        state.selected = null;
        rebuildParents();
        renderChapterForm();
        renderTree();
        renderNodeEditor();
        if(!readOnly()) markDirty();
        await selectNode(null, { keepTree: true });
        if(!silent) setStatus('PGN yüklendi · ' + S.countNodes(state.chapter.tree) + ' düğüm', 'success');
      }catch(e){
        setStatus('İçe aktarma isteği başarısız', 'error');
      }
    }
    async function applyStartFen(){
      if(!state.chapter || readOnly()) return;
      const fen = String(($('studiesStartFen') && $('studiesStartFen').value) || '').trim();
      if(!fen){ setStatus('Başlangıç FEN gerekli', 'error'); return; }
      if(state.chapter.tree.length && !window.confirm('Başlangıç FEN değişince mevcut hamle ağacı temizlenecek. Devam edilsin mi?')) return;
      try{
        const d = await api('/api/studio/parse', { fen: fen, pgn: '' });
        if(!d || !d.ok){ setStatus(d && d.error || 'Geçersiz FEN', 'error'); return; }
        state.chapter.startFen = d.fen;
        state.chapter.tree = [];
        state.chapter.pgn = '';
        state.selected = null;
        state.collapsed = new Set();
        rebuildParents();
        renderChapterForm();
        renderTree();
        markDirty();
        await selectNode(null, { keepTree: true });
        setStatus('Başlangıç FEN güncellendi', 'success');
      }catch(e){ setStatus('FEN doğrulanamadı', 'error'); }
    }
    async function addMove(asVariation){
      if(!state.chapter || readOnly()) return;
      const input = $('studiesNewMove');
      const san = S.normalizeSan(input && input.value);
      if(!san){ setStatus('SAN hamlesi girin', 'error'); return; }
      const parent = state.selected;
      const path = parent ? S.sanPath(parent, state.parentMap) : [];
      try{
        const d = await api('/api/analysis/move', {
          fen: state.chapter.startFen || START,
          moves: path.concat(san),
          variant: state.variant || 'standard'
        });
        if(!d || !d.ok){ setStatus(d && d.error || 'Geçersiz hamle', 'error'); return; }
        const node = S.newNode(d.san || san, parent ? (Number(parent.ply) || 0) + 1 : 1);
        if(asVariation) S.attachVariation(state.chapter.tree, parent, node);
        else S.attachMainline(state.chapter.tree, parent, node);
        if(input) input.value = '';
        rebuildParents();
        markDirty();
        renderTree();
        setMobileTab('board');
        await selectNode(node);
        setStatus((asVariation ? 'Yan varyant' : 'Ana varyant') + ' eklendi', 'success');
      }catch(e){ setStatus('Hamle doğrulanamadı', 'error'); }
    }
    function deleteNode(){
      const node = state.selected;
      if(!node || readOnly()) return;
      const parent = state.parentMap.get(node) || null;
      if(!window.confirm('Bu hamle ve tüm alt varyantları silinsin mi?')) return;
      S.removeNode(state.chapter.tree, node);
      state.selected = parent;
      rebuildParents();
      markDirty();
      renderTree();
      renderNodeEditor();
      selectNode(parent, { keepTree: true });
      setStatus('Hamle silindi', '');
    }
    function deleteChapter(){
      if(!state.study || readOnly()) return;
      if(state.study.chapters.length <= 1){ setStatus('En az bir bölüm kalmalı', 'error'); return; }
      if(!window.confirm('Bölüm silinsin mi?')) return;
      state.study.chapters.splice(state.chapterIndex, 1);
      state.chapterIndex = Math.max(0, state.chapterIndex - 1);
      markDirty();
      renderChapters();
      selectChapter(state.chapterIndex, { initial: true });
      saveStudy();
    }
    function addChapter(){
      if(!state.study || readOnly()) return;
      const chapter = S.emptyChapter(genId(), 'Bölüm ' + (state.study.chapters.length + 1));
      state.study.chapters.push(chapter);
      state.chapterIndex = state.study.chapters.length - 1;
      markDirty();
      renderChapters();
      selectChapter(state.chapterIndex, { initial: true });
      saveStudy();
    }
    function renameChapter(){
      if(!state.chapter || readOnly()) return;
      const name = window.prompt('Bölüm adı', state.chapter.name || '');
      if(name == null) return;
      const trimmed = name.trim();
      if(!trimmed){ setStatus('Bölüm adı boş olamaz', 'error'); return; }
      state.chapter.name = trimmed;
      renderChapters();
      renderChapterForm();
      markDirty();
      saveStudy();
    }
    function reorderChapter(delta){
      if(!state.study || readOnly()) return;
      const next = state.chapterIndex + delta;
      if(next < 0 || next >= state.study.chapters.length) return;
      const chapters = state.study.chapters;
      const tmp = chapters[state.chapterIndex];
      chapters[state.chapterIndex] = chapters[next];
      chapters[next] = tmp;
      state.chapterIndex = next;
      state.chapter = chapters[next];
      renderChapters();
      markDirty();
      saveStudy();
    }

    /* -------------------------------------------------------------- saving */
    async function saveStudy(){
      if(!state.study || readOnly()) return;
      const payload = {
        id: state.study.id || '',
        name: state.study.name || 'Çalışma',
        chapters: state.study.chapters.map(ch => S.chapterPayload(ch))
      };
      if(payload.chapters.some(ch => !ch.name)){ setStatus('Her bölümün adı olmalı', 'error'); return; }
      setStatus('Kaydediliyor…', '');
      try{
        const d = await api('/api/study', payload);
        if(!d || !d.ok){ setStatus(d && d.error || 'Kaydedilemedi', 'error'); return; }
        if(d.id) state.study.id = d.id;
        markDirty(false);
        renderStudySelect();
        setStatus('Kaydedildi', 'success');
        const list = await refreshStudies();
        if(!state.studies.some(s => s.id === state.study.id)) list.push({ id: state.study.id, name: state.study.name, chapters: state.study.chapters });
        renderStudySelect();
      }catch(e){ setStatus('Kaydetme isteği başarısız', 'error'); }
    }
    async function createStudy(){
      if(readOnly()) return;
      if(!confirmDiscard()) return;
      const name = window.prompt('Yeni çalışma adı', 'Yeni Çalışma');
      if(name == null) return;
      const trimmed = name.trim() || 'Yeni Çalışma';
      const raw = { id: '', name: trimmed, chapters: [{ id: genId(), name: 'Bölüm 1', pgn: '', startFen: START, tree: [] }] };
      state.study = normalizeStudy(raw, {});
      state.readOnly = false;
      state.chapterIndex = 0;
      renderChapters();
      applyReadOnly();
      await selectChapter(0, { initial: true });
      markDirty(true);
      await saveStudy();
    }
    async function renameStudy(){
      if(!state.study || readOnly()) return;
      const name = window.prompt('Çalışma adı', state.study.name || '');
      if(name == null) return;
      const trimmed = name.trim();
      if(!trimmed){ setStatus('Çalışma adı boş olamaz', 'error'); return; }
      state.study.name = trimmed;
      renderStudySelect();
      markDirty();
      await saveStudy();
      setStatus('Çalışma yeniden adlandırıldı', 'success');
    }
    async function deleteStudy(){
      if(!state.study || !state.study.id || readOnly()) return;
      if(!window.confirm('Çalışma kalıcı olarak silinsin mi?')) return;
      try{
        const d = await api('/api/study/delete', { id: state.study.id });
        if(!d || !d.ok){ setStatus(d && d.error || 'Silinemedi', 'error'); return; }
        state.study = null;
        state.chapter = null;
        markDirty(false);
        await refreshStudies();
        if(state.studies.length) await loadById(state.studies[0].id);
        else await loadStudy(S.emptyStudy('', 'Yeni Çalışma'), {});
        setStatus('Çalışma silindi', 'success');
      }catch(e){ setStatus('Silme isteği başarısız', 'error'); }
    }
    function renderShareLink(token){
      const row = $('studiesShareRow');
      const link = $('studiesShareLink');
      if(link) link.value = location.origin + '/studies?share=' + encodeURIComponent(token);
      if(row) row.hidden = false;
      const copy = $('studiesCopyShareBtn');
      if(copy) copy.hidden = false;
    }
    async function shareStudy(){
      if(!state.study || readOnly()) return;
      if(!state.study.id){ await saveStudy(); if(!state.study.id) return; }
      try{
        const d = await api('/api/study/share', { id: state.study.id });
        const token = d && (d.shareToken || d.share);
        if(!d || !d.ok || !token){ setStatus(d && d.error || 'Paylaşım bağlantısı üretilemedi', 'error'); return; }
        state.shareToken = token;
        renderShareLink(token);
        if(window.GSCore && window.GSCore.storage && window.GSCore.storage.study){
          await window.GSCore.storage.study.cacheShared(token, { id: state.study.id, name: state.study.name, chapters: state.study.chapters, readOnly: true });
        }
        setStatus('Paylaşım bağlantısı hazır (salt okunur)', 'success');
      }catch(e){ setStatus('Paylaşım isteği başarısız', 'error'); }
    }
    async function copyShare(){
      const input = $('studiesShareLink');
      if(!input || !input.value) return;
      try{ await navigator.clipboard.writeText(input.value); setStatus('Bağlantı kopyalandı', 'success'); }
      catch(e){ input.select(); setStatus('Kopyalamak için bağlantıyı seçin', ''); }
    }

    /* ------------------------------------------------------------ read-only */
    function applyReadOnly(){
      const ids = [
        'studiesNewBtn', 'studiesRenameBtn', 'studiesDeleteBtn', 'studiesSaveBtn', 'studiesShareBtn',
        'studiesAddChapterBtn', 'studiesRenameChapterBtn', 'studiesDeleteChapterBtn',
        'studiesChapterUpBtn', 'studiesChapterDownBtn', 'studiesImportBtn', 'studiesFenBtn',
        'studiesNewMove', 'studiesAddMainBtn', 'studiesAddVarBtn', 'studiesDeleteNodeBtn',
        'studiesArrowFrom', 'studiesArrowTo', 'studiesArrowColor', 'studiesArrowAddBtn',
        'studiesHighlight', 'studiesHighlightAddBtn', 'studiesHighlightRemoveBtn',
        'studiesChapterName', 'studiesStartFen', 'studiesPgn', 'studiesNodeComment'
      ];
      ids.forEach(id => { const el = $(id); if(el) el.disabled = readOnly(); });
      const ro = $('studiesReadOnly');
      if(ro) ro.hidden = !readOnly();
      const share = $('studiesShareBtn');
      if(share) share.hidden = readOnly();
      renderNodeEditor();
    }

    /* -------------------------------------------------------------- tabs */
    function setMobileTab(tab){
      state.mobileTab = tab || 'board';
      const panes = document.querySelectorAll('[data-tab]');
      panes.forEach(pane => pane.classList.toggle('active', pane.dataset.tab === state.mobileTab));
      ['chapters', 'board', 'tree'].forEach(name => {
        const buttonId = 'studiesTab' + name.charAt(0).toUpperCase() + name.slice(1);
        const button = $(buttonId);
        if(!button) return;
        const active = name === state.mobileTab;
        button.classList.toggle('active', active);
        button.setAttribute('aria-selected', active ? 'true' : 'false');
        button.tabIndex = active ? 0 : -1;
      });
    }

    /* -------------------------------------------------------------- wiring */
    const wire = (id, fn) => { const el = $(id); if(el) el.addEventListener('click', fn); };
    wire('studiesNewBtn', createStudy);
    wire('studiesRenameBtn', renameStudy);
    wire('studiesDeleteBtn', deleteStudy);
    wire('studiesSaveBtn', saveStudy);
    wire('studiesShareBtn', shareStudy);
    wire('studiesCopyShareBtn', copyShare);
    wire('studiesAddChapterBtn', addChapter);
    wire('studiesRenameChapterBtn', renameChapter);
    wire('studiesDeleteChapterBtn', deleteChapter);
    wire('studiesChapterUpBtn', () => reorderChapter(-1));
    wire('studiesChapterDownBtn', () => reorderChapter(1));
    wire('studiesImportBtn', () => importPgn(false));
    wire('studiesFenBtn', applyStartFen);
    wire('studiesFirstBtn', () => selectNode(null));
    wire('studiesPrevBtn', () => selectNode(state.parentMap.get(state.selected) || null));
    wire('studiesNextBtn', () => {
      if(state.selected && state.selected.variations && state.selected.variations.length) selectNode(state.selected.variations[0]);
      else if(!state.selected && state.chapter && state.chapter.tree.length) selectNode(state.chapter.tree[0]);
    });
    wire('studiesLastBtn', () => {
      let node = state.selected || (state.chapter && state.chapter.tree[0]) || null;
      if(!node) return selectNode(null);
      while(node.variations && node.variations.length) node = node.variations[0];
      selectNode(node);
    });
    wire('studiesAddMainBtn', () => addMove(false));
    wire('studiesAddVarBtn', () => addMove(true));
    wire('studiesDeleteNodeBtn', deleteNode);
    wire('studiesArrowAddBtn', () => {
      if(!state.selected || readOnly()) return;
      const from = String(($('studiesArrowFrom') && $('studiesArrowFrom').value) || '').trim().toLowerCase();
      const to = String(($('studiesArrowTo') && $('studiesArrowTo').value) || '').trim().toLowerCase();
      const color = ($('studiesArrowColor') && $('studiesArrowColor').value) || S.ARROW_COLORS[0];
      if(!S.addArrow(state.selected, from, to, color)){ setStatus('Geçersiz kare veya ok sınırı', 'error'); return; }
      markDirty();
      renderNodeEditor();
      renderOverlay();
      renderTree();
      setStatus('Ok eklendi', '');
    });
    wire('studiesHighlightAddBtn', () => {
      if(!state.selected || readOnly()) return;
      const square = String(($('studiesHighlight') && $('studiesHighlight').value) || '').trim().toLowerCase();
      if(!S.addHighlight(state.selected, square)){ setStatus('Geçersiz kare veya vurgu sınırı', 'error'); return; }
      markDirty();
      renderNodeEditor();
      renderOverlay();
      renderTree();
      setStatus('Kare vurgulandı', '');
    });
    wire('studiesHighlightRemoveBtn', () => {
      if(!state.selected || readOnly()) return;
      const square = String(($('studiesHighlight') && $('studiesHighlight').value) || '').trim().toLowerCase();
      if(!S.removeHighlight(state.selected, square)){ setStatus('Vurgu bulunamadı', 'error'); return; }
      markDirty();
      renderNodeEditor();
      renderOverlay();
      renderTree();
      setStatus('Vurgu kaldırıldı', '');
    });
    const studiesBoardEl = $('studiesBoard');
    if(studiesBoardEl){
      studiesBoardEl.addEventListener('click', event => {
        const cell = event.target && event.target.closest ? event.target.closest('[data-sq]') : null;
        if(cell && studiesBoardEl.contains(cell)) handleBoardSquare(cell.dataset.sq).catch(() => {});
      });
      if(window.GSBoard && window.GSBoard.enableDragDrop){
        window.GSBoard.enableDragDrop(studiesBoardEl, {
          canDrag: sq => {
            if(readOnly()) return false;
            const flat = boardFlat();
            const pc = flat[boardIdxOf(sq)] || 0;
            const turn = (String(state.fen || START).split(' ')[1] || 'w');
            return turn === 'w' ? pc > 0 : pc < 0;
          },
          makeGhost: sq => {
            const flat = boardFlat();
            const pc = flat[boardIdxOf(sq)] || 0;
            return pc && GS && GS.makePieceEl ? GS.makePieceEl(pc) : null;
          },
          onDragStart: from => {
            state.boardSelected = from;
            ensureBoardLegal().then(() => renderBoard()).catch(() => {});
          },
          onDrop: (from, to) => playBoardMove(from, to),
          onCancel: () => { state.boardSelected = null; renderBoard(); }
        });
      }
    }
    const chapterSelect = $('studiesList');
    if(chapterSelect) chapterSelect.addEventListener('change', () => { if(chapterSelect.value) loadById(chapterSelect.value); });
    const jump = $('studiesJump');
    if(jump) jump.addEventListener('change', () => {
      const index = Number(jump.value);
      if(index < 0) selectNode(null);
      else if(state.jumpNodes[index]) selectNode(state.jumpNodes[index]);
    });
    const comment = $('studiesNodeComment');
    if(comment) comment.addEventListener('input', () => {
      if(!state.selected || readOnly()) return;
      state.selected.comment = comment.value.slice(0, S.limits.comment);
      markDirty();
      renderTree();
    });
    document.querySelectorAll('#studiesNagRow [data-nag]').forEach(button => {
      button.addEventListener('click', () => {
        if(!state.selected || readOnly()) return;
        S.toggleNag(state.selected, button.dataset.nag);
        markDirty();
        renderNodeEditor();
        renderTree();
      });
    });
    const chapterName = $('studiesChapterName');
    if(chapterName) chapterName.addEventListener('input', () => {
      if(!state.chapter || readOnly()) return;
      state.chapter.name = chapterName.value.slice(0, 80);
      markDirty();
      renderChapters();
    });
    wire('studiesTabChapters', () => setMobileTab('chapters'));
    wire('studiesTabBoard', () => setMobileTab('board'));
    wire('studiesTabTree', () => setMobileTab('tree'));
    document.addEventListener('keydown', event => {
      if(page !== 'studies' || readOnly()) return;
      if(/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement && document.activeElement.tagName || '')) return;
      if(event.key === 'ArrowLeft'){ event.preventDefault(); selectNode(state.parentMap.get(state.selected) || null); }
      else if(event.key === 'ArrowRight'){
        event.preventDefault();
        if(state.selected && state.selected.variations && state.selected.variations.length) selectNode(state.selected.variations[0]);
        else if(!state.selected && state.chapter && state.chapter.tree.length) selectNode(state.chapter.tree[0]);
      }else if(event.key === 'Home'){ event.preventDefault(); selectNode(null); }
      else if(event.key === 'End'){
        event.preventDefault();
        let node = state.selected || (state.chapter && state.chapter.tree[0]) || null;
        while(node && node.variations && node.variations.length) node = node.variations[0];
        if(node) selectNode(node);
      }
    });
    window.addEventListener('beforeunload', event => {
      if(!state.dirty) return;
      event.preventDefault();
      event.returnValue = '';
    });

    /* --------------------------------------------------------------- init */
    const controller = {
      state,
      loadStudy,
      loadById,
      selectChapter,
      selectNode,
      addMove,
      handleBoardSquare,
      playBoardMove,
      saveStudy,
      shareStudy,
      setMobileTab,
      renderTree,
      renderBoard
    };
    window.GSStudiesPage = controller;

    (async () => {
      setMobileTab('board');
      const share = new URLSearchParams(location.search).get('share');
      if(share){
        await loadShared(share);
        return;
      }
      await refreshStudies();
      if(state.studies.length){
        const raw = await fetchStudy(state.studies[0].id);
        if(raw) await loadStudy(raw, {});
      }else{
        await loadStudy(S.emptyStudy('', 'Yeni Çalışma'), {});
        setStatus('Yeni çalışma oluşturabilir veya kayıtlı bir çalışma açabilirsiniz', '');
      }
    })();

    return controller;
  };

  if(page === 'studies' && typeof pages.studies === 'function') pages.studies();
})();
