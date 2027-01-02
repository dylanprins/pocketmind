'use strict';
/* Pocketmind page. No libraries, no build step.
   Sections: helpers, server calls, state and polling, top bar, running work, live figures, chat, markdown, pages, start. */

// ---------------------------------------------------------------- helpers

const $ = id => document.getElementById(id);

/** Make an element. Text always goes in as text, never as HTML. */
function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(props || {})) {
    if (value === undefined || value === null || value === false) continue;
    if (name.startsWith('on')) el.addEventListener(name.slice(2), value);
    else if (name === 'class') el.className = value;
    else el.setAttribute(name, value === true ? '' : value);
  }
  el.append(...kids.flat(9).filter(Boolean));
  return el;
}

/** Let a moving element join in at the point where it would have been, so a redraw does not make it jump. */
function inStep(el) {
  el.style.animationDelay = `-${Math.round(performance.now())}ms`;
  return el;
}
const spinner = () => inStep(h('span', { class: 'spin', 'aria-hidden': 'true' }));

/** A button. `key` lets keyboard focus survive a redraw and marks the action as busy. A busy button shows
    a spinner, and `doing` as its text when that is given. A label made of elements has to show that itself. */
function button(label, key, onclick, cls = 'btn', extra = {}) {
  const { off, doing, ...rest } = extra, busy = S.busy.has(key);
  return h('button', {
    type: 'button', class: busy ? cls + ' busy' : cls, 'data-k': key, 'aria-disabled': (off || busy) && 'true', ...rest,
    onclick: () => { if (!off && !S.busy.has(key)) onclick(); },
  }, busy && typeof label === 'string' ? [spinner(), doing || label] : label);
}

// While a button is held down nothing is redrawn, so a click can never miss its target.
let held = false;
const hold = () => { held = true; };
const release = () => { if (held) setTimeout(() => { held = false; render(); }, 60); };
addEventListener('pointerdown', e => { if (e.button === 0 && e.target.closest('button, a, summary, label')) hold(); }, true);
addEventListener('contextmenu', release, true);
addEventListener('pointerup', release, true);
addEventListener('pointercancel', release, true);
addEventListener('keydown', e => { if (e.key === ' ' && e.target.closest('button, summary')) hold(); }, true);
addEventListener('keyup', e => { if (e.key === ' ') release(); }, true);
addEventListener('blur', () => { held = false; });

/** Redraw `el` only when `data` differs from the last time. */
function paint(el, data, build) {
  const now = JSON.stringify(data);
  if (el.painted === now || held) return;
  el.painted = now;
  const active = document.activeElement;
  const key = active && el.contains(active) && active.dataset.k;
  el.replaceChildren(...[build()].flat(9).filter(Boolean));
  if (key) {
    const again = el.querySelector(`[data-k="${CSS.escape(key)}"]`);
    (again || $('main')).focus({ preventScroll: true });  // the page itself when the button is gone
  }
}

function size(gb) {
  if (gb === undefined || gb === null) return '';
  if (gb < 1) return Math.max(1, Math.round(gb * 1000)) + ' MB';
  return (gb < 10 ? Math.round(gb * 10) / 10 : Math.round(gb)) + ' GB';
}

function left(seconds) {
  if (seconds < 60) return 'less than a minute left';
  if (seconds < 5400) return `about ${Math.round(seconds / 60)} min left`;
  return `about ${Math.round(seconds / 3600)} hours left`;
}
/** How long something has been going. */
const elapsed = ms => ms < 60000 ? `${Math.max(0, Math.floor(ms / 1000))} s` : `${Math.floor(ms / 60000)} min`;

/** Quiet inline message. The same message is never shown twice at once. */
function notice(text, id = text) {
  if ([...$('notices').children].some(n => n.dataset.id === id)) return;
  const el = h('div', { class: 'notice', 'data-id': id },
    h('p', null, text),
    h('button', { type: 'button', class: 'text-btn', onclick: () => el.remove() }, 'Dismiss'));
  $('notices').append(el);
}
function clearNotice(id) {
  for (const n of [...$('notices').children]) if (n.dataset.id === id) n.remove();
}

/** Ask a question in a window. Gives back false, true, or the typed text. */
function ask({ title, text = '', yes, value }) {
  const box = $('ask'), input = $('ask-input');
  $('ask-title').textContent = title;
  $('ask-text').textContent = text;
  $('ask-text').hidden = !text;
  $('ask-yes').textContent = yes;
  input.hidden = value === undefined;
  input.value = value || '';
  return new Promise(resolve => {
    let answer = false;
    const accept = () => { answer = value === undefined ? true : input.value.trim(); box.close(); };
    $('ask-yes').onclick = accept;
    $('ask-no').onclick = () => box.close();
    input.onkeydown = e => { if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); accept(); } };
    box.onclose = () => resolve(answer);
    box.showModal();
    if (value === undefined) $('ask-no').focus();
    else input.select();
  });
}

/** Tokens in short: 65536 is 64K. */
const contextSize = n => n >= 1048576 ? Math.round(n / 1048576) + 'M' : Math.round(n / 1024) + 'K';

// ----------------------------------------------------------- server calls

const GONE = 'Pocketmind is not running any more. Open it again from its icon.';
const RESTARTED = 'Pocketmind was started again. Open it from its icon to continue.';

function token() {
  const found = document.cookie.match(/(?:^|;\s*)pm_token=([^;]*)/);
  return found ? decodeURIComponent(found[1]) : '';
}

/** Plain text for whatever shape an error has. */
function errorText(error, fallback) {
  if (typeof error === 'string' && error) return error;
  if (error && typeof error.message === 'string') return error.message;
  return fallback;
}

async function request(path, body, { method = body === undefined ? 'GET' : 'POST', signal, keepalive, headers: more } = {}) {
  const raw = body instanceof Blob, headers = { 'X-PM-Token': token(), ...more };
  if (body !== undefined) headers['Content-Type'] = raw ? 'application/octet-stream' : 'application/json';
  let res;
  try {
    res = await fetch('/api/' + path, {
      method, headers, signal, keepalive, body: raw ? body : JSON.stringify(body),
    });
  } catch (err) {
    if (err.name === 'AbortError') throw err;
    throw Object.assign(new Error(GONE), { lost: true });
  }
  if (res.status === 401) throw Object.assign(new Error(RESTARTED), { lost: true });
  if (!res.ok) {
    let data = {};
    try { data = await res.json(); } catch { /* the answer was not JSON */ }
    throw Object.assign(new Error(errorText(data.error, `Pocketmind could not do that (error ${res.status}).`)), { status: res.status });
  }
  return res;
}

const get = async path => (await request(path)).json();

/** Show what went wrong. When the program is gone, that is one notice, replaced when the reason changes. */
function showError(err) {
  if (S.quit) return;
  if (!err.lost) return notice(err.message);
  if (S.lost !== err.message) clearNotice('lost');
  S.lost = err.message;
  listsFor = '';  // load everything again once it is back
  notice(err.message, 'lost');
}

/** Send something, keep the button busy meanwhile, show what went wrong. */
async function act(key, path, body = {}) {
  if (S.busy.has(key)) return false;
  S.busy.add(key);
  render(true);
  try {
    await request(path, body);
    return true;
  } catch (err) {
    showError(err);
    return false;
  } finally {
    S.busy.delete(key);
    if (refreshing) await refreshing;  // that one may have been asked before the change
    await refresh();
    render(true);
  }
}

// ------------------------------------------------------ state and polling

const S = {
  state: null, models: null, engines: null, libraries: null, software: null, sites: null, jobs: [], guides: null,
  busy: new Set(),
  starting: null,        // { family, since } between pressing Start and the server saying "loading"
  open: new Set(),       // model families with their versions unfolded
  guide: null,           // { name, text }
  picked: null,          // engine that was just chosen, until the server has it
  pickedContext: null,   // the same for the context size
  stats: null,           // the live figures, or null when there are none to trust
  lost: '',              // why the program cannot be reached, or empty
  quit: false,           // Quit was pressed and has worked
};
const seenJobs = new Map();
const cancelled = new Set();
const samples = new Map();  // job id -> [[time, bytes], ...] to work out the speed
let firstJobs = true;

const ENGINE_NAMES = { auto: 'Automatic', llama: 'llama.cpp', splash: 'Splash', omlx: 'oMLX' };
const engineName = id => (S.engines || []).find(e => e.id === id)?.title || ENGINE_NAMES[id] || id || '';
const family = id => (S.models || []).find(m => m.family === id);
const running = () => S.state?.model && S.state.model.state !== 'off' ? S.state.model : null;
const modelName = m => family(m.family)?.title || m.name || m.family;
const offline = () => S.state?.mode === 'offline';

/** One word for what the model is doing, counting a Start that was just pressed. */
function modelState() {
  if (measuring()) return 'loading';  // the model goes on and off by itself then, and is not there to use
  if (S.starting) return 'loading';
  return S.state?.model?.state || 'off';
}
const currentName = () => measuring() ? (family(measuring().target)?.title || measuring().target)
  : S.starting ? (family(S.starting.family)?.title || S.starting.family)
  : running() ? modelName(running()) : '';

const isStart = job => job.kind === 'start';
const isMeasure = job => job.kind === 'measure';
const isDownload = job => job.kind === 'model' || job.kind === 'library';
const isWork = job => isStart(job) || job.kind === 'agent' || job.kind === 'service';
const activeJobs = () => S.jobs.filter(j => j.state === 'running' && isDownload(j));
// When the program does not answer, the page cannot know what still runs, so it shows no work
const workJobs = () => S.lost ? [] : S.jobs.filter(j => j.state === 'running' && isWork(j));
const workFor = (kind, id) => workJobs().find(j => j.kind === kind && j.target === id);
const measuring = () => S.jobs.find(j => isMeasure(j) && j.state === 'running');
const jobNumber = job => Number(String(job.id).replace(/\D/g, ''));
/** The last time this model was measured, until its result is dismissed. */
function measureJob(id) {
  const last = S.jobs.filter(j => isMeasure(j) && j.target === id).sort((a, b) => jobNumber(b) - jobNumber(a))[0];
  return last && !dismissed.has(last.id) ? last : null;
}

// Results the user has put away. Kept for this tab, so a reload does not bring them back.
const DISMISSED = 'pm.dismissed';
const dismissed = new Set();
try {
  const kept = JSON.parse(sessionStorage.getItem(DISMISSED));
  if (kept.key === token()) kept.ids.forEach(id => dismissed.add(id));
} catch { /* none kept */ }
function dismiss(job) {
  dismissed.add(job.id);
  try { sessionStorage.setItem(DISMISSED, JSON.stringify({ key: token(), ids: [...dismissed] })); } catch { /* only until a reload then */ }
  render(true);
}
/** A program that was started again counts its jobs from one, so forget the old ones. */
function forgetJobs() {
  for (const kept of [seenJobs, samples, cancelled, dismissed]) kept.clear();
  try { sessionStorage.removeItem(DISMISSED); } catch { /* nothing kept */ }
  firstJobs = true;
  listsFor = '';
}
const jobFor = (kind, id) => S.jobs.find(j => j.state === 'running' && j.target === id && (!j.kind || j.kind === kind));
const percent = j => j.totalBytes > 0 ? Math.min(100, Math.floor(100 * j.doneBytes / j.totalBytes)) : null;

function takeJobs(jobs) {
  const now = Date.now();
  let finished = false;
  for (const job of jobs) {
    const before = seenJobs.get(job.id);
    if (!firstJobs && job.state !== 'running' && before !== job.state) {
      finished = true;
      if (isStart(job)) S.starting = null;
      if (job.state === 'failed' && !cancelled.has(job.id) && !isMeasure(job)) {
        notice(`${job.label}: ${job.message || 'this did not work.'}`, 'job-' + job.id);
      }
    }
    seenJobs.set(job.id, job.state);
    if (job.state === 'running') {
      const list = samples.get(job.id) || [];
      list.push([now, job.doneBytes || 0]);
      while (list.length > 2 && now - list[0][0] > 8000) list.shift();
      samples.set(job.id, list);
    } else samples.delete(job.id);
  }
  firstJobs = false;
  S.jobs = jobs;
  return finished;
}

