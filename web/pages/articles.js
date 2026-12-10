(function(){
  const GS=window.GS;
  const pages=window.GSPages=(window.GSPages||{});
  pages.articles=function(){
    const $=id=>document.getElementById(id);
    const api=(p,body)=>(GS&&GS.api?GS.api(p,body):Promise.resolve({ok:false}));
    const state={article:null,blocks:[],path:(window.location&&window.location.pathname)||'/'};
    const status=text=>{const el=$('articleEditorStatus');if(el)el.textContent=text||'';};
    function show(id){ ['articlesList','articleEditor','articleView','articleModeration'].forEach(name=>{const el=$(name);if(el)el.hidden=name!==id;}); }
    function makeBlock(type){
      const wrap=document.createElement('div'); wrap.className='panel';
      const select=document.createElement('select'); select.setAttribute('aria-label','İçerik türü');
      ['paragraph','heading','fen','pgn'].forEach(t=>{const o=document.createElement('option');o.value=t;o.textContent=t==='paragraph'?'Paragraf':t==='heading'?'Başlık':t==='fen'?'Tahta (FEN)':'PGN';select.appendChild(o);});
      select.value=type;
      const input=document.createElement('input'); input.type='text'; input.setAttribute('aria-label','İçerik');
      input.placeholder=type==='fen'?'FEN':'İçerik';
      wrap.append(select,input);
      state.blocks.push({select:select,input:input});
      const host=$('articleBlocks'); if(host) host.appendChild(wrap);
      return wrap;
    }
    function blocks(){ return state.blocks.map(b=>({type:b.select.value,text:b.input.value,fen:b.select.value==='fen'?b.input.value:''})); }
    function showAuthPrompt(showIt){
      const el=$('articleAuthPrompt'); if(el) el.hidden=!showIt;
    }
    async function list(){
      const cat=(($('articleCategory')&&$('articleCategory').value)||'');
      const tag=(($('articleTag')&&$('articleTag').value)||'').trim();
      const d=await api('/api/articles'+(cat?'?category='+encodeURIComponent(cat):'')+(tag?'&tag='+encodeURIComponent(tag):''));
      const host=$('articlesGrid'); if(!host) return d;
      host.innerHTML='';
      if(!((d&&d.articles)||[]).length){
        const empty=document.createElement('p'); empty.className='muted';
        empty.textContent='Bu filtre için makale bulunamadı. Filtreleri temizleyin veya ilk makaleyi siz yazın.';
        host.appendChild(empty);
      }
      ((d&&d.articles)||[]).forEach(a=>{
        const card=document.createElement('article'); card.className='panel';
        const h=document.createElement('h3'); h.textContent=a.title;
        const p=document.createElement('p'); p.textContent=a.summary||'';
        const open=document.createElement('button'); open.type='button'; open.textContent='Oku';
        open.addEventListener('click',()=>view(a.id));
        card.append(h,p,open); host.appendChild(card);
      });
      show('articlesList');
      return d;
    }
    async function view(id){
      const d=await api('/api/articles/get?id='+encodeURIComponent(id));
      if(!d||!d.ok||!d.article){ status('Makale yüklenemedi'); return; }
      state.article=d.article;
      const title=$('articleTitleView'); if(title) title.textContent=d.article.title;
      const body=$('articleBody'); if(body){
        body.innerHTML='';
        (d.article.blocks||[]).forEach(b=>{
          if(b.type==='fen'){
            const board=document.createElement('div'); board.className='board'; board.setAttribute('aria-label','Gömülü tahta'); board.style.maxWidth='360px'; board.style.margin='8px auto';
            const svg=document.createElement('svg'); svg.setAttribute('viewBox','0 0 8 8');
            const cap=document.createElement('p'); cap.textContent=b.caption||'';
            body.append(board,svg,cap);
            if(GS.parseFENBoard&&GS.makePieceEl&&window.GSBoard&&window.GSBoard.renderSquares)
              window.GSBoard.renderSquares(board,GS.parseFENBoard(b.fen||''),{},p=>GS.makePieceEl(p));
          } else {
            const el=document.createElement(b.type==='heading'?'h3':'p'); el.textContent=b.text||''; body.appendChild(el);
          }
        });
      }
      show('articleView');
    }
    async function save(){
      const title=($('articleTitle')&&$('articleTitle').value||'').trim();
      const tags=(($('articleTags')&&$('articleTags').value)||'').split(',').map(s=>s.trim()).filter(Boolean);
      const d=await api('/api/articles',{
        title:title,summary:($('articleSummary')&&$('articleSummary').value)||'',
        category:($('articleCategoryInput')&&$('articleCategoryInput').value)||'',
        tags:tags,status:'published',blocks:blocks()
      });
      const needsAuth=!!(d&&!d.ok&&d.error&&/giriş|authentication/i.test(d.error));
      showAuthPrompt(needsAuth);
      if(needsAuth){
        status('Makale yayınlamak için giriş yapmanız gerekir. Hesap sayfasından giriş yapın veya kaydolun.');
      }else{
        status(d&&d.ok?('Makale yayınlandı: '+d.article.id):(d&&d.error||'Yayınlama başarısız'));
      }
      if(d&&d.ok) view(d.article.id);
    }
    async function react(kind){
      if(!state.article) return;
      const d=await api('/api/articles/'+kind,{id:state.article.id});
      status(d&&d.ok?'İşlem tamamlandı':'İşlem başarısız');
    }
    async function comment(){
      if(!state.article) return;
      const text=($('articleCommentInput')&&$('articleCommentInput').value)||'';
      const d=await api('/api/articles/comment',{id:state.article.id,comment:text});
      status(d&&d.ok?'Yorum moderasyona gönderildi':'Yorum gönderilemedi');
    }
    function handoff(target){
      if(!state.article) return;
      const pgn=((state.article.blocks||[]).find(b=>b.type==='pgn')||{}).pgn||'';
      try{
        sessionStorage.setItem('pendingAnalysisGame',JSON.stringify({moves:[],variant:'standard',pgn:pgn,
          startFen:((state.article.blocks||[]).find(b=>b.type==='fen')||{}).fen||'',
          whiteName:'Beyaz',blackName:'Siyah',articleId:state.article.id}));
        window.location.href=target;
      }catch(e){ status('Aktarım başarısız'); }
    }
    async function moderation(){
      const d=await api('/api/articles/moderation');
      const host=$('articleModerationList');
      if(!host) return;
      show('articleModeration');
      host.innerHTML='';
      ((d&&d.comments)||[]).forEach(c=>{
        const row=document.createElement('div'); row.textContent=c.text;
        const approve=document.createElement('button'); approve.type='button'; approve.textContent='Onayla';
        approve.addEventListener('click',async()=>{await api('/api/articles/moderate',{commentId:c.id,decision:'approve'});moderation();});
        row.appendChild(approve); host.appendChild(row);
      });
    }
    const wire=(id,fn)=>{const el=$(id);if(el)el.addEventListener('click',fn);};
    wire('articlesListBtn',list);
    wire('articlesNewBtn',()=>{show('articleEditor'); if(!state.blocks.length) makeBlock('paragraph');});
    wire('articlesModerationBtn',moderation);
    wire('articleAddParagraphBtn',()=>makeBlock('paragraph'));
    wire('articleAddBoardBtn',()=>makeBlock('fen'));
    wire('articleSaveBtn',save);
    wire('articleBookmarkBtn',()=>react('bookmark'));
    wire('articleUpvoteBtn',()=>react('upvote'));
    wire('articleCommentBtn',comment);
    wire('articleToAnalysisBtn',()=>handoff('/analysis'));
    wire('articleToRepertoireBtn',()=>handoff('/analysis?repertoire=1'));
    const match=state.path.match(/^\/articles\/([^/?]+)/);
    if(match&&match[1]==='new'){ show('articleEditor'); if(!state.blocks.length) makeBlock('paragraph'); }
    else if(match) view(match[1]); else list();
    const apiResult={list:list,view:view,save:save,moderation:moderation,state:state};
    window.GSArticles=apiResult;
    return apiResult;
  };
  if((document.body&&document.body.dataset.page)==='articles') pages.articles();
})();
