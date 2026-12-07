/*
 * Multi-chapter study tree helpers.
 *
 * The page controller and the node:vm smoke test share these pure operations.
 * Nodes mirror chess.TreeNode JSON (nodeId, ply, variation, san, comment,
 * nags, arrows, highlights, variations, sideVariations). UI-only metadata is
 * always prefixed with "_" and stripped before a save.
 */
(function(){
  const S = window.GSStudies = window.GSStudies || {};
  const START_FEN = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
  const ARROW_COLORS = ['orange', 'blue', 'green', 'red', 'purple', 'grey'];
  const NAGS = ['!', '?', '!!', '??', '!?', '?!'];
  const SQUARE_RE = /^[a-h][1-8]$/;
  const MAX_NODES = 2000;
  const MAX_DEPTH = 64;
  const MAX_ARROWS = 16;
  const MAX_HIGHLIGHTS = 16;
  const MAX_COMMENT = 4000;

  S.START_FEN = START_FEN;
  S.ARROW_COLORS = ARROW_COLORS.slice();
  S.NAGS = NAGS.slice();
  S.MAX_NODES = MAX_NODES;
  S.limits = { nodes: MAX_NODES, depth: MAX_DEPTH, arrows: MAX_ARROWS, highlights: MAX_HIGHLIGHTS, comment: MAX_COMMENT };

  S.isSquare = value => SQUARE_RE.test(String(value || ''));
  S.normalizeSan = san => String(san == null ? '' : san).trim().replace(/\s+/g, '').slice(0, 12);
  S.validArrow = (from, to) => S.isSquare(from) && S.isSquare(to) && String(from) !== String(to);

  S.newNode = function(san, ply){
    return {
      nodeId: '', ply: Number(ply) || 1, variation: 0, san: S.normalizeSan(san),
      comment: '', nags: [], arrows: [], highlights: [], variations: [], sideVariations: []
    };
  };

  S.emptyChapter = function(id, name, startFen){
    return {
      id: id || ('ch-' + Math.random().toString(36).slice(2, 10)),
      name: name || 'Bölüm 1',
      pgn: '',
      startFen: startFen || START_FEN,
      tree: []
    };
  };
  S.emptyStudy = function(id, name){
    return {
      id: id || '',
      name: name || 'Yeni Çalışma',
      chapters: [S.emptyChapter(null, 'Bölüm 1')]
    };
  };

  function normalizeArrow(arrow){
    if(!arrow || !S.validArrow(arrow.from, arrow.to)) return null;
    const color = ARROW_COLORS.indexOf(String(arrow.color)) >= 0 ? String(arrow.color) : ARROW_COLORS[0];
    return { from: String(arrow.from), to: String(arrow.to), color: color };
  }
  function normalizeNode(raw, depth, counter){
    const node = S.newNode(raw && raw.san, raw && raw.ply);
    if(raw){
      node.nodeId = String(raw.nodeId || '');
      node.variation = Number(raw.variation) || 0;
      node.comment = String(raw.comment || '').slice(0, MAX_COMMENT);
      node.nags = Array.isArray(raw.nags)
        ? raw.nags.map(String).filter(nag => NAGS.indexOf(nag) >= 0).slice(0, NAGS.length)
        : [];
      node.arrows = Array.isArray(raw.arrows)
        ? raw.arrows.map(normalizeArrow).filter(Boolean).slice(0, MAX_ARROWS)
        : [];
      node.highlights = Array.isArray(raw.highlights)
        ? raw.highlights.map(String).filter(S.isSquare).slice(0, MAX_HIGHLIGHTS)
        : [];
    }
    counter.count++;
    if(depth < MAX_DEPTH && counter.count < MAX_NODES){
      const kids = Array.isArray(raw && raw.variations) ? raw.variations : [];
      const sides = Array.isArray(raw && raw.sideVariations) ? raw.sideVariations : [];
      node.variations = normalizeList(kids, depth + 1, counter);
      node.sideVariations = normalizeList(sides, depth + 1, counter);
    }
    return node;
  }
  function normalizeList(list, depth, counter){
    if(!Array.isArray(list)) return [];
    const out = [];
    for(const item of list){
      if(counter.count >= MAX_NODES) break;
      if(!item) continue;
      out.push(normalizeNode(item, depth, counter));
    }
    return out;
  }
  S.normalizeTree = function(raw){
    return normalizeList(raw, 0, { count: 0 });
  };

  S.walk = function(tree, fn, depth){
    const list = Array.isArray(tree) ? tree : [];
    const level = depth || 0;
    list.forEach(node => {
      if(!node) return;
      fn(node, level);
      S.walk(node.variations, fn, level + 1);
      S.walk(node.sideVariations, fn, level + 1);
    });
  };
  S.countNodes = function(tree){
    let count = 0;
    S.walk(tree, () => { count++; });
    return count;
  };
  // Parent map is used for SAN paths and for delete/selection navigation.
  S.buildParentMap = function(tree){
    const map = new Map();
    const visit = (list, parent) => {
      (list || []).forEach(node => {
        if(!node) return;
        map.set(node, parent || null);
        visit(node.variations, node);
        visit(node.sideVariations, node);
      });
    };
    visit(tree, null);
    return map;
  };
  S.sanPath = function(node, parentMap){
    const out = [];
    let current = node;
    while(current){
      if(current.san) out.unshift(current.san);
      current = parentMap.get(current) || null;
    }
    return out;
  };
  function mainlineTail(node){
    let current = node;
    while(current && current.variations && current.variations.length){
      current = current.variations[0];
    }
    return current;
  }
  // Add a continuation to the selected node (or the root list when parent is
  // null). The new move becomes the next mainline ply.
  S.attachMainline = function(tree, parent, node){
    if(!node) return false;
    if(!parent){
      if(!tree.length){ tree.push(node); return true; }
      const tail = mainlineTail(tree[0]);
      tail.variations = tail.variations || [];
      tail.variations.push(node);
      return true;
    }
    const tail = mainlineTail(parent);
    tail.variations = tail.variations || [];
    tail.variations.push(node);
    return true;
  };
  // A side variation branches from the selected node without replacing its
  // mainline continuation.
  S.attachVariation = function(tree, parent, node){
    if(!node) return false;
    if(!parent){ tree.push(node); return true; }
    parent.sideVariations = parent.sideVariations || [];
    parent.sideVariations.push(node);
    return true;
  };
  function removeFromList(list, target){
    if(!Array.isArray(list)) return false;
    for(let i = 0; i < list.length; i++){
      if(list[i] === target){ list.splice(i, 1); return true; }
      if(removeFromList(list[i] && list[i].variations, target)) return true;
      if(removeFromList(list[i] && list[i].sideVariations, target)) return true;
    }
    return false;
  }
  S.removeNode = function(tree, target){
    if(!target) return false;
    return removeFromList(tree, target);
  };
  S.toggleNag = function(node, nag){
    if(!node || NAGS.indexOf(nag) < 0) return false;
    node.nags = Array.isArray(node.nags) ? node.nags.slice() : [];
    const at = node.nags.indexOf(nag);
    if(at >= 0) node.nags.splice(at, 1); else node.nags.push(nag);
    return true;
  };
  S.addArrow = function(node, from, to, color){
    if(!node || !S.validArrow(from, to)) return false;
    node.arrows = Array.isArray(node.arrows) ? node.arrows.slice() : [];
    if(node.arrows.length >= MAX_ARROWS) return false;
    node.arrows.push({ from: String(from), to: String(to), color: ARROW_COLORS.indexOf(color) >= 0 ? color : ARROW_COLORS[0] });
    return true;
  };
  S.removeArrow = function(node, index){
    if(!node || !Array.isArray(node.arrows)) return false;
    if(index < 0 || index >= node.arrows.length) return false;
    node.arrows.splice(index, 1);
    return true;
  };
  S.addHighlight = function(node, square){
    if(!node || !S.isSquare(square)) return false;
    node.highlights = Array.isArray(node.highlights) ? node.highlights.slice() : [];
    if(node.highlights.length >= MAX_HIGHLIGHTS) return false;
    if(node.highlights.indexOf(square) < 0) node.highlights.push(square);
    return true;
  };
  S.removeHighlight = function(node, square){
    if(!node || !Array.isArray(node.highlights)) return false;
    const at = node.highlights.indexOf(square);
    if(at < 0) return false;
    node.highlights.splice(at, 1);
    return true;
  };
  // Strip UI-only metadata before sending the tree to the server.
  S.serialize = function(tree){
    const clean = list => (list || []).filter(Boolean).map(node => {
      const out = {
        nodeId: node.nodeId || '', ply: Number(node.ply) || 0, variation: Number(node.variation) || 0,
        san: S.normalizeSan(node.san)
      };
      if(node.comment) out.comment = String(node.comment).slice(0, MAX_COMMENT);
      if(node.nags && node.nags.length) out.nags = node.nags.slice();
      if(node.arrows && node.arrows.length){
        out.arrows = node.arrows.map(a => ({ from: a.from, to: a.to, color: a.color })).filter(a => S.validArrow(a.from, a.to));
      }
      if(node.highlights && node.highlights.length) out.highlights = node.highlights.filter(S.isSquare).slice();
      const variations = clean(node.variations);
      const sides = clean(node.sideVariations);
      if(variations.length) out.variations = variations;
      if(sides.length) out.sideVariations = sides;
      return out;
    });
    return clean(tree);
  };
  S.chapterPayload = function(chapter){
    return {
      id: chapter.id || '', name: String(chapter.name || '').trim(),
      pgn: String(chapter.pgn || ''),
      startFen: chapter.startFen || START_FEN,
      tree: S.serialize(chapter.tree || [])
    };
  };
  S.fenBoard = function(fen){
    // Small dependency-free FEN board parser used only for smoke tests and as
    // a fallback when GS.parseFENBoard is not available.
    const out = new Array(64).fill(0);
    const map = { p: -1, n: -2, b: -3, r: -4, q: -5, k: -6, P: 1, N: 2, B: 3, R: 4, Q: 5, K: 6 };
    const rows = String(fen || '').split(' ')[0].split('/');
    for(let r = 0; r < 8; r++){
      let file = 0;
      for(const ch of (rows[r] || '8')){
        if(ch >= '1' && ch <= '8'){ file += Number(ch); continue; }
        if(file < 8 && map[ch] != null) out[(7 - r) * 8 + file] = map[ch];
        file++;
      }
    }
    return out;
  };
})();