function speed(job) {
  const list = samples.get(job.id) || [];
  if (list.length < 2) return 0;
  const [t0, b0] = list[0], [t1, b1] = list[list.length - 1];
  return t1 > t0 ? Math.max(0, (b1 - b0) / (t1 - t0) * 1000) : 0;
}

let listsFor = '';
async function loadLists() {
  const names = ['models', 'engines', 'libraries', 'software'];
  const results = await Promise.allSettled(names.map(get));
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') S[names[i]] = r.value || [];
    else {
      listsFor = '';  // try again at the next round
      showError(r.reason);
    }
  });
}

let refreshing = null, lastToken = token();
/** Ask for the state and the jobs; ask for the longer lists only when something changed. */
function refresh() {
  if (!refreshing) refreshing = doRefresh().finally(() => { refreshing = null; });
  return refreshing;
}
async function doRefresh() {
  try {
    const [state, jobList] = await Promise.all([get('state'), get('jobs')]);
    const jobs = jobList || [];
    if (token() !== lastToken) { lastToken = token(); forgetJobs(); S.guides = null; if (section() === 'settings') loadGuides(); }
    S.state = state;
    if (S.lost) loadChats().then(saveRest);  // it is back
    S.lost = '';
    const finished = takeJobs(jobs);
    const m = state.model || {};
    if (S.starting && ((m.state !== 'off' && m.family === S.starting.family)
      || Date.now() - S.starting.since > 20000 && !jobs.some(j => j.state === 'running'))) S.starting = null;
    clearNotice('lost');
    const key = JSON.stringify([m.state, m.family, m.name, state.engine, state.mode, state.dataDir, state.ctxSetting, state.hermes?.installed]);
    if (finished || key !== listsFor) { listsFor = key; await loadLists(); }
  } catch (err) {
    if (!err.lost) S.lost = '';  // it did answer
    if (!err.lost || S.lost !== err.message) showError(err);  // once it is dismissed, stay quiet
  }
  render();
}

let timer = 0;
async function poll() {
  clearTimeout(timer);
  if (document.hidden || S.quit) return;
  await refresh();
  readStats();  // not waited for: the figures may be late, the rest of the page may not
  clearTimeout(timer);
  if (!S.quit) timer = setTimeout(poll, S.lost ? 4000 : 1000);
}
document.addEventListener('visibilitychange', () => { if (!document.hidden) poll(); });

// Things you can do with a model
async function startModel(id, engine) {
  const m = family(id);
  if (m && fit(m) === 'big' && !await ask({
    title: `${m.title} is too big for this computer`,
    text: `It needs ${size(m.memGB)} of memory${budget() ? ` and about ${size(budget())} is available` : ''}. It may be very slow or stop halfway.`,
    yes: 'Start anyway',
  })) return;
  S.starting = { family: id, since: Date.now() };
  const ok = await act('start-' + id + (engine || ''), 'models/start', engine ? { family: id, engine } : { family: id });
  if (!ok) { S.starting = null; render(true); }
}
async function measure(m) {
  const now = running();
  if (now && !await ask({
    title: `Measure ${m.title}?`,
    text: `This stops ${modelName(now)}, which is running now. It can take a few minutes.`,
    yes: 'Stop it and measure',
  })) return;
  act('measure-' + m.family, 'models/measure', { family: m.family });
}
function stopModel() { S.starting = null; return act('stop', 'stop'); }
function setMode() { return act('mode', 'mode', { mode: offline() ? 'normal' : 'offline' }); }
function cancelJob(job) { cancelled.add(job.id); return act('cancel-' + job.id, 'jobs/cancel', { id: job.id }); }

const budget = () => S.state?.machine?.budgetGB || 0;
/** "missing" only says the model is not on the drive, so work out the memory part here. */
function fit(m) {
  if (m.fit !== 'missing') return m.fit;
  if (!budget() || !m.memGB) return '';
  return m.memGB > budget() ? 'big' : m.memGB > budget() * 0.9 ? 'tight' : 'fits';
}
/** The pack a family uses when nothing special is chosen. */
const mainPack = m => m.packs?.find(p => p.id === m.runsAs) || m.packs?.find(p => p.engines?.includes(m.engine)) || m.packs?.[0];

// ------------------------------------------------------------------- quit

function askQuit() {
  const canLeave = running() && !measuring();  // halfway a measurement there is nothing worth leaving on
  const downloads = activeJobs().length > 0;
  $('quit-text').textContent = [downloads && 'Downloads stop too.',
    canLeave && 'Stopping the model also closes Hermes and the library.'].filter(Boolean).join(' ');
  $('quit-text').hidden = !$('quit-text').textContent;
  $('quit-stop').textContent = running() ? 'Quit and stop the model' : 'Quit';
  $('quit-leave').hidden = !canLeave;
  $('quit-ask').showModal();
  $('quit-no').focus();
}
async function quit(stop) {
  if (S.busy.has('quit')) return;
  const btn = $(stop ? 'quit-stop' : 'quit-leave'), label = btn.textContent;
  const buttons = $('quit-ask').querySelectorAll('button');
  S.busy.add('quit');
  btn.textContent = 'Quitting';
  for (const b of buttons) b.setAttribute('aria-disabled', 'true');
  try {
    if (answering) saveChat(answering.chat);  // what there is of the answer
    await Promise.all(saving.values());
    await request('quit', { stop });
    S.quit = true;
    clearTimeout(timer);
    if (answering) answering.stop.abort();
    document.querySelector('.top').hidden = document.querySelector('.shell').hidden = true;
    $('gone').hidden = false;
    document.title = 'Pocketmind has quit';
  } catch (err) {
    showError(err);
  }
  S.busy.delete('quit');
  btn.textContent = label;
  for (const b of buttons) b.removeAttribute('aria-disabled');
  $('quit-ask').close();
  if (S.quit) $('gone').focus();
}
function setupQuit() {
  $('quit').addEventListener('click', askQuit);
  $('quit-stop').addEventListener('click', () => quit(true));
  $('quit-leave').addEventListener('click', () => quit(false));
  $('quit-no').addEventListener('click', () => { if (!S.busy.has('quit')) $('quit-ask').close(); });
  $('quit-ask').addEventListener('cancel', e => { if (S.busy.has('quit')) e.preventDefault(); });
}

// ---------------------------------------------------------------- top bar

function renderTop() {
  const s = S.state;
  $('quit').hidden = !s || !!S.lost;
  if (S.lost) {
    paint($('status'), S.lost, () => h('div', { class: 'now' }, h('span', { class: 'dot', 'aria-hidden': 'true' }),
      h('span', { class: 'now-name quiet' }, S.lost === RESTARTED ? 'Open it again' : 'Not running')));
    return;
  }
  if (!s) return;
  const what = modelState(), jobs = activeJobs();
  const total = jobs.reduce((n, j) => n + (j.totalBytes || 0), 0);
  const done = jobs.reduce((n, j) => n + (j.doneBytes || 0), 0);
  const share = total ? `${Math.floor(100 * done / total)}%` : '';
  const name = currentName(), free = size(s.freeGB);
  const busyMeasuring = !!measuring();
  paint($('status'), [what, name, busyMeasuring, jobs.length, share, s.mode, free, [...S.busy]], () => [
    jobs.length > 0 && h('a', { class: 'nowrap', href: '#downloads', 'data-k': 'top-jobs', 'aria-label': `Downloading ${share}` },
      h('span', { class: share && 'long' }, 'Downloading '), share),
    busyMeasuring ? h('a', { class: 'now', href: '#models', 'data-k': 'top-measure' },
      h('span', { class: 'dot wait', 'aria-hidden': 'true' }), h('span', { class: 'now-name' }, `Measuring ${name}`))
    : h('div', { class: 'now' },
      h('span', { class: 'dot' + (what === 'ready' ? ' on' : what === 'loading' ? ' wait' : ''), 'aria-hidden': 'true' }),
      h('span', { class: 'now-name' + (what === 'off' ? ' quiet' : '') },
        what === 'off' ? 'No model running' : what === 'loading' ? `Loading ${name}` : name),
      what !== 'off' && button('Stop', 'stop', stopModel, 'text-btn', { doing: 'Stopping', 'aria-label': `Stop ${name}` })),
    h('button', {
      type: 'button', class: S.busy.has('mode') ? 'switch busy' : 'switch', role: 'switch', 'data-k': 'mode', 'aria-checked': String(offline()),
      'aria-label': 'Offline mode', 'aria-disabled': S.busy.has('mode') && 'true', onclick: setMode,
      title: offline() ? 'On: agents use the library instead of the web' : 'Off: agents can search the web',
    }, h('span', null, 'Offline', h('span', { class: 'long' }, ' mode')), h('i')),
    free && h('span', { class: 'free quiet nowrap' }, `${free} free`),
  ]);
}

// ----------------------------------------------------------- running work
// Starting a model, opening an agent and starting the library show in a strip above every section,
// and as a line at the thing that was clicked. Downloads have their own section.

/** How far a job is, or a moving block while that is not known. */
function progressBar(job) {
  const known = job.doneBytes > 0 && job.doneBytes < job.totalBytes, fill = h('div');
  if (known) fill.style.width = percent(job) + '%'; else inStep(fill);
  return h('div', { class: known ? 'bar' : 'bar moving', role: 'progressbar', 'aria-label': job.label,
    'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': known && String(percent(job)) }, fill);
}

/** What a job is doing now, shown at the thing that was clicked. */
const workLine = job => job && h('span', { class: 'small work-line' }, spinner(), job.message || job.label);

function renderWork() {
  // The Chat section shows a loading model itself. Before the program calls the model loading, an engine
  // or the model may still be downloading, and then the strip shows the job in Chat too, with its bar
  const jobs = workJobs().filter(j => !(isStart(j) && section() === 'chat' && S.state?.model?.state === 'loading'));
  paint($('work-strip'), [jobs, [...S.busy]], () => jobs.map(j => h('div', { class: 'work' },
    spinner(), h('b', null, j.label), h('span', { class: 'work-text', title: j.message }, j.message),
    h('span', { class: 'fact quiet nowrap', 'data-since': j.started }),
    button('Cancel', 'cancel-' + j.id, () => cancelJob(j), 'text-btn', { doing: 'Cancelling', 'aria-label': `Cancel ${j.label}` }),
    progressBar(j))));
  // The time changes every second. It is set in place, so the button beside it stays the same one
  for (const el of $('work-strip').querySelectorAll('[data-since]')) el.textContent = elapsed(Date.now() - el.dataset.since);
}

// ----------------------------------------------------------- live figures
// The same figures are drawn small in the side bar and large on the Activity page. An element says
// what it shows: data-text, data-fill (a bar) or data-graph.

const POINTS = 40, COLUMNS = 12;  // of a graph over time (as many as the program keeps), and of the speed graph
let readingStats = false;
let paces = [], written = null;  // the speed of the last answers, for its graph
let counting = null;  // { chat, written, ended }: the chat whose use of the context is not known yet

async function readStats() {
  if (S.lost) { S.stats = null; renderStats(); renderRoom(); return; }
  if (readingStats || S.quit) return;
  readingStats = true;
  const asked = Date.now();
  try {
    S.stats = await get('stats');
    countContext(asked);
    countPace();
  } catch { S.stats = null; }  // refresh() tells when the program is gone
  readingStats = false;
  if (section() === 'activity') render(); else { renderStats(); renderRoom(); }
}

/** The figures are of the last answer, so keep them with the chat that got it. */
function countContext(asked) {
  if (!counting) return;
  const { model, context, speed: pace } = S.stats, { chat, ended } = counting;
  const isNew = pace.tokensWritten !== counting.written && context.used > 0;
  if (isNew) chat.context = { used: context.used, model: model.name };
  if (!ended || asked - ended < 1200) return;  // the program repeats its figures for a second
  counting = null;
  if (isNew) saveChat(chat);
}
function countPace() {
  const { busy, model, speed: pace } = S.stats;
  if (paces.model !== model.name) paces = Object.assign([], { model: model.name });
  if (busy || pace.tokensWritten === written) return;
  written = pace.tokensWritten;
  if (pace.tokensPerSecond > 0) paces = Object.assign([...paces, pace.tokensPerSecond].slice(-COLUMNS), { model: model.name });
}

