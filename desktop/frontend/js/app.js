'use strict';

const $ = (id) => document.getElementById(id);
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));

const state = { settings: null, gpu: [], files: [], running: false, logs: [], logLoaded: false };

const ENCODERS = {
  auto:  '自动（优先 GPU）',
  nvenc: 'NVIDIA GPU（NVENC）',
  qsv:   'Intel 核显（QSV）',
  amf:   'AMD GPU（AMF）',
  cpu:   'CPU 软件编码',
};

function call(name, ...args) { return window.go.main.App[name](...args); }

/* ---------- 工具函数 ---------- */
function fmtSize(n) {
  if (n == null || isNaN(n)) return '-';
  if (n < 1024) return n + ' B';
  const u = ['KB', 'MB', 'GB', 'TB'];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return (n >= 100 ? n.toFixed(0) : n.toFixed(1)) + ' ' + u[i];
}
function fmtDur(sec) {
  if (!sec || isNaN(sec)) return '-';
  const h = Math.floor(sec / 3600), m = Math.floor(sec % 3600 / 60), s = Math.floor(sec % 60);
  return (h ? h + ':' : '') + String(m).padStart(2, '0') + ':' + String(s).padStart(2, '0');
}
function toast(msg, type) {
  const t = document.createElement('div');
  t.className = 'toast' + (type ? ' t-' + type : '');
  t.textContent = msg;
  $('toasts').appendChild(t);
  setTimeout(() => t.classList.add('out'), 3200);
  setTimeout(() => t.remove(), 3800);
}
function rowByPath(path) {
  return document.querySelector('#fileBody tr[data-path="' + CSS.escape(path) + '"]');
}
function defaults() {
  return { encoder: 'auto', videoCodec: 'h264', mode: 'smaller', targetPct: 75, quality: 23,
           preset: 'balanced', audioMode: 'aac', audioBitrate: 128, outputDir: '', recursive: false,
           audioOnly: false, imageOnly: false, frameInterval: 1.0, imageMaxWidth: 0, imageQuality: 8,
           deleteAfter: true, lastSourceDir: '' };
}

function toggleMode() {
  const smaller = $('mode').value !== 'quality';
  $('targetField').classList.toggle('hidden', !smaller);
  $('qualityField').classList.toggle('hidden', smaller);
}

function toggleOutputModeUI() {
  const mode = document.querySelector('input[name="outMode"]:checked')?.value || 'video';
  const isImage = mode === 'image';
  const isAudio = mode === 'audio';
  // JPG 参数区显示/隐藏
  $('imageParams').classList.toggle('hidden', !isImage);
  // 视频模式参数：video + audio 都可用；audio/image 模式下禁用视频参数
  ['encoder', 'codec', 'mode', 'targetPct', 'quality', 'preset'].forEach(id => {
    const el = $(id); if (el) el.disabled = !isVideoMode();
  });
  // audioBitrate 在 video/audio 模式都可用，image 模式禁用
  const abRow = $('audioBitrateRow');
  if (abRow) abRow.style.opacity = isImage ? '0.4' : '';
}
function isVideoMode() {
  return (document.querySelector('input[name="outMode"]:checked')?.value || 'video') === 'video';
}

/* ---------- 初始化 ---------- */
window.addEventListener('DOMContentLoaded', init);

async function init() {
  bindUI();
  registerEvents();
  try {
    await waitGo();
    const info = await call('GetInitInfo');
    $('badgeFfmpeg').textContent = info.ffmpegPath ? 'FFmpeg ✓' : 'FFmpeg 未找到';
    $('badgeFfmpeg').classList.toggle('bad', !info.ffmpegPath);
    $('badgeDb').textContent = info.dbOk ? 'SQLite ✓' : 'SQLite ✗';
    $('badgeDb').classList.toggle('bad', !info.dbOk);
    state.settings = Object.assign(defaults(), info.settings || {});
    fillForm();
    const gpu = await call('DetectGPU');
    state.gpu = gpu || [];
    fillEncoders();
    $('badgeGpu').textContent = state.gpu.length
      ? 'GPU: ' + state.gpu.join(' / ').toUpperCase()
      : '无 GPU · 使用 CPU';
  } catch (e) {
    toast('初始化失败：' + e, 'error');
  }
}

function waitGo() {
  return new Promise((res, rej) => {
    let n = 0;
    const t = setInterval(() => {
      if (window.go && window.go.main && window.go.main.App) { clearInterval(t); res(); }
      else if (++n > 100) { clearInterval(t); rej(new Error('Wails 绑定不可用')); }
    }, 50);
  });
}

