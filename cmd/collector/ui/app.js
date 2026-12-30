(() => {
  'use strict';

  const $ = id => document.getElementById(id);
  const text = (id, value) => { $(id).textContent = value; };
  const el = (tag, value, css) => {
    const node = document.createElement(tag);
    if (value !== undefined) node.textContent = value;
    if (css) node.className = css;
    return node;
  };
  const number = new Intl.NumberFormat('zh-CN').format;
  const clients = {codex: 'Codex', claude: 'Claude Code', gemini:'Gemini CLI', antigravity:'Antigravity', magpie:'Magpie', cockpit:'Cockpit 网关', cockpit_session:'Cockpit 会话', ccswitch:'CC Switch 明细', ccswitch_daily:'CC Switch 日归档', antigravity_tools:'Antigravity Tools'};
  Object.assign(clients,{kimi:'Kimi CLI / Kimi Code',cline:'Cline',grok:'Grok Build',opencode:'OpenCode',pi:'Pi',workbuddy:'WorkBuddy',codebuddy:'CodeBuddy CLI',zcode:'ZCode CLI',dsh:'DeepSeek Harness',magpie_daily:'用量 CSV',magpie_log:'Magpie 日志'});
  const apps={...clients,anthropic:'Anthropic', openai:'OpenAI', grok:'Grok', typesafe:'TypeSafe / Jev', zhipu:'Zhipu GLM', deepseek:'DeepSeek', minimax:'MiniMax', opencode_go:'OpenCode', command_code:'Command Code', ollama_cloud:'Ollama Cloud', ollama:'Ollama', 'claude-desktop':'Claude Desktop',astrbot:'AstrBot',other:'其他应用',asyncopenai:'AsyncOpenAI',sdk:'SDK',agy:'AGY',copilot:'Copilot',openclaw:'OpenClaw',kiro:'Kiro',cursor:'Cursor',cline:'Cline',kilo:'Kilo',gemini:'Gemini',kimi:'Kimi',qwen:'Qwen',trae:'Trae',hermes:'Hermes',windsurf:'Windsurf'};
  const overrides = new Map();
  const csvFiles = [];
  const csvBytes = () => csvFiles.reduce((sum, file) => sum + file.size, 0);
  const compact = n => n >= 1e9 ? `${(n/1e9).toFixed(2)}B` : n >= 1e6 ? `${(n/1e6).toFixed(2)}M` : number(n);
  const yesterday = new Date(Date.now() - 16*3600000).toISOString().slice(0,10);
  const parts = {input: '普通输入', output: '输出', cacheRead: '缓存读取', cacheWrite: '缓存写入'};
  const total = model => (model.input || 0) + (model.output || 0) + (model.cacheRead || 0) + (model.cacheWrite || 0);
  const dates = (from, to) => from === to ? from : `${from} 至 ${to}`;
  const steps = ['start', 'preview', 'pair', 'result'];
  const pageSize = 20;
  const excluded = new Set();
  let scopeCache;
  function inScope() {
    const day = $('day').value, source = $('source').value, sessions = scan.sessions;
    if (scopeCache?.sessions !== sessions || scopeCache.day !== day || scopeCache.source !== source) {
      const rows = !day && !source ? sessions : sessions.filter(s => (!day || s.from === day) && (!source || s.client === source));
      scopeCache = {sessions, day, source, rows};
    }
    return scopeCache.rows;
  }
  const selection = () => excluded.size ? inScope().filter(s => !excluded.has(s.id)) : inScope();
  let key = location.hash.slice(1);
  history.replaceState(null, '', location.pathname);
  let config, scan, page = 0, busy = false, amount = 0, bound = false;

  function markBound() {
    bound = true;
    $('continue').disabled = !amount || !$('limit').hidden;
    text('continue', '删除原批次后重新配对');
  }

  async function local(action, data = {}, file) {
    if (!key) throw new Error('当前页面没有本机连接凭证。请重新打开助手程序，并使用自动打开的页面。');
    let response;
    try {
      response = await fetch(`/local/${action}`, {
        method: 'POST', mode: 'same-origin', redirect: 'error', credentials: 'omit',
        // A no-referrer policy can turn Origin into "null" on same-origin POST.
        // The local server checks Origin and the address bar no longer has the key.
        cache: 'no-store', referrerPolicy: 'same-origin',
        headers: file ? {...(file instanceof FormData ? {} : {'Content-Type':'text/csv'}),'X-Local-Key':key,'X-Local-Clients':data.clients.join(',')} : {'Content-Type': 'application/json', 'X-Local-Key': key},
        body: file || JSON.stringify(data),
      });
    } catch {
      throw new Error('无法连接本机助手。请确认助手仍在运行，或重新启动程序。');
    }
    const result = await response.json().catch(() => null);
    if (response.status === 409 && result?.bound === true) {
      markBound();
      clearPair();
      show('preview');
    }
    if (!response.ok) throw new Error(result?.error || '操作未完成，请稍后重试。');
    if (!result && action !== 'quit') throw new Error('本机助手返回的数据不完整，请重新打开程序。');
    return result;
  }

  function show(id) {
    for (const name of [...steps, 'closed']) $(name).hidden = name !== id;
    document.querySelector('nav').hidden = id === 'closed';
    document.querySelectorAll('.steps li').forEach((item, i) => {
      item.classList.toggle('done', i < steps.indexOf(id));
      if (steps[i] === id) item.setAttribute('aria-current', 'step');
      else item.removeAttribute('aria-current');
    });
    $('notice').hidden = true;
    window.scrollTo(0, 0);
    $(id).querySelector('h1').focus({preventScroll: true});
  }

  async function run(message, work) {
    if (busy) return;
    busy = true;
    const section = document.querySelector('main > section:not([hidden])');
    section.inert = true;
    $('quit').disabled = true;
    $('notice').hidden = true;
    text('operation', message);
    $('operation').hidden = false;
    try {
      await work();
    } catch (error) {
      text('notice', error.message);
      $('notice').hidden = false;
      $('notice').scrollIntoView({block: 'nearest'});
    } finally {
      busy = false;
      section.inert = false;
      $('operation').hidden = true;
      $('quit').disabled = !config || !key;
    }
  }

  function clientSelection() {
    return Array.from(document.querySelectorAll('input[name=client]:checked:enabled'), box => [box.value,box.dataset.pair].filter(Boolean)).flat();
  }
  function updateScanButton() {
    const count = csvFiles.length;
    $('csv-settings').hidden = !count;
    $('csv-remove').hidden = !count;
    text('csv-name', count ? `已选 ${count} 份 · ${fileSize(csvBytes())}` : '可多选，也可拖到这里');
    for (const box of document.querySelectorAll('input[name=client]')) {
      box.disabled=!!count && $('csv-only').checked;
      box.closest('.client').classList.toggle('inactive',box.disabled);
    }
    const boxes = [...document.querySelectorAll('input[name=client]')];
    const picked = boxes.filter(box => !box.disabled && box.checked).length;
    const onlyFiles = count && $('csv-only').checked;
    text('pick-count', onlyFiles ? '已暂停' : `${picked} / ${boxes.length}`);
    $('toggle-all').disabled = !!onlyFiles;
    text('toggle-all', picked === boxes.length ? '取消全选' : '全选');
    text('scan-label', onlyFiles ? '统计 CSV' : count ? '合并统计' : '开始扫描');
    text('scan-scope', [picked ? `${picked} 个来源` : '', count ? `${count} 份 CSV` : ''].filter(Boolean).join(' + ') || '请选择来源或添加 CSV');
    $('scan').disabled = !config || (!count && !clientSelection().length);
  }
  $('toggle-all').addEventListener('click', () => {
    const boxes = [...document.querySelectorAll('input[name=client]:enabled')];
    const allSelected = boxes.every(box => box.checked);
    boxes.forEach(box => { box.checked = !allSelected; });
    updateScanButton();
  });
  const magpieBox = document.querySelector('input[name=client][value=magpie]');
  let magpieBeforeFile;
  const fileSize = size => size >= 1048576 ? `${(size/1048576).toFixed(1)} MiB` :
    size >= 1024 ? `${(size/1024).toFixed(1)} KiB` : `${number(size)} B`;
  function renderFiles() {
    $('csv-error').hidden = true;
    if (csvFiles.length && magpieBeforeFile === undefined) {
      magpieBeforeFile = magpieBox.checked;
      magpieBox.checked = false;
      $('csv-only').checked = true;
    } else if (!csvFiles.length && magpieBeforeFile !== undefined) {
      magpieBox.checked = magpieBeforeFile;
      magpieBeforeFile = undefined;
    }
    const list = $('csv-list');
    list.hidden = !csvFiles.length;
    list.replaceChildren();
    csvFiles.forEach((file, i) => {
      const row = el('li');
      const label = el('span', `${i+1}. ${file.name}`);
      const remove = el('button','移除','quiet');
      remove.type = 'button';
      remove.setAttribute('aria-label', `移除第 ${i+1} 份文件 ${file.name}`);
      remove.addEventListener('click', () => {
        csvFiles.splice(i, 1);
        renderFiles();
        (list.children[Math.min(i, csvFiles.length-1)]?.querySelector('button') || $('csv-file')).focus();
      });
      row.append(label, el('small', fileSize(file.size)), remove);
      list.append(row);
    });
    updateScanButton();
  }
  function addFiles(items) {
    const files = Array.from(items);
    if (!files.length || busy || $('csv-box').hidden || $('start').hidden) return;
    let message;
    if (files.length + csvFiles.length > 32) message = '一次最多选择 32 份 CSV。';
    else if (files.some(f => !/\.csv$/i.test(f.name) || !f.size)) message = '请只选择非空的 .csv 文件。';
    else if (files.reduce((sum, f) => sum + f.size, csvBytes()) > 1073741824) message = '所选 CSV 合计不能超过 1 GiB。';
    if (message) {
      text('csv-error', `${message}本次新增文件均未加入。`);
      $('csv-error').hidden = false;
      return;
    }
    csvFiles.push(...files);
    renderFiles();
  }
  $('csv-remove').addEventListener('click', () => { csvFiles.length = 0; renderFiles(); });
  $('csv-file').addEventListener('change', event => {
    addFiles(event.target.files);
    event.target.value = '';
  });
  const dropBox = $('csv-box');
  document.addEventListener('dragover', event => {
    if (!event.dataTransfer?.types.includes('Files')) return;
    event.preventDefault();
    const inside = dropBox.contains(event.target) && !busy;
    event.dataTransfer.dropEffect = inside ? 'copy' : 'none';
    dropBox.classList.toggle('dragging', inside);
  });
  dropBox.addEventListener('dragleave', event => {
    if (!dropBox.contains(event.relatedTarget)) dropBox.classList.remove('dragging');
  });
  document.addEventListener('drop', event => {
    if (!event.dataTransfer?.files.length) return;
    event.preventDefault();
    dropBox.classList.remove('dragging');
    if (dropBox.contains(event.target)) addFiles(event.dataTransfer.files);
  });
  $('scan-form').addEventListener('change', updateScanButton);
  $('scan-form').addEventListener('submit', event => {
    event.preventDefault();
    const selected = clientSelection();
    if (!selected.length && !csvFiles.length) return;
    run('正在本机核对所选来源，首次扫描可能需要一些时间…', async () => {
      let body = csvFiles[0];
      if (csvFiles.length > 1) {
        body = new FormData();
        // The actual file names are only displayed in this page.
        csvFiles.forEach((f, i) => body.append('files', f, `${i+1}.csv`));
      }
      const action = csvFiles.length > 1 ? 'scan-files' : body ? 'scan-csv' : 'scan';
      const result = await local(action, {clients: selected}, body);
      if (body) selected.unshift('magpie_daily');
      overrides.clear();
      // The local preview already returns days in descending order.
      result.sessions ||= [];
      scopeCache = undefined;
      for (const session of result.sessions) {
        session.models ||= [];
        session.tokens = session.models.reduce((sum, m) => sum + total(m), 0);
      }
      scan = result;
      scan.clients = selected;
      $('source').replaceChildren(new Option('全部来源',''), ...selected.map(c=>new Option(clients[c],c)));
      $('day').value = '';
      $('yesterday').hidden = !yesterday.startsWith(`${config.year}-`);
      excluded.clear();
      page = 0;
      $('filter').value = '';
      $('sessions').open = false;
      $('sessions').hidden = !scan.sessions.length;
      renderDiagnostics();
      const warnings = $('diagnostics').querySelectorAll('.warning').length;
      text('diagnostic-label', `扫描详情 · ${number(scan.files)} 个文件${warnings ? ` · ${warnings} 条提示` : ''}`);
      document.querySelector('.diagnostic').open = !scan.sessions.length;
      renderAliases();
      renderRows();
      renderStats();
      show('preview');
    });
  });

  function changeScope() {
    page=0;
    $('filter').value='';
    renderRows();
    renderStats();
  }
  $('day').addEventListener('change', changeScope);
  $('source').addEventListener('change', changeScope);
  $('year-view').addEventListener('click', () => { $('day').value=''; changeScope(); });
  $('yesterday').addEventListener('click', () => { $('day').value=yesterday; changeScope(); });

  function renderDiagnostics() {
    const box = $('diagnostics');
    box.replaceChildren(el('p', `扫描 ${number(scan.files)} 个文件 · 跳过 ${number(scan.skipped)} 项 · 忽略同一来源的重复日志 ${number(scan.duplicates)} 条`));
    const x=scan.overlap || {};
    const logs=x.bySource?.magpie_log||{requests:0,tokens:0};
    const detail=Object.entries(x.bySource||{}).filter(([k])=>k!=='magpie_log').map(([k,v])=>`${clients[k]||k} ${number(v.requests)} 次 · ${number(v.tokens)} Token`).join('，');
    text('overlap',`本次扫描已跨软件去重 ${number((x.calls||0)-logs.requests)} 次，扣除 ${number((x.tokens||0)-logs.tokens)} Token。${detail?`扣除来源为 ${detail}。`:''}独立请求重复发送的上下文和缓存用量仍按次计算。`);
    if(x.uncertain)box.append(el('p',`有 ${number(x.uncertain)} 组候选无法唯一匹配，已保留，请核对。`,'warning'));
    $('csv-stats').hidden=!scan.csv;
    if(scan.csv){
      const c=scan.csv;
      text('csv-stats',`${number(c.files||1)} 份 CSV 共 ${number(c.rows)} 行 · 计入 ${number(c.calls)} 次调用 · 零用量 ${number(c.zero)} 行 · 跨年 ${number(c.outside)} 行 · 异常 ${number(c.invalid)} 行。跨文件重复 ${number(c.crossFile||0)} 行，文件内重复 ${number(c.repeated-(c.crossFile||0))} 行，网关与日志重合 ${number(logs.requests)} 行，合计扣除 ${number(c.repeatedTokens+logs.tokens)} Token。按北京时间逐日汇总，保留原请求数。`);
    }
    if (!scan.sessions.length) box.append(el('p', `未找到 ${config.year} 年可统计的记录。请检查客户端选择和本机日志。`, 'warning'));
    (scan.warnings || []).forEach(msg => box.append(el('p', msg, 'warning')));
    const sources = new Set(scan.sessions.map(s => s.client));
    for (const id of scan.clients) {
      if (!sources.has(id) && !x.bySource?.[id]) box.append(el('p', `${clients[id]} · 未找到可计数的本地用量，无法据此判断实际使用量。`, 'warning'));
    }
  }

  function renderAliases() {
    const rows=new Map();
    for(const s of scan.sessions)if(s.hint){
      const h=s.hint;
      const entry=rows.get(h.key)||{...h,tokens:0};
      entry.tokens+=s.tokens;
      rows.set(h.key,entry);
    }
    $('aliases').hidden=!rows.size;
    $('aliases').open=false;
    $('alias-list').replaceChildren();
    for(const h of [...rows.values()].sort((a,b)=>b.tokens-a.tokens)){
      const group=el('div',undefined,'alias-item');
      const desc=el('label',`${h.label} #${h.key} · ${number(h.tokens)} Token${h.suggest?` · 申请型号 ${h.suggest}`:''}`);
      const input=el('input');
      input.id='alias-'+h.key;desc.htmlFor=input.id;input.maxLength=72;input.autocomplete='off';
      input.placeholder=h.suggest||'输入确认后的公开型号';
      const save=el('button','应用','secondary');
      save.type='button';
      const msg=el('span','','sub');
      msg.setAttribute('role','status');
      input.addEventListener('input',()=>{msg.textContent='尚未应用';});
      save.addEventListener('click',()=>run('正在本机应用型号…',async()=>{
        const res=await local('model',{alias:h.key,model:input.value});
        const model=res.model.replace(/^custom-/,'');
        if(res.model==='unknown') overrides.delete(h.key);else overrides.set(h.key,model);
        msg.textContent=overrides.has(h.key)?`已应用 ${model}`:'已恢复为未公开型号';
        renderStats();renderRows();
      }));
      group.append(desc,input,save,msg);
      $('alias-list').append(group);
    }
  }

  function renderComposition(sums) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('class', 'bar');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('viewBox', '0 0 1000 10');
    svg.setAttribute('preserveAspectRatio', 'none');
    const legend = el('dl', undefined, 'legend');
    let x = 0;
    for (const [key, name] of Object.entries(parts)) {
      const width = amount ? sums[key] / amount * 1000 : 0;
      const rect = document.createElementNS(svg.namespaceURI, 'rect');
      rect.setAttribute('class', key);
      rect.setAttribute('x', x);
      rect.setAttribute('width', width);
      rect.setAttribute('height', 10);
      svg.append(rect);
      x += width;
      const group = el('div');
      const label = el('dt', name);
      label.prepend(el('i', undefined, key));
      group.append(label, el('dd', number(sums[key])));
      legend.append(group);
    }
    const note = el('p', `输出已包含 ${number(sums.reasoning)} 个已记录的推理 Token。`, 'sub');
    $('composition').replaceChildren(svg, legend, note);
  }

  function renderGroups(id, entries) {
    const list = $(id);
    list.replaceChildren();
    if (!entries.size) list.append(el('p', '暂无选中记录', 'sub'));
    for (const [name, tokens] of [...entries].sort((a, b) => b[1] - a[1])) {
      const row = el('div', undefined, 'row');
      row.append(el('span', name), el('strong', number(tokens)));
      if (amount && tokens) {
        const proportion = el('progress');
        proportion.max = amount;
        proportion.value = tokens;
        proportion.setAttribute('aria-label', `${name} 占所选 Token 的比例`);
        row.append(proportion);
      }
      list.append(row);
    }
  }

  function card(label, tokens, requests) {
    const block = el('div', label, 'measure-card');
    block.append(el('b', `${compact(tokens)} Token`), el('small', `${number(tokens)} · ${number(requests)} 次调用`));
    return block;
  }
  function summarize(rows) {
    const groups=new Map();
    for (const row of rows) {
      const key=row.client, item=groups.get(key) || {key,tokens:0,requests:0};
      item.tokens+=row.tokens;
      for (const m of row.models) item.requests+=m.requests;
      groups.set(key,item);
    }
    return [...groups.values()].sort((a,b)=>b.tokens-a.tokens);
  }
  function selectedAmounts() {
    const groups=summarize(selection());
    const rows=groups.map(b=>`${clients[b.key]} ${number(b.tokens)} Token · ${number(b.requests)} 次`);
    if (groups.length>1) rows.unshift(`合计 ${number(amount)} Token · ${number(groups.reduce((sum,b)=>sum+b.requests,0))} 次`);
    return rows.join('\n');
  }
  function renderStats() {
    const sums = {input: 0, output: 0, cacheRead: 0, cacheWrite: 0, reasoning: 0, requests: 0};
    const byClient = new Map(), byModel = new Map(),byAgent=new Map(),byChannel=new Map();
    const chosen = selection();
    const groups = summarize(chosen);
    const scope = $('source').value;
    const day = $('day').value;
    $('year-view').setAttribute('aria-pressed',String(!day));
    $('yesterday').setAttribute('aria-pressed',String(day===yesterday));
    const cards = $('sources');
    cards.replaceChildren();
    if (groups.length>1) for(const b of groups) cards.append(card(clients[b.key],b.tokens,b.requests));
    if (groups.some(b=>b.key==='magpie') && scan.window && !day && !scan.sessions.some(s=>s.client==='magpie' && excluded.has(s.id))) {
      const w=scan.window;
      const block=card('Magpie · 最后一笔往前 24 小时',w.tokens,w.requests);
      block.classList.add('window');
      block.append(el('small', `${w.from} 至 ${w.to}（北京时间）`));
      block.append(el('small', '已包含在 Magpie 用量中'));
      cards.append(block);
    }
    text('measure', scope ? `${clients[scope]} · 所选用量` : '所选来源合计');
    const fields = Object.keys(sums), activeDays = new Set();
    let from, to, records = 0;
    for (const s of chosen) {
      activeDays.add(s.from);
      if (!from || s.from < from) from = s.from;
      if (!to || s.to > to) to = s.to;
      const name = clients[s.client] || s.client;
      byClient.set(name, (byClient.get(name) || 0) + s.tokens);
      for(const [id,map] of [[s.agent,byAgent],[s.channel,byChannel]])if(id){
        const label=apps[id]||id;
        map.set(label,(map.get(label)||0)+s.tokens);
      }
      for (const m of s.models) {
        records += m.records;
        for (const key of fields) sums[key] += m[key] || 0;
        const model = !m.model || m.model==='unknown' ? overrides.get(s.hint?.key)||'未公开型号' : m.model;
        byModel.set(model, (byModel.get(model) || 0) + total(m));
      }
    }
    amount = total(sums);
    text('period', from ? `${dates(from, to)}（北京时间）` : `${day || config.year} · 当前范围未选中可统计的记录`);
    text('total', number(amount));
    $('total').classList.toggle('large-value', number(amount).length > 13);
    text('selected', `已选 ${number(chosen.length)} / ${number(inScope().length)} 组 · ${number(sums.requests)} 次调用 · 活跃 ${activeDays.size} 天`);
    $('limit').hidden = records <= 250000;
    $('continue').disabled = !amount || !$('limit').hidden;
    $('watch-report').disabled = !amount;
    renderComposition(sums);
    renderGroups('by-client', byClient);
    renderGroups('by-model', byModel);
    $('usage-views').hidden=!byAgent.size&&!byChannel.size;
    renderGroups('by-agent',byAgent);
    renderGroups('by-channel',byChannel);
  }

  function filtered() {
    const q = $('filter').value.trim().toLowerCase();
    const rows=inScope();
    return q ? rows.filter(s => s.id.toLowerCase().includes(q)) : rows;
  }
  function updateAll(rows) {
    const count = excluded.size ? rows.reduce((n, s) => n + Number(!excluded.has(s.id)), 0) : rows.length;
    $('all-sessions').checked = !!count && count === rows.length;
    $('all-sessions').indeterminate = !!count && count < rows.length;
    $('all-sessions').disabled = !rows.length;
    text('all-label', $('filter').value.trim() ? '全选匹配会话' : '全选');
  }
  function renderRows() {
    const rows = filtered(), pages = Math.ceil(rows.length / pageSize);
    const body = $('session-rows');
    body.replaceChildren();
    for (const s of rows.slice(page * pageSize, (page + 1) * pageSize)) {
      const tr = el('tr'), td = el('td'), label = el('label', s.id);
      const input = el('input');
      input.type = 'checkbox';
      input.checked = !excluded.has(s.id);
      input.addEventListener('change', () => {
        if (input.checked) excluded.delete(s.id);
        else excluded.add(s.id);
        updateAll(rows);
        renderStats();
      });
      label.prepend(input);
      td.append(label);
      const title=s.client==='magpie_daily' ? [clients[s.client],apps[s.agent]||s.agent,overrides.get(s.hint?.key)||s.models[0]?.model].filter(Boolean).join(' · ') : clients[s.client]||s.client;
      tr.append(td, el('td', title), el('td', dates(s.from, s.to)), el('td', number(s.tokens), 'num'));
      body.append(tr);
    }
    updateAll(rows);
    $('prev').disabled = page === 0;
    $('next').disabled = page + 1 >= pages;
    text('page', pages ? `${page + 1} / ${pages} 页 · 共 ${number(rows.length)} 个` : '没有匹配的会话');
  }
  $('all-sessions').addEventListener('change', () => {
    const checked = $('all-sessions').checked;
    for (const s of filtered()) {
      if (checked) excluded.delete(s.id);
      else excluded.add(s.id);
    }
    renderRows();
    renderStats();
  });
  $('filter').addEventListener('input', () => { page = 0; renderRows(); });
  $('prev').addEventListener('click', () => { page--; renderRows(); });
  $('next').addEventListener('click', () => { page++; renderRows(); });

  function clearPair() {
    $('consent').checked = false;
    $('upload').disabled = true;
    $('confirmation').hidden = true;
    $('pair-form').hidden = false;
    $('code').value = '';
    $('code').setCustomValidity('');
    text('pair-title', '配对年度报告账号');
    text('account', '');
    text('recipient', '');
  }
  for (const id of ['rescan', 'restart']) {
    $(id).addEventListener('click', () => { clearPair(); show('start'); });
  }
  document.querySelectorAll('.back').forEach(button => {
    button.addEventListener('click', () => { clearPair(); show('preview'); });
  });
  function beginPair() {
    bound = false;
    clearPair();
    show('pair');
  }
  $('continue').addEventListener('click', beginPair);
  $('again').addEventListener('click', beginPair);
  $('code').addEventListener('input', () => $('code').setCustomValidity(''));
  $('pair-form').addEventListener('submit', event => {
    event.preventDefault();
    const code = $('code').value.replace(/[\s-]/g, '').toUpperCase();
    if (!/^[A-Z0-9]{12}$/.test(code)) {
      $('code').setCustomValidity('请输入 12 位字母或数字组成的配对码。');
      $('code').reportValidity();
      return;
    }
    run('正在验证配对码…', async () => {
      const result = await local('pair', {code});
      $('code').value = '';
      text('server', config.server);
      text('account', result.account);
      text('send-scope', `${$('day').value || `${config.year} 全年`} · ${$('source').selectedOptions[0].textContent} · ${number(selection().length)} 组`);
      text('send-total', selectedAmounts());
      text('expires', new Date(result.expiresAt).toLocaleString('zh-CN', {hour12: false}) + '（本机时间）');
      $('pair-form').hidden = true;
      $('confirmation').hidden = false;
      text('pair-title', '核对上传信息');
      window.scrollTo(0, 0);
    });
  });
  $('consent').addEventListener('change', () => { $('upload').disabled = !$('consent').checked; });
  $('upload').addEventListener('click', () => {
    if (!$('consent').checked || $('confirmation').hidden || !amount) return;
    run('正在提交所选用量，请保持助手运行…', async () => {
      let data;
      try {
        data = await local('upload', {sessions: selection().map(s => s.id), consent: $('consent').checked});
      } catch (error) {
        // The single-use ticket may already have been consumed by the server.
        if (!bound) beginPair();
        throw error;
      }
      markBound();
      text('recipient', `${$('account').textContent} · ${config.server}`);
      const sources=Object.entries(data.clients || {}).map(([client,stats])=>({client,...stats.added}))
        .filter(b=>b.requests).sort((a,b)=>b.tokens-a.tokens);
      $('receipt').replaceChildren();
      for (const b of sources) $('receipt').append(card(clients[b.client] || b.client,b.tokens,b.requests));
      const row = el('tr', undefined, 'added');
      row.append(el('td', '已计入的电脑记录'), el('td', number(data.added.requests), 'num'), el('td', number(data.added.tokens), 'num'));
      $('outcome').replaceChildren(row);
      text('result-info', '本机用量已上传。回到个人年报，点击「刷新记录」即可查看。');
      show('result');
    });
  });

  // Keep local requests in order even if the viewer is closed and reopened
  // while its report is being calculated. Media transfers run independently.
  let viewing, viewerQueue = Promise.resolve();
  function enqueue(current, work) {
    viewerQueue = viewerQueue.then(async () => {
      if (viewing !== current) return;
      try { await work(); }
      catch (error) {
        if (viewing !== current) return;
        if (current.switcher) setSwitch(current, false);
        else showFailure(current, error.message);
      }
    });
  }
  function stopViewing() {
    if (!viewing) return;
    const current = viewing;
    viewing = undefined;
    clearTimeout(current.timer);
    clearTimeout(current.poll);
    current.switcher?.remove();
    $('screen').replaceChildren();
    $('preparing').hidden = true;
    if ($('cinema').open) $('cinema').close();
    if (current.started) viewerQueue = viewerQueue.then(() => local('stop-viewer')).catch(() => {});
    $('watch-report').focus();
  }
  function showFailure(current, detail) {
    clearTimeout(current.timer);
    clearTimeout(current.poll);
    current.frame = current.report = undefined;
    $('screen').replaceChildren();
    $('screen').hidden = true;
    $('preparing').hidden = false;
    $('preparing').classList.add('failed');
    $('choose-sky').disabled = false;
    $('retry-motion').hidden = false;
    text('prep-title', '加载未完成');
    text('prep-detail', detail || '请检查网络后重试，已校验的素材会保留。');
  }
  function setSwitch(current, ready) {
    const button = current.switcher;
    button.textContent = ready ? '切换动画版' : '重试加载动画';
    button.disabled = false;
    button.title = '从头播放动画版';
  }
  function prepare(current) {
    $('preparing').classList.remove('failed');
    $('retry-motion').hidden = true;
    $('choose-sky').disabled = false;
    text('prep-title', '正在加载动画版');
    text('prep-detail', '准备好后自动打开。也可以先看星空版，稍后手动切换。');
    pollMedia(current, true);
  }
  function pollMedia(current, start = false) {
    enqueue(current, async () => {
      const status = await local('viewer-status', start ? {start:true} : {});
      if (current !== viewing || current.opening) return;
      if (current.switcher) {
        if (status.ready || !status.loading) return setSwitch(current, status.ready);
      } else {
        const bar = $('media-progress');
        bar.max = status.total;
        bar.value = status.verified;
        text('media-count', `已校验 ${status.verified} / ${status.total} 份素材`);
        if (status.ready) return startPlayer(current, false);
        if (!status.loading) return showFailure(current);
      }
      current.poll = setTimeout(() => pollMedia(current), current.switcher ? 1200 : 400);
    });
  }
  function startPlayer(current, offline) {
    if (!current || current.opening || current.frame) return;
    current.opening = true;
    clearTimeout(current.poll);
    $('choose-sky').disabled = true;
    $('retry-motion').hidden = true;
    text('prep-title', offline ? '正在打开星空版' : '正在打开动画版');
    text('prep-detail', '正在本机汇总所选记录。');
    enqueue(current, async () => {
      current.started = true;
      try {
        const result = await local('report', {sessions:selection().map(s=>s.id), offline});
        if (current !== viewing) return;
        const {origin,report} = result;
        if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin) || origin===location.origin || !report || report.totals?.tokens !== amount || result.offline !== offline) {
          throw new Error('本机报告与预览不一致，请重新扫描。');
        }
        const frame = el('iframe');
        frame.id='viewer';
        frame.title='星海来信 · 本机年度报告';
        frame.setAttribute('sandbox','allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox allow-downloads');
        frame.setAttribute('allow','autoplay');
        frame.referrerPolicy='no-referrer';
        frame.src=origin+'/';
        Object.assign(current, {frame,origin,report,offline});
        current.timer = setTimeout(() => {
          if (viewing === current && current.frame === frame) showFailure(current, '播放器未能启动，请重试。');
        },15000);
        $('screen').hidden = false;
        $('screen').replaceChildren(frame);
      } finally { current.opening = false; }
    });
  }
  $('cinema').addEventListener('cancel', event => { event.preventDefault(); stopViewing(); });
  window.addEventListener('message', event => {
    const current = viewing;
    if (!current?.frame || event.source !== current.frame.contentWindow || event.origin !== current.origin) return;
    if (event.data === 'starletter:close') return stopViewing();
    if (event.data === 'starletter:ready' && current.report) {
      event.source.postMessage({type:'starletter:report', report:current.report, offline:current.offline}, current.origin);
      current.report = undefined;
    }
    if (event.data === 'starletter:playing' && !current.playing) {
      current.playing = true;
      clearTimeout(current.timer);
      $('preparing').hidden = true;
      current.frame.focus();
      if (!current.offline) return;
      const button = el('button', '正在准备动画…', 'switch-motion');
      button.id = 'switch-motion';
      button.type = 'button';
      button.disabled = true;
      button.setAttribute('aria-live', 'polite');
      button.addEventListener('click', () => { stopViewing(); openViewer(); });
      current.switcher = button;
      $('cinema').append(button);
      pollMedia(current);
    }
  });
  function openViewer() {
    if (viewing || busy || !amount) return;
    const current = viewing = {};
    $('notice').hidden = true;
    $('screen').hidden = true;
    $('preparing').hidden = false;
    $('media-progress').removeAttribute('value');
    text('media-count', '正在连接素材库…');
    prepare(current);
    $('cinema').showModal();
  }
  $('watch-report').addEventListener('click', openViewer);
  $('choose-sky').addEventListener('click', () => startPlayer(viewing, true));
  $('retry-motion').addEventListener('click', () => prepare(viewing));
  $('cancel-prep').addEventListener('click', stopViewing);

  $('quit').addEventListener('click', () => {
    run('正在退出本机助手…', async () => {
      await local('quit');
      key = '';
      scan = scopeCache = null;
      excluded.clear();
      for (const id of steps) $(id).replaceChildren();
      $('quit').hidden = true;
      document.querySelector('.mode').hidden = true;
      show('closed');
    });
  });
  run('正在连接本机助手…', async () => {
    config = await local('config');
    $('csv-box').hidden = false;
    text('intro', `扫描记录或导入 CSV，免登录看年报。`);
    text('pair-host', config.server);
    text('pair-help', '在个人年报中生成一次性配对码。若有多台电脑，请等上一台收到上传回执后再为这台生成新码。');
    updateScanButton();
  });
})();