const gb = n => `${n.toFixed(1)} GB`;
const ofGB = (n, all) => `${n.toFixed(1)} of ${size(all)}`;
const count = n => n.toLocaleString('en');
const part = (n, all) => all > 0 ? Math.min(100, Math.max(0, 100 * n / all)) : 0;
const share = n => n > 0 && n < 1 ? 'Under 1%' : `${Math.round(n)}%`;

function svg(tag, props, ...kids) {
  const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
  for (const [name, value] of Object.entries(props)) el.setAttribute(name, value);
  el.append(...kids);
  return el;
}
const graph = name => h('div', { class: 'graph', 'data-graph': name, 'aria-hidden': 'true' },
  svg('svg', { viewBox: `0 0 ${POINTS - 1} 100`, preserveAspectRatio: 'none' }, svg('path', { class: 'under' }), svg('path', {})),
  h('i', { class: 'tip' }));
const columns = () => h('div', { class: 'graph columns', 'data-graph': 'pace', 'aria-hidden': 'true' },
  svg('svg', { viewBox: `0 0 ${COLUMNS} 100`, preserveAspectRatio: 'none' }, svg('path', { class: 'old' }), svg('path', {})));
const meter = (...names) => h('div', { class: 'meter', 'aria-hidden': 'true' },
  names.map(name => h('i', { class: { model: 'model-part', chat: 'context-part', context: 'context-part' }[name], 'data-fill': name })));
const live = name => h('span', { 'data-text': name });
const gauge = (label, name, cls, ...kids) => h('div', { class: cls }, h('div', { class: 'gauge' }, h('span', null, label), live(name)), kids);

/** What there is to show; a page is built again only when this changes. */
function statsShape() {
  const now = S.stats;
  return now && { what: modelState(), title: now.model.title, engine: now.model.engineTitle, paced: now.speed.tokensPerSecond > 0,
    gpu: now.gpu.percent >= 0, vram: now.gpu.vramTotalGB > 0 };
}

/** Side bar: everything at a glance. */
function statsPanel({ what, paced, gpu, vram }) {
  return [
    what === 'ready' && paced && h('div', { class: 'pace' }, h('div', { class: 'brief' }, 'Speed'),
      h('div', { class: 'big' }, live('pace')), columns(), h('div', { class: 'unit' }, 'tokens a second')),
    what === 'ready' && gauge('Context', 'chat', '', meter('chat')),
    gauge('Memory', 'memory', '', meter('model', 'others')),
    vram && gauge('Graphics memory', 'vram', 'vram', meter('vram')),
    gauge('Processor', 'cpu', 'load', graph('cpu')),
    gpu && gauge('Graphics', 'gpu', 'load', graph('gpu')),
  ];
}

function activityPage() {
  const shape = statsShape();
  if (!shape) return [h('h1', null, 'Activity'), h('p', { class: 'lead' }, 'There are no live figures right now.')];
  const { what, title, engine, paced, gpu, vram } = shape, on = what === 'ready';
  const row = (label, name, note, ...kids) => h('section', { class: 'live', 'aria-label': label },
    h('div', null, h('h2', { class: 'row-title' }, label), h('p', { class: 'big' }, live(name)), h('p', { class: 'small fact' }, note)),
    h('div', null, kids));
  return [
    h('h1', null, 'Activity'),
    h('p', { class: 'lead' }, what === 'off' ? ['No model is running. ', h('a', { href: '#models' }, 'Start one'), ' to see its speed and context here.']
      : on ? `${title || currentName()}${engine ? ` runs on ${engine}` : ' is running'}.` : `Loading ${title || currentName()}. Its part of the memory fills up as it loads.`),
    h('div', { class: 'rows' },
      on && paced && row('Speed', 'pace', 'tokens a second', columns(), h('p', { class: 'legend' }, live('written'))),
      on && row('Context', 'context', live('context-note'), graph('context'), meter('context')),
      row('Memory', 'memory', live('memory-note'), graph('memory'), meter('model', 'others'),
        h('p', { class: 'legend' },
          what !== 'off' && h('span', null, h('i', { class: 'model-part' }), live('model-note')),
          h('span', null, h('i'), live('others-note')), h('span', null, h('i', { class: 'free-part' }), live('free-note')))),
      vram && row('Graphics memory', 'vram', live('vram-note'), meter('vram')),
      gpu && row('Graphics', 'gpu', live('gpu-note'), graph('gpu')),
      row('Processor', 'cpu', S.state.machine?.chip || '', graph('cpu'))),
    h('p', { class: 'times' }, h('span', null, '2 minutes ago'), h('span', null, 'Now')),
  ];
}

const each = (kind, name, change) => document.querySelectorAll(`[data-${kind}="${name}"]`).forEach(change);

/** A line over time, the newest at the right. Unknown values (-1) leave a gap. */
function drawGraph(name, values, on) {
  const list = (values || []).slice(-POINTS), from = POINTS - list.length;
  const runs = [];
  list.forEach((value, i) => {
    if (value < 0) return;
    if (!(list[i - 1] >= 0)) runs.push([]);
    runs[runs.length - 1].push([from + i, 100 - Math.min(100, value)]);
  });
  for (const run of runs) if (run.length === 1) run.unshift([run[0][0] - .5, run[0][1]]);  // one point alone is a short dash
  const line = runs.map(run => 'M' + run.map(p => p.join(' ')).join('L')).join('');
  const under = runs.map(run => `M${run[0][0]} 100L${run.map(p => p.join(' ')).join('L')}V100Z`).join('');
  const last = list[list.length - 1];
  each('graph', name, el => {
    const [fill, stroke] = el.querySelectorAll('path');
    fill.setAttribute('d', under);
    stroke.setAttribute('d', line);
    el.classList.toggle('on', on);
    el.lastChild.hidden = !(last >= 0);
    el.lastChild.style.bottom = `${Math.min(100, last)}%`;
  });
}
function drawPaces() {
  const top = Math.max(...paces), at = i => `M${i + .5} 100V${100 - 100 * paces[i] / top}`;
  each('graph', 'pace', el => {
    const [old, last] = el.querySelectorAll('path');
    old.setAttribute('d', paces.slice(0, -1).map((_, i) => at(i)).join(''));
    last.setAttribute('d', paces.length ? at(paces.length - 1) : '');
    el.classList.toggle('on', S.stats.busy);
  });
}

/** Tokens the chat on screen took up at its last answer, if this model counted them. */
const chatUse = () => shown().context && shown().context.model === S.stats?.model.name ? shown().context.used : 0;

function renderStats() {
  const now = S.stats, shape = statsShape();
  $('stats').hidden = !now || section() === 'activity';
  if (!now) return;
  paint($('stats'), shape, () => statsPanel(shape));
  const { model, context, memory, gpu, cpu, history = {} } = now, working = now.busy || shape.what === 'loading';
  const holds = shape.what === 'off' ? 0 : Math.min(model.memoryGB, memory.usedGB), others = memory.usedGB - holds;
  const texts = {
    pace: now.speed.tokensPerSecond.toFixed(1), written: `One column for each answer. ${count(now.speed.tokensWritten)} tokens written since Pocketmind started.`,
    chat: share(part(chatUse(), model.ctx)), context: share(part(context.used, context.size)),
    'context-note': context.used ? `${count(context.used)} of ${count(context.size)} tokens` : `Room for ${count(context.size)} tokens`,
    memory: `${memory.percent}%`, 'memory-note': ofGB(memory.usedGB, memory.totalGB),
    'model-note': `${model.title || 'The model'} ${gb(holds)}`, 'others-note': `${shape.what === 'off' ? 'In use' : 'Everything else'} ${gb(others)}`,
    'free-note': `Free ${gb(Math.max(0, memory.totalGB - memory.usedGB))}`,
    cpu: `${cpu.percent}%`, gpu: `${gpu.percent}%`, 'gpu-note': gpu.name || '',
    vram: share(part(gpu.vramUsedGB, gpu.vramTotalGB)), 'vram-note': shape.vram ? ofGB(gpu.vramUsedGB, gpu.vramTotalGB) : '',
  };
  for (const [name, text] of Object.entries(texts)) each('text', name, el => { if (el.textContent !== text) el.textContent = text; });
  const fills = { chat: part(chatUse(), model.ctx), context: part(context.used, context.size), model: part(holds, memory.totalGB),
    others: part(others, memory.totalGB), vram: part(gpu.vramUsedGB, gpu.vramTotalGB) };
  for (const [name, n] of Object.entries(fills)) each('fill', name, el => { el.style.width = `${n}%`; });
  for (const name of ['cpu', 'gpu', 'memory', 'context']) drawGraph(name, history[name], working && name !== 'context');
  drawPaces();
}

/** Beside the message box: how much of the context this chat fills. */
function renderRoom() {
  const most = S.stats?.model.ctx || 0, el = $('room');
  el.hidden = !most || modelState() !== 'ready';
  if (el.hidden) return;
  const used = chatUse(), full = part(used, most), nearly = full >= 85, all = contextSize(most);
  $('room-ring').style.strokeDasharray = `${full} 100`;
  el.classList.toggle('full', nearly);
  paint($('room-text'), [used && share(full), nearly, all], () => used
    ? [h('span', null, share(full)), h('span', { class: 'long' }, nearly ? ' of context, nearly full' : ` of ${all} context`)]
    : [h('span', null, all), h('span', { class: 'long' }, ' context')]);
  el.title = used ? `This chat fills ${count(used)} of the ${count(most)} tokens the model can keep in mind`
    : `The model can keep ${count(most)} tokens in mind`;
  el.setAttribute('aria-valuenow', String(Math.round(full)));
  el.setAttribute('aria-valuetext', el.title);
}

// ------------------------------------------------------------------- chat

const OLD = 'pm.chat.';  // chats used to be kept in the browser under this name
const newDraft = () => ({ tools: true, folders: [], sites: [], messages: [] });
/* A chat: { id, title, updated, tools, folders: [path], sites: [host], messages: [
     { role: 'user', content, files: [{ kind: 'text', name, text, pages, truncated } or { kind: 'image', name, url }] },
     { role: 'assistant', content, thinking, note, steps: [{ id, name, label, at, ok, summary }] } ] }
   `at` is the place in `content` where the step happened.
   `sites` may be opened in this chat without asking.
   `context` is { used, model }: the tokens it took up at its last answer, and which model counted them. */
let chats = [];        // newest first. Without `messages` it is on the drive and has not been opened yet
let current = null;    // null = a new chat that has nothing in it yet
let draft = newDraft();  // what is chosen for that new chat; it becomes the chat with the first message
let answering = null;  // { chat, msg, stop, draw, question }. `question` is { id, step, address, host }: a page the model may open only if you allow it
let attached = [];     // files for the next message; one that is still being read has `stop` instead of its content
const reading = () => attached.some(f => f.stop);
const shown = () => current || draft;
const chatPath = id => 'chats/' + encodeURIComponent(id);

// Keeping chats on the drive

const unsaved = new Set();
const saving = new Map();  // chat -> the save that is busy; one at a time, so an older one never lands last
let saveTimer = 0;
let changes = 0;             // counts saves and deletes, to notice a list that was asked for before one
const chatData = ({ id, title, updated, tools, folders, sites, messages, context }) => ({ id, title, updated, tools, folders, sites, messages, context });

function saveChat(chat) {
  if (!chats.includes(chat) || !chat.messages || S.quit) return;
  unsaved.add(chat);
  changes++;
  if (!saving.has(chat)) saving.set(chat, putChat(chat).finally(() => saving.delete(chat)));
  return saving.get(chat);
}
async function putChat(chat) {
  while (unsaved.has(chat) && chats.includes(chat)) {
    unsaved.delete(chat);
    try {
      await request(chatPath(chat.id), chatData(chat), { method: 'PUT' });
      changes++;
      if (!unsaved.size) clearNotice('storage');
    } catch (err) {
      unsaved.add(chat);
      if (S.quit) return;
      notice('This chat could not be saved on the drive. You can go on, and it is saved with your next message if that works again.', 'storage');
      if (err.lost) { clearTimeout(saveTimer); saveTimer = setTimeout(saveRest, 5000); }
      return;
    }
  }
  unsaved.delete(chat);  // it may have been deleted meanwhile
}
/** What is here is newer than what is on the drive. */
const inUse = chat => unsaved.has(chat) || saving.has(chat) || answering?.chat === chat;
const saveRest = () => Promise.all([...unsaved].map(saveChat));