/* ---------- 表单 ---------- */
function fillEncoders() {
  const sel = $('encoder');
  sel.innerHTML = '';
  for (const [key, label] of Object.entries(ENCODERS)) {
    const o = document.createElement('option');
    o.value = key; o.textContent = label;
    if (key !== 'cpu' && key !== 'auto' && !state.gpu.includes(key)) {
      o.textContent += '（不可用）';
      o.disabled = true;
    }
    sel.appendChild(o);
  }
  sel.value = state.settings.encoder && ENCODERS[state.settings.encoder] ? state.settings.encoder : 'auto';
}

function fillForm() {
  const s = state.settings;
  if (s.lastSourceDir) $('srcDir').value = s.lastSourceDir;
  if (s.outputDir) $('outDir').value = s.outputDir;
  $('recursive').checked = !!s.recursive;
  $('deleteAfter').checked = !!s.deleteAfter;
  // 三选一输出模式
  const mode = s.imageOnly ? 'image' : (s.audioOnly ? 'audio' : 'video');
  const el = document.querySelector(`input[name="outMode"][value="${mode}"]`);
  if (el) el.checked = true;
  // JPG 参数
  $('frameInterval').value = String(s.frameInterval || 1);
  $('imageMaxWidth').value = String(s.imageMaxWidth || 0);
  $('imageQuality').value = String(s.imageQuality || 8);
  toggleOutputModeUI();
  $('codec').value = s.videoCodec === 'hevc' ? 'hevc' : 'h264';
  $('mode').value = s.mode === 'quality' ? 'quality' : 'smaller';
  $('targetPct').value = (s.targetPct >= 50 && s.targetPct <= 90) ? s.targetPct : 75;
  $('targetVal').textContent = $('targetPct').value + '%';
  toggleMode();
  $('preset').value = ['fast', 'balanced', 'quality', 'slow'].includes(s.preset) ? s.preset : 'balanced';
  $('audioMode').value = s.audioMode === 'copy' ? 'copy' : 'aac';
  $('audioBitrate').value = String(s.audioBitrate || 128);
  applyQualityRange();
  const q = $('quality');
  q.value = (s.quality >= +q.min && s.quality <= +q.max) ? s.quality : (+q.min + +q.max) / 2 | 0;
  $('qualityVal').textContent = q.value;
  toggleAudioBitrate();
}

function applyQualityRange() {
  const hevc = $('codec').value === 'hevc';
  const q = $('quality');
  q.min = hevc ? 20 : 16;
  q.max = hevc ? 34 : 30;
  $('qualityHint').textContent = hevc
    ? '建议 28：HEVC 同等画质下更小'
    : '建议 23：画质几乎无损，Xvid 源可缩 30~60%';
}

function toggleAudioBitrate() {
  $('audioBitrateRow').classList.toggle('hidden', $('audioMode').value === 'copy');
}

function collectSettings() {
  let enc = $('encoder').value;
  if (enc === 'auto') enc = state.gpu[0] || 'cpu';
  return {
    encoder: enc,
    videoCodec: $('codec').value,
    mode: $('mode').value,
    targetPct: +$('targetPct').value,
    quality: +$('quality').value,
    preset: $('preset').value,
    audioMode: $('audioMode').value,
    audioBitrate: +$('audioBitrate').value,
    outputDir: $('outDir').value,
    recursive: $('recursive').checked,
    audioOnly: document.querySelector('input[name="outMode"][value="audio"]').checked,
    imageOnly: document.querySelector('input[name="outMode"][value="image"]').checked,
    frameInterval: parseFloat($('frameInterval').value) || 1,
    imageMaxWidth: parseInt($('imageMaxWidth').value) || 0,
    imageQuality: parseInt($('imageQuality').value) || 8,
    deleteAfter: $('deleteAfter').checked,
    lastSourceDir: $('srcDir').value,
  };
}

/* ---------- 事件绑定 ---------- */
function bindUI() {
  $('btnBrowseSrc').onclick = async () => { const d = await call('PickFolder'); if (d) { $('srcDir').value = d; try { await call('SaveDirs', d, ''); } catch (e) {} } };
  $('btnBrowseOut').onclick = async () => { const d = await call('PickFolder'); if (d) { $('outDir').value = d; try { await call('SaveDirs', '', d); } catch (e) {} } };
  $('btnScan').onclick = scan;
  $('btnStart').onclick = start;
  $('btnStop').onclick = async () => { try { await call('Stop'); } catch (e) {} };

  $('codec').onchange = () => { applyQualityRange(); $('quality').value = $('codec').value === 'hevc' ? 28 : 23; $('qualityVal').textContent = $('quality').value; };
  $('quality').oninput = () => { $('qualityVal').textContent = $('quality').value; };
  $('mode').onchange = () => { toggleMode(); };
  $('targetPct').oninput = () => { $('targetVal').textContent = $('targetPct').value + '%'; };
  $('audioMode').onchange = () => { toggleAudioBitrate(); };
  document.querySelectorAll('input[name="outMode"]').forEach(r =>
    r.addEventListener('change', () => toggleOutputModeUI()));
  ['frameInterval', 'imageMaxWidth', 'imageQuality'].forEach(id => {
    const el = $(id); if (el) el.addEventListener('change', () => toggleOutputModeUI());
  });

  document.querySelectorAll('.tab').forEach(t => t.onclick = () => switchTab(t.dataset.tab));

  bindClearBtn('btnClearHistory', '清空历史', async () => {
    await call('ClearHistory');
    loadHistory();
    toast('转换记录已清空');
  });
  bindClearBtn('btnClearLogs', '清空日志', async () => {
    await call('ClearLogs');
  });
}

// 危险按钮二次确认：第一次点变成"确认清空？"，3 秒内再点才执行
function bindClearBtn(id, label, action) {
  const btn = $(id);
  let armed = false, timer = null;
  btn.onclick = async () => {
    if (!armed) {
      armed = true;
      btn.textContent = '确认清空？';
      btn.classList.add('confirm');
      timer = setTimeout(() => {
        armed = false;
        btn.textContent = label;
        btn.classList.remove('confirm');
      }, 3000);
      return;
    }
    clearTimeout(timer);
    armed = false;
    btn.textContent = label;
    btn.classList.remove('confirm');
    try { await action(); } catch (e) { toast('清空失败：' + e, 'error'); }
  };
}

function registerEvents() {
  const rt = window.runtime;
  if (!rt) return;
  rt.EventsOn('fileStart', (d) => {
    const tr = rowByPath(d.path);
    if (tr) {
      tr.querySelector('.state').textContent = '转换中';
      tr.querySelector('.pbar').classList.remove('hidden');
      tr.querySelector('.pfill').style.width = '0%';
    }
  });
  rt.EventsOn('fileProgress', (d) => {
    const tr = rowByPath(d.path);
    if (!tr) return;
    const st = tr.querySelector('.state');
    if (d.pct != null) st.textContent = d.pct.toFixed(1) + '%' + (d.speed ? ' · ' + d.speed : '');
    else st.textContent = '已转 ' + fmtDur(d.time);
    tr.querySelector('.pbar').classList.remove('hidden');
    tr.querySelector('.pfill').style.width = (d.pct || 0) + '%';
  });
  rt.EventsOn('fileDone', onFileDone);
  rt.EventsOn('fileDeleted', (d) => {
    const tr = rowByPath(d.path);
    if (tr) {
      tr.querySelector('.state').textContent = '完成 · 原文件已删';
      state.files = state.files.filter(f => f.path !== d.path);
    }
  });
  rt.EventsOn('queueStart', () => setRunning(true));
  rt.EventsOn('allDone', (d) => {
    setRunning(false);
    showSummary(d);
    const pct = d.inBytes > 0 ? Math.round((1 - d.outBytes / d.inBytes) * 100) : 0;
    toast(`转换完成：成功 ${d.done} / 失败 ${d.failed} / 取消 ${d.cancelled}` +
      (d.outBytes > 0 ? `，总体缩小 ${pct}%` : ''), d.failed ? 'warn' : '');
    if (document.querySelector('#page-history') && !document.querySelector('#page-history').classList.contains('hidden')) loadHistory();
  });
  rt.EventsOn('log', (d) => {
    state.logs.push(d);
    if (state.logs.length > 600) state.logs.splice(0, 100);
    if (isLogVisible()) appendLogLine(d);
  });
  rt.EventsOn('logsCleared', () => {
    state.logs = [];
    $('logBox').innerHTML = '';
  });
}