/** Take over the list on the drive, without losing what is only here so far. */
async function loadChats() {
  let list, asked;
  try { do { asked = changes; list = await get('chats') || []; } while (asked !== changes); } catch (err) { showError(err); return; }
  const known = new Map(chats.map(c => [c.id, c]));
  const next = list.map(entry => {
    const chat = known.get(entry.id), updated = Number(entry.updated) || 0;
    known.delete(entry.id);
    if (!chat) return { id: entry.id, title: entry.title || 'Chat', updated };
    if (inUse(chat)) return chat;
    chat.title = entry.title || 'Chat';
    if (updated > chat.updated) {  // changed in another tab
      chat.updated = updated;
      if (chat === current) openMessages(chat);
      else delete chat.messages;
    }
    return chat;
  });
  for (const chat of known.values()) {
    if (inUse(chat)) next.push(chat);
    else if (chat === current) { current = null; draft = newDraft(); renderMessages(); }  // deleted in another tab
  }
  chats = next.sort((a, b) => b.updated - a.updated);
  renderChat();
}

/** Once: bring the chats this browser still has to the drive. One leaves the browser only when it is safe there. */
async function moveOldChats() {
  let keys = [];
  try { keys = Object.keys(localStorage).filter(key => key.startsWith(OLD)); } catch { return; }
  for (const key of keys) {
    let chat = null;
    try { chat = JSON.parse(localStorage.getItem(key)); } catch { /* cannot be read, so nothing to move */ }
    if (chat?.id && Array.isArray(chat.messages)) {
      chat = { ...newDraft(), ...chat, id: String(chat.id).replace(/[^A-Za-z0-9_-]/g, '-').slice(0, 80) };
      const there = chats.find(c => c.id === chat.id);
      if (!there) { chats.push(chat); await saveChat(chat); if (unsaved.has(chat)) continue; }
    }
    try { localStorage.removeItem(key); } catch { /* it is tried again next time */ }
  }
  if (keys.length) { chats.sort((a, b) => b.updated - a.updated); renderChat(); }
}

/** Get the messages of a chat from the drive. */
async function openMessages(chat) {
  chat.failed = false;
  try {
    const data = await get(chatPath(chat.id));
    if (inUse(chat)) return;  // a message was sent meanwhile
    if (!data || typeof data !== 'object') throw new Error('This chat could not be read.');
    Object.assign(chat, { title: data.title || chat.title, tools: data.tools !== false,
      folders: Array.isArray(data.folders) ? data.folders : [], sites: Array.isArray(data.sites) ? data.sites : [], messages: Array.isArray(data.messages) ? data.messages : [], context: data.context });
  } catch (err) {
    chat.failed = true;
    if (err.lost) showError(err);
  }
  if (chat !== current) return;
  renderMessages();
  renderChat();
  scrollDown(true);
}

// What the model gets to read

/** Some models write their thinking inside the answer, between <think> tags. */
function splitText(text) {
  const m = text.match(/^\s*<think>([\s\S]*?)(?:<\/think>\s*|$)/);
  return m ? [m[1], text.slice(m[0].length)] : ['', text];
}
/** An answer in order: [text, step, text, ...], with the thinking taken out. */
function split(msg) {
  const all = msg.content || '', thoughts = [msg.thinking || ''], parts = [];
  let from = 0;
  const take = to => {
    const [thinking, text] = splitText(all.slice(from, to));
    thoughts.push(thinking);
    if (text.trim()) parts.push(text);
    from = to;
  };
  for (const step of msg.steps || []) { take(step.at); parts.push(step); }
  take(all.length);
  return { thinking: thoughts.map(t => t.trim()).filter(Boolean).join('\n\n'), parts,
    answer: parts.filter(p => typeof p === 'string').join('\n\n') };
}