/* ---------- 扫描 ---------- */
async function scan() {
  const dir = $('srcDir').value;
  if (!dir) { toast('请先选择源目录', 'warn'); return; }
  $('btnScan').disabled = true;
  $('btnScan').textContent = '扫描中…';
  try {
    const files = await call('ScanDir', dir, $('recursive').checked);
    state.files = files;
    renderFiles();
    toast(`扫描完成：${files.length} 个视频文件`);
  } catch (e) {
    toast('扫描失败：' + e, 'error');
  }
  $('btnScan').disabled = false;
  $('btnScan').textContent = '扫描视频文件';
}

function renderFiles() {
  const tb = $('fileBody');
  tb.innerHTML = '';
  for (const f of state.files) {
    const tr = document.createElement('tr');
    tr.dataset.path = f.path;
    if (f.err) {
      // 无法读取的文件：列出并标明原因，禁止勾选转换
      tr.className = 'row-bad';
      tr.innerHTML =
        `<td><input type="checkbox" class="chk" disabled></td>` +
        `<td class="fname" title="${esc(f.path)}">${esc(f.name)}</td>` +
        `<td>-</td><td>-</td><td>-</td><td>-</td>` +
        `<td class="sz">${fmtSize(f.size)}</td>` +
        `<td colspan="3"><span class="state err">${esc(f.err)}</span></td>`;
      tb.appendChild(tr);
      continue;
    }
    tr.innerHTML =
      `<td><input type="checkbox" class="chk" checked></td>` +
      `<td class="fname" title="${esc(f.path)}">${esc(f.name)}</td>` +
      `<td>${esc(f.vcodec)}</td>` +
      `<td>${f.width}×${f.height}</td>` +
      `<td>${f.fps ? f.fps.toFixed(2) : '-'}</td>` +
      `<td>${fmtDur(f.duration)}</td>` +
      `<td class="sz">${fmtSize(f.size)}</td>` +
      `<td><span class="state">待转换</span><div class="pbar hidden"><div class="pfill"></div></div></td>` +
      `<td class="nsz">-</td>` +
      `<td class="ratio">-</td>`;
    tb.appendChild(tr);
  }
  $('emptyTip').classList.toggle('hidden', state.files.length > 0);
  updateSummary();
}

function updateSummary() {
  const el = $('summary');
  if (!state.files.length) { el.textContent = '未扫描'; return; }
  const okFiles = state.files.filter(f => !f.err);
  const badFiles = state.files.filter(f => f.err);
  const total = okFiles.reduce((a, f) => a + f.size, 0);
  const sel = [...document.querySelectorAll('#fileBody tr')]
    .filter(tr => {
      const c = tr.querySelector('.chk');
      return c && !c.disabled && c.checked;
    }).length;
  let text = `${okFiles.length} 个可转换 · 已选 ${sel} · 共 ${fmtSize(total)}`;
  if (badFiles.length) text += ` · ${badFiles.length} 个无法读取`;
  el.textContent = text;
}

/* ---------- 转换 ---------- */
async function start() {
  const paths = [...document.querySelectorAll('#fileBody tr')]
    .filter(tr => {
      const c = tr.querySelector('.chk');
      return c && !c.disabled && c.checked;
    })
    .map(tr => tr.dataset.path);
  const files = state.files.filter(f => paths.includes(f.path) && !f.err);
  if (!files.length) { toast('请至少勾选一个文件', 'warn'); return; }
  if (state.running) { toast('已有任务在转换中', 'warn'); return; }
  for (const f of files) resetRow(f.path);
  const s = collectSettings();
  try {
    await call('Start', files, s);
  } catch (e) {
    toast('' + e, 'error');
  }
}

function resetRow(path) {
  const tr = rowByPath(path);
  if (!tr) return;
  tr.classList.remove('row-done', 'row-fail', 'row-cancel');
  tr.querySelector('.state').textContent = '排队中';
  tr.querySelector('.state').title = '';
  tr.querySelector('.pbar').classList.add('hidden');
  tr.querySelector('.pfill').style.width = '0%';
  tr.querySelector('.nsz').textContent = '-';
  tr.querySelector('.ratio').textContent = '-';
  tr.querySelector('.ratio').className = 'ratio';
}

function onFileDone(d) {
  const tr = rowByPath(d.path);
  if (tr) {
    tr.querySelector('.pbar').classList.add('hidden');
    const st = tr.querySelector('.state');
    tr.classList.remove('row-done', 'row-fail', 'row-cancel');
    if (d.status === 'done') {
      tr.classList.add('row-done');
      st.textContent = '完成';
      tr.querySelector('.nsz').textContent = fmtSize(d.newSize);
      const rEl = tr.querySelector('.ratio');
      if (d.oldSize > 0) {
        const r = d.newSize / d.oldSize;
        rEl.textContent = (r < 1 ? '↓ ' : '↑ ') + Math.round(r * 100) + '%';
        rEl.className = 'ratio ' + (r < 1 ? 'good' : 'bad');
      }
    } else if (d.status === 'failed') {
      tr.classList.add('row-fail');
      st.textContent = '失败';
      st.title = d.err || '';
      const name = d.path.split(/[\\/]/).pop();
      toast(`转换失败：${name}`, 'error');
    } else {
      tr.classList.add('row-cancel');
      st.textContent = '已取消';
    }
  }
  updateSummary();
}

function setRunning(r) {
  state.running = r;
  $('btnStart').classList.toggle('hidden', r);
  $('btnStop').classList.toggle('hidden', !r);
  document.querySelector('.sidebar').classList.toggle('locked', r);
}

function showSummary(d) {
  let text;
  if (d.inBytes > 0) {
    const pct = Math.round((1 - d.outBytes / d.inBytes) * 100);
    text = `完成 ${d.done}/${d.total} · 失败 ${d.failed} · 总体${pct >= 0 ? '缩小' : '增大'} ${Math.abs(pct)}%`;
  } else {
    text = `完成 ${d.done}/${d.total} · 失败 ${d.failed} · 取消 ${d.cancelled}`;
  }
  $('summary').textContent = text;
}

/* ---------- Tab 页 ---------- */
function switchTab(name) {
  document.querySelectorAll('.tab').forEach(t => t.classList.toggle('active', t.dataset.tab === name));
  ['convert', 'history', 'logs'].forEach(n =>
    $('page-' + n).classList.toggle('hidden', n !== name));
  if (name === 'history') loadHistory();
  if (name === 'logs') loadLogs();
}

async function loadHistory() {
  try {
    const rows = await call('GetHistory');
    const tb = $('historyBody');
    tb.innerHTML = '';
    (rows || []).forEach(r => {
      const tr = document.createElement('tr');
      let ratio = '-', cls = '';
      if (r.status === 'done' && r.size > 0) {
        const rt = r.outSize / r.size;
        ratio = (rt < 1 ? '↓ ' : '↑ ') + Math.round(rt * 100) + '%';
        cls = rt < 1 ? 'good' : 'bad';
      }
      const stMap = { done: '完成', failed: '失败', cancelled: '已取消' };
      tr.innerHTML =
        `<td class="fname" title="${esc(r.outPath || r.path)}">${esc(r.name)}</td>` +
        `<td class="sz">${fmtSize(r.size)}</td>` +
        `<td class="nsz">${r.status === 'done' ? fmtSize(r.outSize) : '-'}</td>` +
        `<td class="ratio ${cls}">${ratio}</td>` +
        `<td class="${r.status === 'done' ? 'row-done' : 'row-fail'}"><span class="state">${stMap[r.status] || r.status}</span></td>` +
        `<td>${esc(r.startedAt)}</td>` +
        `<td>${esc(r.finishedAt)}</td>`;
      tb.appendChild(tr);
    });
    $('historyEmpty').classList.toggle('hidden', (rows || []).length > 0);
  } catch (e) {
    toast('读取历史失败：' + e, 'error');
  }
}

async function loadLogs() {
  if (state.logLoaded) return;
  try {
    const rows = await call('GetLogs', 500);
    state.logs = rows || [];
    state.logLoaded = true;
    const box = $('logBox');
    box.innerHTML = '';
    state.logs.forEach(appendLogLine);
  } catch (e) {}
}

function isLogVisible() {
  const p = $('page-logs');
  return p && !p.classList.contains('hidden');
}

function appendLogLine(d) {
  const box = $('logBox');
  const div = document.createElement('div');
  div.className = 'logline lvl-' + (d.level || 'info');
  div.innerHTML = `<span class="lts">${esc(d.ts || '')}</span><span class="ltag">[${(d.level || 'info').toUpperCase()}]</span>${esc(d.file ? d.file + ' ' : '')}${esc(d.msg || '')}`;
  box.appendChild(div);
  while (box.children.length > 600) box.removeChild(box.firstChild);
  box.scrollTop = box.scrollHeight;
}