function fileText(file) {
  const longest = Math.max(2, ...(file.text.match(/`+/g) || []).map(run => run.length));
  const fence = '`'.repeat(longest + 1);  // longer than any inside, so the file cannot end its own block
  const name = file.name.replace(/[\r\n`]+/g, ' ');  // a name with line breaks could end the block early
  return `Attached file ${name}:\n${fence}\n${file.text}${file.text.endsWith('\n') ? '' : '\n'}${fence}`;
}
function userContent(msg) {
  if (!msg.files?.length) return msg.content;
  const parts = msg.files.map(f => f.kind === 'text' ? { type: 'text', text: fileText(f) }
    : canSee() ? { type: 'image_url', image_url: { url: f.url } }
    : { type: 'text', text: `(The picture ${f.name} was attached here, but you cannot see pictures.)` });
  if (msg.content) parts.push({ type: 'text', text: msg.content });
  return parts;
}
const asParts = content => typeof content === 'string' ? [{ type: 'text', text: content }] : content;

/** Finished turns only, and never two of one side in a row. */
function history(chat, upTo) {
  const out = [];
  for (const msg of chat.messages) {
    if (msg === upTo) break;
    const content = msg.role === 'user' ? userContent(msg) : split(msg).answer.trim();
    if (!content) continue;
    const last = out[out.length - 1];
    if (last?.role !== msg.role) out.push({ role: msg.role, content });
    else if (typeof last.content === 'string' && typeof content === 'string') last.content += '\n\n' + content;
    else last.content = [...asParts(last.content), ...asParts(content)];
  }
  return out;
}

/** The program tells what it is doing for the answer: a step starts, needs your permission, or ends. */
function takeStep(msg, pm) {
  if (pm.type === 'tool_start') {
    (msg.steps ||= []).push({ id: pm.id, name: pm.name, label: pm.label || pm.name || 'Working', at: msg.content.length });
    if (msg.thinking) msg.thinking = msg.thinking.trimEnd() + '\n\n';
  } else if (pm.type === 'tool_end') {
    const step = msg.steps?.findLast(s => s.id === pm.id && s.ok === undefined);
    if (step) { step.ok = pm.ok !== false; step.summary = pm.summary || ''; }
    if (answering.question?.step === pm.id) setQuestion(null);
  } else if (pm.type === 'ask') {
    setQuestion({ id: pm.id, step: pm.step, address: String(pm.address || ''), host: pm.host });
  } else if (pm.type === 'site_allowed' && pm.scope === 'chat' && pm.host) {  // the program keeps the ones for always
    const { chat } = answering;
    chat.sites = [...new Set([...chat.sites || [], pm.host])];
    saveChat(chat);
  }
}

const QUESTION = 'The model wants to open a page it was not given:';

/** The open question belongs to the answer being written and not to the chat, so it is never saved. */
function setQuestion(question) {
  answering.question = question;
  // Said from outside the messages: those are marked busy during an answer, and screen readers skip them then
  $('question-said').textContent = question ? `${QUESTION} ${question.address}` : '';
}

/** `allow` is once, chat (this site in this chat), always (this site) or no. */
async function decide(question, allow) {
  const turn = answering;
  if (turn?.question !== question) return;
  setQuestion(null);
  turn.draw?.();
  $('main').focus({ preventScroll: true });  // the button is gone. Not the message box: then the next question would not get focus
  try {
    await request('chat/approve', { id: question.id, allow });
  } catch (err) {
    if (err.status === 404) return;  // too late, the program went on without it
    showError(err);
    const waits = turn.msg.steps?.some(s => s.id === question.step && s.ok === undefined);
    if (answering === turn && !turn.question && waits) { setQuestion(question); drawSoon(); }
  }
}

async function answer(chat, msg) {
  const stop = new AbortController();
  answering = { chat, msg, stop, draw: null };
  counting = { chat, written: S.stats?.speed.tokensWritten ?? 0, ended: 0 };
  msg.note = 'This answer was cut off.';  // stays only if the page closes halfway
  saveChat(chat);
  renderMessages();
  renderChat();
  scrollDown(true);
  let ended = false, note = '';
  try {
    const res = await request('chat', { chat: chat.id, messages: history(chat, msg), tools: chat.tools, folders: chat.folders, sites: chat.sites || [] }, { signal: stop.signal });
    const reader = res.body.getReader(), decoder = new TextDecoder();
    let rest = '';
    while (!ended) {
      const { done, value } = await reader.read();
      rest += done ? decoder.decode() + '\n' : decoder.decode(value, { stream: true });
      const lines = rest.split('\n');
      rest = lines.pop();
      for (const line of lines) {
        if (!line.startsWith('data:')) continue;
        const data = line.slice(5).trim();
        if (data === '[DONE]') { ended = true; break; }
        let part;
        try { part = JSON.parse(data); } catch { continue; }
        if (part.error) throw new Error(errorText(part.error, 'The model stopped with an error.'));
        if (part.pm) { takeStep(msg, part.pm); continue; }
        const choice = part.choices?.[0];
        if (!choice) continue;
        const delta = choice.delta || {};
        msg.thinking = (msg.thinking || '') + (delta.reasoning_content || delta.reasoning || '');
        msg.content += delta.content || '';
        if (choice.finish_reason === 'length') note = 'The answer reached the maximum length.';
      }
      drawSoon();
      if (done) break;
    }
    reader.cancel().catch(() => {});
    if (!ended) note = 'The connection to the model broke off.';
    else if (!note && !split(msg).answer.trim()) note = 'The model gave no answer.';
  } catch (err) {
    note = err.name === 'AbortError' ? 'Stopped.'
      : err instanceof TypeError ? 'The connection to the model broke off.' : err.message;
  }
  if (note) msg.note = note; else delete msg.note;
  if (!msg.thinking) delete msg.thinking;
  chat.updated = Date.now();
  setQuestion(null);
  answering = null;
  if (counting?.chat === chat) counting.ended = Date.now();
  saveChat(chat);
  if (chat === current) { const down = atBottom(); renderMessages(); scrollDown(down); }
  renderChat();
}

let drawTimer = 0;
function drawSoon() {
  if (drawTimer) return;
  drawTimer = setTimeout(() => {
    drawTimer = 0;
    if (!answering || answering.chat !== current || !answering.draw) return;
    if (held) { drawSoon(); return; }  // a question can be the last thing for minutes, so it must not be skipped
    const down = atBottom(), old = document.querySelector('.question');
    answering.draw();
    scrollDown(down);
    const now = document.querySelector('.question');
    // Never while the message box is in use, or an Enter meant for it would give permission
    if (now && now !== old && down && document.activeElement !== $('input')) now.querySelector('button').focus({ preventScroll: true });
  }, 80);
}
const atBottom = () => { const el = $('chat-scroll'); return el.scrollHeight - el.scrollTop - el.clientHeight < 80; };
const scrollDown = yes => { if (yes) $('chat-scroll').scrollTop = $('chat-scroll').scrollHeight; };

function send() {
  const input = $('input'), text = input.value.trim();
  if (answering || reading() || (!text && !attached.length)) return;
  if (modelState() !== 'ready') {
    notice(measuring() ? 'A model is being measured. When that is done, start a model and send your message.'
      : modelState() === 'loading' ? 'The model is still loading. You can send your message in a moment.'
      : 'Start a model first, then send your message.', 'not-ready');
    return;
  }
  clearNotice('not-ready');
  if (current && !current.messages) return;  // still being opened
  if (!canSee() && attached.some(f => f.kind === 'image')) { notice(noPictures(), 'files'); return; }
  clearNotice('files');
  if (!current) {
    const title = (text || attached[0].name).replace(/\s+/g, ' ');
    current = Object.assign(draft, { id: Date.now().toString(36) + Math.random().toString(36).slice(2, 7),
      title: title.length > 48 ? title.slice(0, 47).trim() + '…' : title });
    draft = newDraft();
    chats.push(current);
  }
  current.updated = Date.now();
  chats.sort((a, b) => b.updated - a.updated);
  const msg = { role: 'assistant', content: '' };
  current.messages.push({ role: 'user', content: text, ...(attached.length && { files: attached }) }, msg);
  attached = [];
  input.value = '';
  grow();
  answer(current, msg);
}

function retry(chat, msg) {
  if (answering) return;
  if (modelState() !== 'ready') { notice('Start a model first, then try again.', 'not-ready'); return; }
  msg.content = '';
  delete msg.thinking;
  delete msg.steps;
  answer(chat, msg);
}

async function copy(text, btn) {
  try {
    await navigator.clipboard.writeText(text);
    btn.textContent = 'Copied';
    setTimeout(() => { btn.textContent = 'Copy'; }, 1500);
  } catch { notice('The browser did not allow copying. Select the text and copy it yourself.'); }
}

// Files for the next message, and linked folders

const TEXT_MAX = 200 * 1024, PDF_MAX = 40 * 1024 * 1024, IMAGE_MAX = 8 * 1024 * 1024;
const PICTURES = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', webp: 'image/webp', gif: 'image/gif' };
const DOCS = /^(pdf|docx?|dotx?|xls[xm]?|pp[ts]x?|rtf|od[tsp]|epub|pages|numbers|key|msg)$/;
const canSee = () => modelState() === 'ready' && S.state.model.vision === true;
const noPictures = () => modelState() === 'ready' ? 'This model cannot read pictures. Documents and text files work.'
  : 'Start a model that can read pictures first. Documents and text files can be attached now.';

/** The text in a file, or null when it is something else. */
function decodeText(bytes) {
  if (bytes[0] === 0xFF && bytes[1] === 0xFE) return new TextDecoder('utf-16le').decode(bytes);
  if (bytes[0] === 0xFE && bytes[1] === 0xFF) return new TextDecoder('utf-16be').decode(bytes);
  if (bytes.some(b => b < 9 || (b > 13 && b < 32 && b !== 27))) return null;
  try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes); }
  catch { return new TextDecoder('windows-1252').decode(bytes); }  // older Windows files
}
/** Read one file the way the message needs it. What cannot be used is an error in plain words. */
async function readFile(file, signal) {
  const ending = file.name.includes('.') ? file.name.split('.').pop().toLowerCase() : '';
  const picture = PICTURES[ending] || Object.values(PICTURES).find(type => type === file.type);
  if (picture) {
    if (!canSee()) throw Object.assign(new Error(noPictures()), { plain: true });
    if (file.size > IMAGE_MAX) throw new Error(`${file.name} is too big. A picture can be up to 8 MB.`);
    const url = await new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(new Blob([file], { type: picture }));
    });
    return { kind: 'image', name: file.name, url };
  }
  if (/^(audio|video)\//.test(file.type) && !/^tsx?$/.test(ending) || /^image\//.test(file.type) && !/svg/.test(file.type))
    throw new Error(`${file.name} cannot be attached. Documents, text files and pictures (PNG, JPG, WebP, GIF) work.`);
  if (!file.size) throw new Error(`${file.name} is empty.`);
  // small plain text is read here; documents (PDF, Word, Excel, PowerPoint, OpenDocument, RTF, EPUB,
  // Pages...) and long text go to the program, which takes the text out
  if (file.size <= TEXT_MAX && !DOCS.test(ending)) {
    const plain = decodeText(new Uint8Array(await file.arrayBuffer()));
    if (plain !== null) {
      if (!plain.trim()) throw new Error(`${file.name} is empty.`);
      return { kind: 'text', name: file.name, text: plain };
    }
  }
  if (file.size > PDF_MAX) throw new Error(`${file.name} is too big. A document can be up to 40 MB.`);
  const res = await request('files/text', file, { signal, headers: { 'X-File-Name': encodeURIComponent(file.name) } });
  const { text, pages, truncated } = await res.json();
  if (!text?.trim()) throw new Error(`No text was found in ${file.name}.`);
  return { kind: 'text', name: file.name, text, pages, truncated: !!truncated };
}
async function attach(files) {
  clearNotice('files');
  const wrong = new Set();
  const items = files.map(file => ({ name: file.name, stop: new AbortController() }));
  attached = [...attached, ...items];
  renderChat();
  $('input').focus();
  await Promise.all(files.map(async (file, i) => {
    const item = items[i];
    let done = null;
    try { done = await readFile(file, item.stop.signal); }
    catch (err) {
      if (err.name === 'AbortError') return;  // its chip was removed
      if (err.lost) showError(err);
      else wrong.add(err instanceof DOMException ? `${file.name} could not be read.`
        : err.plain || err.message.includes(file.name) ? err.message : `${file.name}: ${err.message}`);
    }
    attached = attached.flatMap(f => f !== item ? [f] : done ? [done] : []);
    renderChat();
  }));
  if (wrong.size) notice([...wrong].join(' '), 'files');
}

async function linkFolder() {
  const chat = shown();
  if (S.busy.has('folder')) return;
  S.busy.add('folder');
  renderChat();
  try {
    const { path } = await (await request('folders/pick', {})).json();
    if (path && !chat.folders.includes(path)) { chat.folders = [...chat.folders, path]; saveChat(chat); }
  } catch (err) { showError(err); }
  S.busy.delete('folder');
  renderChat();
}
const lastPart = path => path.split(/[\\/]/).filter(Boolean).pop() || path;

const fileNote = f => f.stop ? 'reading...' : f.truncated ? 'first part only' : '';
const fileTitle = f => f.name + (f.pages ? `, ${f.pages} ${f.pages === 1 ? 'page' : 'pages'}` : '');
/** A small label. With `remove` it gets a cross. */
const chip = (label, title, note, key, remove) => h('li', { class: 'chip', title }, h('span', null, label),
  note && h('span', { class: 'chip-note' }, note),
  remove && h('button', { type: 'button', class: 'cross', 'data-k': key, 'aria-label': `Remove ${label}`, onclick: remove }));

// Drawing

function stepNode(step, live) {
  const busy = live && step.ok === undefined, asks = busy && answering.question?.step === step.id;
  return h('div', { class: 'step' }, h('span', null, step.label), ' ',
    busy ? h('span', { class: asks ? 'working asks' : 'working', role: 'img', 'aria-label': asks ? 'waiting for you' : 'busy' })
      : h('span', { class: 'quiet' }, step.ok === undefined ? 'Not finished' : step.summary || (step.ok ? 'Done' : 'Did not work')));
}

/** May the model open this page? The site stands out in the address, as that is what to judge. */
function questionNode(question) {
  const [, before, site, after] = question.address.match(/^((?:[a-z]+:\/\/)?(?:[^/?#\\]*@)?)([^/?#\\]*)(.*)$/is);
  const choice = (label, allow, cls) => button(label, 'question-' + allow, () => decide(question, allow), cls, { 'aria-describedby': 'question-address' });
  return h('div', { class: 'question', role: 'group', 'aria-label': QUESTION.slice(0, -1) },
    h('p', null, QUESTION),
    h('code', { id: 'question-address', dir: 'ltr' }, before, h('b', null, site), after),
    h('p', { class: 'site' }, 'Site: ', h('b', { dir: 'ltr' }, question.host || site.replace(/:\d*$/, ''))),
    h('div', { class: 'actions' },
      choice('Allow once', 'once', 'btn primary'),
      choice('Allow this site in this chat', 'chat'),
      choice('Always allow this site', 'always'),
      choice("Don't allow", 'no')));
}

function messageNode(chat, msg, isLast) {
  if (msg.role === 'user') {
    return h('div', { class: 'msg user' },
      msg.files?.length > 0 && h('ul', { class: 'chips', 'aria-label': 'Attached files' }, msg.files.map(f => chip(f.name, fileTitle(f), fileNote(f)))),
      msg.content && h('div', { class: 'said' }, msg.content));
  }
  const live = answering?.msg === msg;
  const label = h('summary', null, 'Thinking'), thoughts = h('div');
  const think = h('details', { class: 'think' }, label, thoughts);
  const body = h('div', { class: 'prose' });
  const below = h('div');  // the question, under the step it is about. Apart from the text, so a redraw leaves its focus and selection alone
  let asked = null;
  const draw = () => {
    const { thinking, parts, answer: text } = split(msg), last = parts[parts.length - 1];
    const waits = live && (last === undefined || (typeof last !== 'string' && last.ok !== undefined));
    think.hidden = !thinking;
    thoughts.textContent = thinking;
    label.textContent = waits ? 'Thinking…' : 'Thinking';
    body.replaceChildren(...parts.map(p => typeof p === 'string' ? markdown(p) : stepNode(p, live)),
      ...(waits ? [h('div', { class: 'waiting', 'aria-label': 'Writing an answer' })] : []));
    const question = live && answering?.question || null;
    if (question !== asked) below.replaceChildren(...(question ? [questionNode(question)] : []));
    asked = question;
    return text;
  };
  const text = draw();
  if (live) answering.draw = draw;
  return h('div', { class: 'msg' }, think, body, below,
    !live && h('div', { class: 'msg-foot' },
      msg.note && h('span', null, msg.note),
      msg.note && isLast && h('button', { type: 'button', class: 'text-btn', onclick: () => retry(chat, msg) }, 'Try again'),
      text.trim() && h('button', { type: 'button', class: 'text-btn', 'aria-label': 'Copy the answer', onclick: e => copy(split(msg).answer, e.currentTarget) }, 'Copy')));
}

function renderMessages() {
  const list = shown().messages;
  $('messages').replaceChildren(...(list ? list.map((msg, i) => messageNode(current, msg, i === list.length - 1))
    : [h('p', { class: 'quiet' }, current.failed ? ['This chat could not be opened. ',
      h('button', { type: 'button', class: 'text-btn', onclick: () => openChat(current) }, 'Try again')] : [spinner(), 'Opening the chat.'])]));
}

function openChat(chat) {
  if (!chat) draft = newDraft();
  current = chat;
  $('chats').classList.remove('open');
  $('chats-toggle').setAttribute('aria-expanded', 'false');
  if (chat && !chat.messages) openMessages(chat);
  renderMessages();
  if (section() !== 'chat') { location.hash = '#chat'; route(); }
  renderChat();
  scrollDown(true);
  $('input').focus();
}

/** The buttons for "nothing is running": the recommended model, or one that is already here. */
function startOffer() {
  const all = S.models || [];
  const best = all.find(m => m.recommended) || family(S.state?.recommended);
  const here = best?.onDrive ? best : all.find(m => m.onDrive && ['fits', 'tight'].includes(fit(m)));
  const pack = best && !best.onDrive ? mainPack(best) : null;
  return { best, here, pack, job: pack && jobFor('model', pack.id) };
}
function offerButtons({ best, here, pack, job }) {
  return [
    here && button(`Start ${here.title}`, 'start-' + here.family, () => startModel(here.family), 'btn primary'),
    pack && (job ? h('a', { href: '#downloads' }, `Downloading ${best.title}`)
      : button(`Download ${best.title} (${size(best.missingGB)})`, 'get-' + pack.id,
        () => act('get-' + pack.id, 'models/download', { pack: pack.id }), here ? 'btn' : 'btn primary')),
    h('a', { class: 'quiet', href: '#models' }, 'See all models'),
  ];
}

function renderChat() {
  const what = modelState(), name = currentName(), blank = shown().messages?.length === 0;
  const offer = what === 'off' && S.models ? startOffer() : null;
  const offerData = offer && [offer.here?.family, offer.best?.title, offer.best?.missingGB, offer.pack?.id, !!offer.job];
  const loading = measuring() || S.jobs.find(j => isStart(j) && j.state === 'running');
  const doing = `${measuring() ? 'Measuring' : 'Loading'} ${name}`;
  const progress = loading?.message || '';

  $('chat-title').textContent = current ? current.title : 'New chat';
  $('chat-rename').hidden = !current?.messages;
  $('chat-delete').hidden = !current;
  $('messages').hidden = blank;
  $('messages').setAttribute('aria-busy', String(!!answering));
  $('empty').hidden = !blank || !S.state;
  $('pocket').setAttribute('class', 'pocket ' + what);

  paint($('empty-text'), [what, doing, offerData, progress, shown().tools, offline(), [...S.busy]], () => {
    if (what === 'ready') return [h('h2', null, 'What do you want to ask?'),
      h('p', null, `${name} runs on this computer. `
        + (shown().tools && !offline() ? 'Only its web searches and the pages it reads go over the internet.' : 'Your chats are not sent over the internet.'))];
    if (what === 'loading') return [h('h2', null, doing),
      h('p', null, progress || 'This can take a minute or two. You can already type your message.')];
    if (!offer) return h('h2', null, spinner(), 'Looking at this computer');
    const { best, here } = offer;
    return [h('h2', null, 'Start a model to chat'),
      h('p', null, here && here === best ? `${here.title} suits this computer best.`
        : here ? `${here.title} is ready to use.${best ? ` ${best.title} suits this computer best, but has to be downloaded first.` : ''}`
        : best ? `${best.title} suits this computer best. Download it once and it works without internet.`
        : 'Pick a model to download. After that it works without internet.'),
      h('div', { class: 'actions' }, offerButtons(offer))];
  });

  // The same offer, small, when there is a conversation on screen but no model
  paint($('chat-strip'), [blank, what, doing, offerData, progress, [...S.busy]], () => {
    if (blank || what === 'ready' || !S.state) return null;
    if (what === 'loading') return h('div', { class: 'strip' }, h('span', null, progress || doing));
    return h('div', { class: 'strip' }, h('span', null, 'No model is running.'),
      offer && h('div', { class: 'actions' }, offerButtons(offer)));
  });

  $('input').placeholder = what === 'ready' ? 'Write a message' : measuring() ? 'A model is being measured' : what === 'loading' ? 'The model is loading' : 'Write a message, then start a model';
  renderSend();
  renderExtras();
  paint($('chat-list'), [current?.id, section(), chats.map(c => [c.id, c.title])], () => chats.map(c =>
    h('li', null, h('button', {
      type: 'button', 'data-k': 'chat-' + c.id, title: c.title,
      'aria-current': c === current && section() === 'chat' && 'true', onclick: () => openChat(c),
    }, c.title))));
}
function renderSend() {
  const btn = $('send');
  btn.classList.toggle('busy', !!answering);
  btn.setAttribute('aria-label', answering ? 'Stop the answer' : 'Send');
  btn.setAttribute('aria-disabled', String(!answering && (modelState() !== 'ready' || reading() || (!$('input').value.trim() && !attached.length))));
}
/** Around the input: linked folders, files for the next message, the Tools switch. */
function renderExtras() {
  const chat = shown(), { tools = true, folders = [] } = chat, ready = !!chat.messages, picking = S.busy.has('folder');
  paint($('folders'), [current?.id, folders, tools], () => folders.length > 0 && [
    h('ul', { class: 'chips', 'aria-label': 'Linked folders' }, folders.map(path => chip(lastPart(path), path, '', 'unlink-' + path, () => {
      chat.folders = chat.folders.filter(p => p !== path);
      saveChat(chat);
      renderChat();
    }))),
    h('p', { class: 'small' }, tools ? 'The assistant can look through and read files in linked folders. It cannot change them.'
      : 'Tools are off, so the assistant cannot look in linked folders now.')]);
  paint($('attached'), attached.map(f => [f.name, fileNote(f)]), () => attached.length > 0 && h('ul', { class: 'chips', 'aria-label': 'Files for this message' },
    attached.map((f, i) => chip(f.name, fileTitle(f), fileNote(f), 'detach-' + i, () => { f.stop?.abort(); attached = attached.filter(x => x !== f); renderChat(); $('input').focus(); }))));
  const can = offline() ? 'can search the offline library' : 'can search the web and read pages';
  paint($('chat-options'), [current?.id, ready, tools, can, picking], () => ready && [
    h('button', { type: 'button', class: 'switch', role: 'switch', 'data-k': 'tools', 'aria-checked': String(tools), 'aria-describedby': 'tools-hint',
      onclick: () => { chat.tools = !chat.tools; saveChat(chat); renderChat(); } }, h('span', null, 'Tools'), h('i')),
    h('span', { class: 'hint', id: 'tools-hint' }, tools ? can : 'when on, ' + can),
    button(picking ? 'Waiting for your choice' : 'Link folder', 'folder', linkFolder, 'text-btn', { title: 'Let the assistant read the files in a folder' })]);
  $('attach').title = canSee() ? 'Attach documents, text files or pictures' : 'Attach documents or text files';
}
function grow() {
  const input = $('input');
  input.style.height = 'auto';
  input.style.height = Math.min(input.scrollHeight, 220) + 'px';
  renderSend();
}

function setupChat() {
  $('input').addEventListener('input', grow);
  $('input').addEventListener('keydown', e => {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); }
  });
  $('send').addEventListener('click', () => answering ? answering.stop.abort() : send());
  $('new-chat').addEventListener('click', () => openChat(null));
  $('chats-toggle').addEventListener('click', () => {
    const open = $('chats').classList.toggle('open');
    $('chats-toggle').setAttribute('aria-expanded', String(open));
    if (open) $('new-chat').focus();
  });
  $('chats').addEventListener('keydown', e => {
    if (e.key === 'Escape' && $('chats').classList.contains('open')) $('chats-toggle').click(), $('chats-toggle').focus();
  });
  $('chat-rename').addEventListener('click', async () => {
    const chat = current;
    const title = await ask({ title: 'Rename this chat', yes: 'Rename', value: chat.title });
    if (title) { chat.title = title; saveChat(chat); renderChat(); }
  });
  $('chat-delete').addEventListener('click', async () => {
    const chat = current;
    if (!await ask({ title: 'Delete this chat?', text: `“${chat.title}” will be gone for good.`, yes: 'Delete' })) return;
    if (answering?.chat === chat) answering.stop.abort();
    chats = chats.filter(c => c !== chat);
    unsaved.delete(chat);
    changes++;
    openChat(null);
    await saving.get(chat);  // or that save would bring it back
    try { await request(chatPath(chat.id), undefined, { method: 'DELETE' }); changes++; } catch (err) {
      if (err.status === 404) return;  // it never reached the drive
      chats = [...chats, chat].sort((a, b) => b.updated - a.updated);
      renderChat();
      notice(`“${chat.title}” could not be deleted. ${err.message}`);
    }
  });
  setupFiles();
  addEventListener('pagehide', () => { if (answering && !S.quit) request(chatPath(answering.chat.id), chatData(answering.chat), { method: 'PUT', keepalive: true }).catch(() => {}); });
  document.addEventListener('visibilitychange', () => { if (!document.hidden && !S.quit) loadChats(); });  // another tab may have changed them
}
function setupFiles() {
  const view = $('view-chat'), pick = $('file-pick');
  $('attach').addEventListener('click', () => pick.click());
  pick.addEventListener('change', () => { attach([...pick.files]); pick.value = ''; });
  $('input').addEventListener('paste', e => {
    const files = [...e.clipboardData.files], types = e.clipboardData.types;
    // Text copied from a document often brings a picture of itself; the text is what was meant
    if (!files.length || (types.includes('text/plain') && types.includes('text/html'))) return;
    e.preventDefault();
    attach(files);
  });
  const dropping = yes => { $('drop').hidden = !yes; };
  const hasFiles = e => e.dataTransfer?.types.includes('Files');
  // Also outside the chat, or the browser would leave this page to show the file
  addEventListener('dragover', e => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    const over = view.contains(e.target);
    e.dataTransfer.dropEffect = over ? 'copy' : 'none';
    dropping(over);
  });
  addEventListener('dragleave', e => { if (!e.relatedTarget) dropping(false); });
  addEventListener('drop', e => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    dropping(false);
    if (!view.contains(e.target)) return;
    const items = [...e.dataTransfer.items].filter(i => i.kind === 'file');
    const files = items.filter(i => !i.webkitGetAsEntry?.()?.isDirectory).map(i => i.getAsFile()).filter(Boolean);
    if (files.length) attach(files);
    if (files.length < items.length) notice('A folder cannot be attached. Use Link folder to let the assistant read it.', 'folder');
  });
}

// --------------------------------------------------------------- markdown
// Builds elements directly, so nothing a model writes can become HTML or code on this page.

const FENCE = /^(\s*)(`{3,}|~{3,})\s*([^\s`]*)[^`]*$/;
const HEAD = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/;
const RULE = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/;
const QUOTE = /^\s{0,3}>\s?/;
const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$/;
const TABLE = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;
const isTable = (lines, i) => lines[i].includes('|') && i + 1 < lines.length && lines[i + 1].includes('|') && TABLE.test(lines[i + 1]);
const isBlock = (lines, i) => [FENCE, HEAD, RULE, QUOTE, ITEM].some(re => re.test(lines[i])) || isTable(lines, i);
const indentOf = line => line.length - line.trimStart().length;
const outdent = (line, n) => line.slice(Math.min(n, indentOf(line)));

function markdown(text) {
  const out = document.createDocumentFragment();
  blocks(text.replace(/\r\n?/g, '\n').replace(/\t/g, '    ').split('\n'), out);
  return out;
}

function blocks(lines, out) {
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    let m;
    if (!line.trim()) { i++; continue; }
    if ((m = FENCE.exec(line))) {
      const close = new RegExp(`^\\s*${m[2][0]}{${m[2].length},}\\s*$`), code = [];
      for (i++; i < lines.length && !close.test(lines[i]); i++) code.push(outdent(lines[i], m[1].length));
      i++;
      out.append(codeBlock(code.join('\n'), m[3]));
    } else if ((m = HEAD.exec(line))) {
      out.append(inline(m[2], h('h' + Math.min(6, m[1].length + 2))));
      i++;
    } else if (RULE.test(line)) {
      out.append(h('hr'));
      i++;
    } else if (QUOTE.test(line)) {
      const inner = [];
      for (; i < lines.length && QUOTE.test(lines[i]); i++) inner.push(lines[i].replace(QUOTE, ''));
      const quote = h('blockquote');
      blocks(inner, quote);
      out.append(quote);
    } else if (ITEM.test(line)) {
      i = list(lines, i, out);
    } else if (isTable(lines, i)) {
      const head = cells(lines[i]), body = [];
      for (i += 2; i < lines.length && lines[i].includes('|'); i++) body.push(cells(lines[i]));
      const row = (values, tag) => h('tr', null, head.map((_, c) => inline(values[c] || '', h(tag))));
      out.append(h('div', { class: 'table', tabindex: '0' }, h('table', null,
        h('thead', null, row(head, 'th')), h('tbody', null, body.map(r => row(r, 'td'))))));
    } else {
      const text = [];
      do text.push(lines[i++].trim()); while (i < lines.length && lines[i].trim() && !isBlock(lines, i));
      out.append(inline(text.join('\n'), h('p')));
    }
  }
}

function list(lines, i, out) {
  const first = ITEM.exec(lines[i]), base = first[1].length, ordered = /\d/.test(first[2]);
  const el = h(ordered ? 'ol' : 'ul', ordered ? { start: parseInt(first[2], 10) } : null);
  while (i < lines.length) {
    const m = ITEM.exec(lines[i]);
    if (!m || m[1].length > base + 1 || /\d/.test(m[2]) !== ordered) break;
    const indent = m[1].length + m[2].length + 1, inner = [m[3]];
    i++;
    while (i < lines.length) {
      if (!lines[i].trim()) {
        let next = i;
        while (next < lines.length && !lines[next].trim()) next++;
        if (next < lines.length && indentOf(lines[next]) > base + 1) {
          for (; i < next; i++) inner.push('');
          continue;
        }
        if (next < lines.length && ITEM.test(lines[next])) i = next;
        break;
      }
      if (indentOf(lines[i]) <= base + 1 && isBlock(lines, i)) break;
      inner.push(outdent(lines[i], indent));
      i++;
    }
    const li = h('li');
    blocks(inner, li);
    if (li.firstChild?.nodeName === 'P') li.firstChild.replaceWith(...li.firstChild.childNodes);
    el.append(li);
  }
  out.append(el);
  return i;
}

function cells(line) {
  return line.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/).map(c => c.trim().replace(/\\\|/g, '|'));
}

function codeBlock(code, lang) {
  const btn = h('button', { type: 'button', class: 'text-btn', 'aria-label': 'Copy the code', onclick: () => copy(code, btn) }, 'Copy');
  return h('div', { class: 'code' },
    h('div', { class: 'code-head' }, h('span', null, lang || ''), btn),
    h('pre', { tabindex: '0' }, h('code', null, code)));
}

const INLINE = new RegExp([
  /\\([\\`*_{}[\]()#+\-.!~|>])/,                                    // 1 escaped sign
  /(`+)(.+?)\2(?!`)/,                                               // 2,3 code
  /!?\[([^\]\n]*)\]\(<?([^\s)>]+)>?(?:\s+"[^"\n]*")?\)/,            // 4,5 link or picture
  /\*\*(\*[^\s*][^*]*\*|[^\s*](?:.*?\S)?)\*\*(?!\*)/,                  // 6 bold, or bold and italic
  /\*([^\s*](?:.*?[^\s*])?)\*(?!\*)/,                               // 7 italic
  /\b_([^\s_](?:.*?[^\s_])?)_\b/,                                   // 8 italic
  /~~(\S(?:.*?\S)?)~~/,                                             // 9 struck out
  /(https?:\/\/[^\s<>"`]*[^\s<>"`.,;:!?'()*\]])/,                   // 10 bare address
].map(re => re.source).join('|'), 'g');

function inline(text, el, inLink) {
  let at = 0;
  for (const m of text.matchAll(INLINE)) {
    if (m.index > at) el.append(text.slice(at, m.index));
    at = m.index + m[0].length;
    if (m[1]) el.append(m[1]);
    else if (m[3]) el.append(h('code', null, m[3].length > 2 ? m[3].replace(/^ (.*) $/, '$1') : m[3]));
    else if (m[5]) {
      // Pictures become links: this page never fetches anything from the internet by itself
      if (!inLink && /^(https?:\/\/|mailto:)/i.test(m[5])) el.append(inline(m[4] || m[5], link(m[5]), true));
      else inline(m[4], el, inLink);
    }
    else if (m[6]) el.append(inline(m[6], h('strong'), inLink));
    else if (m[7] || m[8]) el.append(inline(m[7] || m[8], h('em'), inLink));
    else if (m[9]) el.append(inline(m[9], h('s'), inLink));
    else if (m[10]) el.append(inLink ? m[10] : h('a', { ...LINK, href: m[10] }, m[10]));
  }
  if (at < text.length) el.append(text.slice(at));
  return el;
}
const LINK = { target: '_blank', rel: 'noopener noreferrer' };
const link = href => h('a', { ...LINK, href });

// ------------------------------------------------------------------ pages

const SECTIONS = ['chat', 'models', 'agents', 'library', 'downloads', 'activity', 'settings'];
function section() {
  const name = location.hash.slice(1).split('/')[0];
  return SECTIONS.includes(name) ? name : 'chat';
}
const guideName = () => section() === 'settings' ? decodeURIComponent(location.hash.split('/').slice(1).join('/')) : '';

const progressText = job => percent(job) === null ? 'Downloading' : `Downloading ${percent(job)}%`;
const loadingList = () => h('p', { class: 'lead' }, spinner(), 'Loading the list.');
const loadingPage = title => [h('h1', null, title), loadingList()];

/** Download, progress or remove for one thing that lives on the drive. */
function driveButtons({ kind, id, name, label, here, missing, canRemove = true, removeText }) {
  const job = jobFor(kind, id), path = kind === 'model' ? 'models' : 'libraries';
  const body = kind === 'model' ? { pack: id } : { id };
  if (job) return h('a', { class: 'small', href: '#downloads', 'data-k': 'job-' + id }, progressText(job));
  if (!here) return button(label || 'Download', 'get-' + id, () => act('get-' + id, path + '/download', body),
    'btn', { 'aria-label': `Download ${name}, ${size(missing)}` });
  return canRemove && button('Remove', 'rm-' + id, async () => {
    if (await ask({ title: `Remove ${name}?`, text: removeText, yes: 'Remove' })) act('rm-' + id, path + '/remove', body);
  }, 'text-btn', { doing: 'Removing', 'aria-label': `Remove ${name}` });
}

/** The context of a model, and what measuring it is doing or has found. */
function contextLine(m) {
  const fixed = m.ctxMeasured > 0 && m.ctxMeasured !== m.ctx;
  return h('div', { class: 'small context' },
    m.ctx > 0 && h('span', { title: 'How much text the model keeps in mind' }, `${contextSize(m.ctx)} context`
      + (fixed ? `, ${contextSize(m.ctxMeasured)} measured here` : m.ctxMeasured > 0 ? ', measured here' : '')),
    m.canMeasure && m.onDrive && fit(m) !== 'big' && button(m.ctxMeasured > 0 ? 'Measure again' : 'Measure', 'measure-' + m.family, () => measure(m),
      'text-btn', { off: !!measuring(), 'aria-label': `Measure the context of ${m.title}` }));
}
function measureLine(job, m) {
  if (!job) return null;
  const text = job.message || (job.state === 'running' ? 'Starting' : job.state === 'done' ? 'Measuring is done.' : 'this did not work.');
  return h('div', { class: 'measured' },
    h('p', { class: 'small' }, job.state === 'failed' ? `Measuring did not finish: ${text}` : text),
    job.state !== 'running' && button('Dismiss', 'dismiss-' + job.id, () => dismiss(job), 'text-btn', { 'aria-label': `Dismiss the result for ${m.title}` }));
}

function modelRow(m) {
  const measured = measureJob(m.family), now = measuring();
  const live = now ? '' : running()?.family === m.family && !S.starting ? running().state : S.starting?.family === m.family ? 'loading' : '';
  const main = mainPack(m), many = (m.packs || []).length > 1;
  const pace = m.speedHere || m.speedM4;
  const memory = { fits: 'fits', tight: 'tight fit', big: 'too big' }[fit(m)] || '';
  const partly = !m.onDrive && main && m.missingGB < main.sizeGB;
  const freed = p => `This frees ${size(p.sizeGB)}. You can download it again later.`;
  return h('li', { class: 'row model' },
    h('div', { class: 'about' },
      h('div', { class: 'row-title' }, m.title, m.recommended && h('span', { class: 'tag' }, 'Best for this computer')),
      h('p', null, m.blurb),
      h('p', { class: 'small' }, `Runs as ${m.runsAs} on ${engineName(m.engine)}`),
      contextLine(m)),
    h('div', { class: 'fact' }, size(m.memGB), h('small', null, 'memory' + (memory ? `, ${memory}` : ''))),
    h('div', { class: 'fact', title: pace ? `${Math.round(pace)} tokens a second. A token is about three quarters of a word.` : null },
      pace ? `${Math.round(pace * 0.75)} words/s` : 'Not measured',
      pace && h('small', null, m.speedHere ? 'measured here' : 'on a Mac M4')),
    h('div', { class: 'end' },
      now?.target === m.family ? [h('span', { class: 'dot wait', 'aria-hidden': 'true' }), h('span', null, 'Measuring')]
      : live ? [h('span', { class: 'dot ' + (live === 'ready' ? 'on' : 'wait'), 'aria-hidden': 'true' }),
        h('span', null, live === 'ready' ? 'Running' : 'Loading'),
        button('Stop', 'stop', stopModel, 'btn', { doing: 'Stopping', 'aria-label': `Stop ${m.title}` })]
      : [m.onDrive && button('Start', 'start-' + m.family, () => startModel(m.family), 'btn primary', { off: !!now, 'aria-label': `Start ${m.title}` }),
        main && driveButtons({ kind: 'model', id: main.id, name: m.title, label: `Download ${size(m.missingGB)}`,
          here: m.onDrive, missing: m.missingGB, canRemove: !many && !now, removeText: freed(main) })],
      !live && m.onDrive && h('span', { class: 'small' }, `${size(main?.sizeGB)} on the drive`),
      partly && h('span', { class: 'small' }, 'Part of it is on the drive')),
    workLine(workFor('start', m.family)),
    measureLine(measured, m),
    many && h('details', {
      class: 'versions', open: S.open.has(m.family),
      ontoggle: e => S.open[e.currentTarget.open ? 'add' : 'delete'](m.family),
    }, h('summary', { 'data-k': 'versions-' + m.family }, `${m.packs.length} versions`), m.packs.map(p =>
      h('div', { class: 'version' },
        h('span', null, `${p.id} for ${(p.engines || []).map(engineName).join(' and ')}. `,
          h('span', { class: 'quiet' }, p.onDrive ? `${size(p.sizeGB)}, on the drive` : `${size(p.missingGB)} to download`)),
        h('div', { class: 'end' },
          p.onDrive && !live && (p.engines || []).filter(e => (S.engines || []).find(x => x.id === e)?.supported !== false).map(e =>
            button(`Start on ${engineName(e)}`, 'start-' + m.family + e, () => startModel(m.family, e), 'text-btn', { off: !!now })),
          driveButtons({ kind: 'model', id: p.id, name: p.id, here: p.onDrive, missing: p.missingGB,
            canRemove: !now && !(live && m.runsAs === p.id), removeText: freed(p) }))))));
}

function modelsPage() {
  if (!S.models) return loadingPage('Models');
  const engines = S.engines || [];
  const chosen = S.picked || engines.find(e => e.chosen)?.id || S.state?.engine?.pref || 'auto';
  const choices = engines.some(e => e.id === 'auto') ? engines
    : [{ id: 'auto', title: 'Automatic', supported: true, note: 'Uses the fastest one that works on this computer.' }, ...engines];
  return [
    h('h1', null, 'Models'),
    h('p', { class: 'lead' }, `Each model has its own strengths. One runs at a time${budget() ? `, and this computer has about ${size(budget())} of memory for it` : ''}.`),
    S.models.some(m => m.canMeasure) && h('p', { class: 'lead' }, 'Context is how much text a model keeps in mind. Measure starts the model twice to find the largest context this computer can give it; any running model is stopped.'),
    h('ul', { class: 'rows' }, S.models.map(modelRow)),
    h('h2', { id: 'engines' }, 'Engine'),
    h('p', { class: 'lead' }, 'The engine is the program that runs the model. A change counts from the next time you start a model.'),
    h('fieldset', { class: 'rows', 'aria-labelledby': 'engines' }, choices.map(e =>
      h('label', { class: 'choice' + (e.supported === false ? ' off' : '') },
        (() => {
          const input = h('input', { type: 'radio', name: 'engine', value: e.id, 'data-k': 'engine-' + e.id,
            disabled: e.supported === false, onchange: async () => {
              S.picked = e.id;
              await act('engine', 'engine', { pref: e.id });
              S.picked = null;
              render(true);
            } });
          input.checked = e.id === chosen;
          return input;
        })(),
        h('span', null, h('span', { class: 'row-title' }, e.title || engineName(e.id)),
          e.running && h('span', { class: 'tag' }, '  Running now'),
          e.note && [h('br'), h('span', { class: 'small' }, e.note)])))),
  ];
}

const AGENTS = [
  ['claude', 'Claude Code', 'Writes and changes code, works with files and runs commands.', 'Opens a terminal window'],
  ['pi', 'Pi', 'A small, quick helper for code and files.', 'Opens a terminal window'],
  ['hermes-chat', 'Hermes chat', 'An assistant that can use tools, in a chat page of its own.', 'Opens a browser tab'],
  ['hermes', 'Hermes terminal', 'The same assistant, as a text screen.', 'Opens a terminal window'],
];
function agentsPage() {
  const off = modelState() === 'off';
  return [
    h('h1', null, 'Agents'),
    h('p', { class: 'lead' }, 'Agents do things for you: they read files, run commands and look things up. They use the model that is running here and open outside this page. '
      + (offline() ? 'Offline mode is on, so they look things up in your library.' : 'They can search the web.')),
    off && h('p', { class: 'lead' }, 'No model is running. ', h('a', { href: '#chat' }, 'Start one'), ' first.'),
    h('div', { class: 'rows' }, AGENTS.map(([id, name, what, where]) => {
      const job = workFor('agent', id), asked = S.busy.has('agent-' + id);
      return button([
        h('span', null, h('strong', null, name), h('span', null, what), h('br'),
          h('span', { class: 'small' }, where
            + (id.startsWith('hermes') && S.state?.hermes && !S.state.hermes.installed ? '. Not installed yet: the first time, it is downloaded from its maker.' : '')),
          job && [h('br'), workLine(job)]),
        h('span', { class: 'open' }, asked && !job && spinner(), asked || job ? 'Opening' : 'Open'),
      ], 'agent-' + id, () => act('agent-' + id, 'agents/open', { agent: id }), job && !asked ? 'agent busy' : 'agent', { off: !!job });
    })),
  ];
}

function libraryPage() {
  if (!S.libraries) return loadingPage('Library');
  const here = S.libraries.filter(l => l.onDrive), lib = S.state?.library || {};
  const up = lib.port && !['off', 'stopped', ''].includes(lib.state || '');
  const sorted = [...here, ...S.libraries.filter(l => !l.onDrive)];
  return [
    h('h1', null, 'Library'),
    h('p', { class: 'lead' }, 'Whole websites, such as Wikipedia, saved so you can use them without internet. In offline mode the agents look things up here instead of on the web.'),
    h('div', { class: 'actions' },
      button(offline() ? 'Turn off offline mode' : 'Turn on offline mode', 'mode', setMode),
      up && h('a', { ...LINK, href: `http://127.0.0.1:${Number(lib.port)}/` }, 'Read the library in a new tab')),
    workLine(workFor('service', 'library')),
    h('h2', null, `${here.length} of ${S.libraries.length} on the drive`),
    h('ul', { class: 'rows' }, sorted.map(l => h('li', { class: 'line' },
      h('span', null, l.name),
      h('span', { class: 'fact' }, size(l.sizeGB)),
      h('div', { class: 'end' }, driveButtons({ kind: 'library', id: l.id, name: l.name, here: l.onDrive, missing: l.sizeGB,
        removeText: `This frees ${size(l.sizeGB)}. You can download it again later.` }))))),
  ];
}

function downloadsPage() {
  const active = activeJobs(), past = S.jobs.filter(j => j.state !== 'running' && isDownload(j));
  return [
    h('h1', null, 'Downloads'),
    !active.length && h('p', { class: 'lead' }, 'Nothing is downloading. Get more under ',
      h('a', { href: '#models' }, 'Models'), ' or ', h('a', { href: '#library' }, 'Library'), '.'),
    active.length > 0 && h('ul', { class: 'rows' }, active.map(j => {
      const pace = speed(j), known = j.totalBytes > 0;
      const facts = [known && `${size(j.doneBytes / 1e9)} of ${size(j.totalBytes / 1e9)}`,
        pace > 0 && `${size(pace / 1e9)} a second`, pace > 0 && known && left((j.totalBytes - j.doneBytes) / pace)].filter(Boolean);
      return h('li', { class: 'row' },
        h('div', { class: 'job-top' }, h('span', { class: 'row-title' }, j.label),
          button('Cancel', 'cancel-' + j.id, () => cancelJob(j), 'btn', { doing: 'Cancelling', 'aria-label': `Cancel ${j.label}` })),
        progressBar(j),
        h('p', { class: 'small fact' }, facts.join(', ')),
        j.message && h('p', { class: 'small' }, j.message));
    })),
    past.length > 0 && [h('h2', null, 'Earlier'), h('ul', { class: 'rows' }, past.map(j =>
      h('li', { class: 'row' }, h('p', null, j.label), h('p', { class: 'small' },
        j.state === 'done' ? 'Finished' : cancelled.has(j.id) ? 'Cancelled' : `Did not finish. ${j.message || ''}`))))],
  ];
}

const guideId = g => typeof g === 'string' ? g : g.name;
const guideTitle = g => {
  if (g.title) return g.title;
  return guideId(g).replace(/\.md$/i, '').replace(/[-_]+/g, ' ');
};
async function loadSoftware() {
  try { S.software = await get('software') || []; } catch (err) { showError(err); }
  render();
}
async function loadSites() {
  try { S.sites = (await get('allowed-sites')).sites || []; } catch (err) { showError(err); }
  render();
}
async function loadGuides() {
  try { S.guides = await get('guides') || []; } catch (err) { showError(err); }
  render();
}
async function loadGuide(name) {
  S.guide = { name, text: null };
  try {
    const text = await (await request('guides/' + encodeURIComponent(name))).text();
    if (S.guide.name === name) S.guide = { name, text };
  } catch (err) {
    if (S.guide.name === name) S.guide = { name, text: '', failed: true };
    showError(err);
  }
  render();
}
function guidePage() {
  return [
    h('p', null, h('a', { href: '#settings' }, 'Back to settings')),
    S.guide?.failed ? h('p', { class: 'lead' }, 'This guide could not be opened.')
      : S.guide?.text == null ? h('p', { class: 'lead' }, spinner(), 'Opening the guide.')
      : h('article', { class: 'prose' }, markdown(S.guide.text)),
  ];
}

function contextChoices() {
  const now = S.pickedContext ?? S.state.ctxSetting ?? 0, sizes = [0, 16384, 32768, 65536, 131072];
  if (!sizes.includes(now)) sizes.push(now);  // set from the command line
  return h('fieldset', { class: 'rows', 'aria-labelledby': 'context' }, sizes.map(n => {
    const input = h('input', { type: 'radio', name: 'context', value: String(n), 'data-k': 'context-' + n, onchange: async () => {
      S.pickedContext = n;
      await act('context', 'context', { value: n ? String(n) : 'auto' });
      S.pickedContext = null;
      render(true);
    } });
    input.checked = n === now;
    return h('label', { class: 'choice' }, input, h('span', null,
      h('span', { class: 'row-title' }, n ? contextSize(n) : 'Automatic'), !n && h('span', { class: 'tag' }, '  Recommended'),
      !n && [h('br'), h('span', { class: 'small' }, 'The size measured on this computer, or else one that suits the model.')]));
  }));
}

function programList() {
  if (!S.software) return loadingList();
  return h('ul', { class: 'rows' }, S.software.map(p => h('li', { class: 'program' },
    h('span', null, p.title),
    h('span', { class: 'small' }, p.installed ? 'Installed' : p.onDrive ? 'On the drive, not installed yet'
      : `Downloads on first use${p.sizeMB ? ` (${size(p.sizeMB / 1000)})` : ''}`),
    p.id === 'hermes' && p.installed && button('Remove', 'rm-hermes', async () => {
      if (await ask({ title: 'Remove Hermes?', yes: 'Remove',
        text: 'This deletes Hermes from this computer, with everything it keeps in its folder. It is downloaded again the next time you open it.',
      })) act('rm-hermes', 'hermes/remove');
    }, 'text-btn', { doing: 'Removing', 'aria-label': 'Remove Hermes' }))));
}

function siteList() {
  if (!S.sites) return loadingList();
  if (!S.sites.length) return h('p', { class: 'lead' }, 'None yet. You are asked when the model wants to open an address it was not given.');
  return h('ul', { class: 'rows' }, S.sites.map(host => h('li', { class: 'program' }, h('span', { dir: 'ltr' }, host),
    button('Remove', 'rm-site-' + host, async () => {
      await act('rm-site-' + host, 'allowed-sites/remove', { host });
      loadSites();
    }, 'text-btn', { doing: 'Removing', 'aria-label': `Remove ${host}` }))));
}

function settingsPage() {
  const s = S.state, pc = s.machine || {};
  const custom = s.dataDir !== s.kitDir;
  return [
    h('h1', null, 'Settings'),
    h('h2', null, 'Where downloads go'),
    h('p', { class: 'lead' }, 'Models and libraries are large. Choose a place with enough room. Files you already have stay where they are.'),
    h('p', { class: 'path' }, s.dataDir),
    h('p', { class: 'small' }, `${size(s.freeGB)} free`),
    h('div', { class: 'actions' },
      button(S.busy.has('pick') ? 'Waiting for your choice' : 'Choose folder', 'pick', () => act('pick', 'location/pick')),
      custom && button('Use the kit’s drive', 'default', () => act('default', 'location', { path: 'default' }), 'btn', { doing: 'Changing' })),
    h('h2', { id: 'context' }, 'Context size'),
    h('p', { class: 'lead' }, 'How much text a model keeps in mind. A fixed size applies to every model the next time it starts; bigger needs more memory.'),
    contextChoices(),
    h('h2', null, 'Sites the chat may always open'),
    siteList(),
    h('h2', null, 'Programs'),
    h('p', { class: 'lead' }, 'Pocketmind gets these from their makers. They install by themselves the first time you use them.'),
    programList(),
    h('h2', null, 'This computer'),
    h('p', { class: 'lead' }, [pc.chip, pc.ramGB && `${size(pc.ramGB)} memory`, pc.gpu && pc.gpu !== pc.chip && `${pc.gpu}${pc.vramGB ? ` with ${size(pc.vramGB)}` : ''}`, pc.os].filter(Boolean).join(', ')),
    h('p', { class: 'small' }, `Pocketmind ${s.version || ''}`),
    h('h2', null, 'Guides'),
    !S.guides ? loadingList() : h('ul', { class: 'rows' }, S.guides.map(g => h('li', null,
      h('a', { class: 'guide-link', 'data-k': 'guide-' + guideId(g), href: '#settings/' + encodeURIComponent(guideId(g)) }, guideTitle(g))))),
    h('h2', null, 'Quit'),
    h('p', { class: 'lead' }, 'Pocketmind keeps running when you close this page. Quit ends it.'),
    h('div', { class: 'actions' }, button('Quit Pocketmind', 'quit-open', askQuit)),
  ];
}

// What each page depends on; it is redrawn only when that changes.
const PAGES = {
  models: [modelsPage, () => [S.models, S.engines, S.state?.model, S.state?.engine, budget(), S.starting, jobMarks(), workMarks(), S.jobs.filter(isMeasure)]],
  agents: [agentsPage, () => [modelState(), S.state?.mode, S.state?.hermes, workMarks()]],
  library: [libraryPage, () => [S.libraries, S.state?.mode, S.state?.library, jobMarks(), workMarks()]],
  downloads: [downloadsPage, () => [S.jobs, S.jobs.map(speed)]],
  activity: [activityPage, statsShape],
  settings: [settingsPage, () => [S.state?.dataDir, size(S.state?.freeGB), S.state?.machine, S.guides, S.state?.ctxSetting, S.pickedContext, S.sites, S.software]],
};
const jobMarks = () => S.jobs.filter(j => j.state === 'running').map(j => [j.id, j.target, percent(j)]);
const workMarks = () => workJobs().map(j => [j.id, j.message]);

function render(force) {
  const name = section(), page = $('view-page');
  renderTop();
  renderWork();
  renderChat();
  renderRoom();
  if (name === 'chat') { renderStats(); return; }
  if (force === true) page.painted = null;
  const [build, data] = guideName() ? [guidePage, () => S.guide] : PAGES[name];
  if (!S.state) paint(page, 'wait', () => loadingPage(name[0].toUpperCase() + name.slice(1)));
  else paint(page, [name, guideName(), data(), [...S.busy]], build);
  renderStats();
}

function route() {
  const name = section();
  held = false;
  $('view-chat').hidden = name !== 'chat';
  $('view-page').hidden = name === 'chat';
  $('chats').classList.remove('open');
  $('chats-toggle').setAttribute('aria-expanded', 'false');
  for (const a of $('nav').children) {
    if (a.hash === '#' + name) { a.setAttribute('aria-current', 'page'); a.scrollIntoView({ block: 'nearest', inline: 'nearest' }); }
    else a.removeAttribute('aria-current');
  }
  document.title = name === 'chat' ? 'Pocketmind' : `${name[0].toUpperCase() + name.slice(1)} – Pocketmind`;
  if (name === 'settings' && !S.guides) loadGuides();
  if (name === 'settings') loadSites();  // a chat may have added one
  if (name === 'settings' && S.software) loadSoftware();  // an agent in its own window may have installed something
  if (guideName() && (S.guide?.name !== guideName() || S.guide.failed)) loadGuide(guideName());
  render();
  if (name === 'chat') scrollDown(true);
  else $('view-page').scrollTop = 0;
  // A link that was just used may be gone; keep keyboard users in the content
  if (document.activeElement === document.body) $('main').focus({ preventScroll: true });
}

// ------------------------------------------------------------------ start

document.querySelector('.skip').addEventListener('click', e => { e.preventDefault(); $('main').focus(); });
addEventListener('hashchange', route);
setupChat();
setupQuit();
loadChats().then(moveOldChats);
renderMessages();
route();
grow();
poll();
if (matchMedia('(min-width: 821px)').matches && section() === 'chat') $('input').focus();
