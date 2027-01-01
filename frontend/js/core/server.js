'use strict';
// Talking to the program, and hearing from it.

let tt;

const toast = (t, err) => {
  const e = $('#toast');
  e.textContent = t;
  e.className = err ? 'err' : '';
  const d = $('#dlg');
  (d.open ? fullPart() || d : document.body).append(e);
  clearTimeout(tt);
  tt = setTimeout(
    () => {
      e.textContent = '';
    },
    err ? 9000 : 4000,
  );
};

async function get(u) {
  const r = await fetch(u),
    j = await r.json();
  if (!r.ok) throw Error(j.error);
  return j;
}

// where the changes of a review or task come from: all files, or one of them whole
const diffUrl = (name, repo, path) =>
  '/api/diff?review=' + encodeURIComponent(name) + (repo ? `&repo=${encodeURIComponent(repo)}&path=${encodeURIComponent(path)}` : '');

async function post(action, body = {}) {
  const r = await fetch('/api/' + action, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const j = await r.json();
  if (!r.ok && isNeed(j.error)) {
    if (await need(j.error)) return post(action, body);
    throw Error(''); // you closed the popup, so there is nothing to tell
  }
  if (!r.ok) throw Error(j.error);
  return j;
}

const act = async (action, body, ok) => {
  try {
    await flush();
    const r = await post(action, body);
    if (ok) toast(ok);
    return r ?? true;
  } catch (e) {
    toast(UPPER(e.message), true);
  }
};

const onW = (action, more, ok) => act(action, { review: W().name, ...more }, ok);

// text is saved shortly after you stop typing; the view does not refresh until then
let waiting = new Map();

let saveT;

const later = (key, f) => {
  waiting.set(key, f);
  clearTimeout(saveT);
  saveT = setTimeout(flush, 600);
};

async function flush() {
  clearTimeout(saveT);
  const l = [...waiting.values()];
  waiting.clear();
  for (const f of l)
    try {
      await f();
    } catch (e) {
      toast(e.message, true);
    }
}

let last = '';

let busy = false;

let again = false;

async function refresh() {
  if (busy) {
    again = true;
    return;
  }
  busy = true;
  try {
    if (waiting.size) await flush();
    const s = await get('/api/state'),
      t = JSON.stringify(s);
    if (!waiting.size && t != last) {
      last = t;
      S = s;
      R = s.repos.map(x => x.name);
      look();
      draw();
      notices();
      upShow();
    }
    if (U.draft && S.draft && !S.drafting) {
      U.draft = false;
      if (U.page == 'skills' && !$('#dlg').open) A.skdraft();
    }
  } catch (e) {
    toast(e.message, true);
  }
  busy = false;
  if (again) {
    again = false;
    refresh();
  }
}

// the place a notification is about: a tab, claude for its terminal, or f: and a finding
function goTo(name, tab = '') {
  const task = S?.tasks.some(x => x.name == name),
    term = tab == 'claude',
    d = $('#dlg');
  if (!task && !S?.reviews.some(x => x.name == name)) return;
  if (d.open && ![...d.querySelectorAll('input:not([type=checkbox],[type=radio]),textarea')].some(x => x.value)) A.close(); // never what you are writing
  if (term) U.term = 'claude';
  if (task) {
    U.page = 'dev';
    A.dw(name);
    if (tab) mem(name).tab = term ? 'terminal' : tab;
  } else {
    U.page = 'work';
    U.w = name;
    U.full = false;
    if (tab.startsWith('f:')) U.f = tab.slice(2);
    if (tab) U.tab = term ? 'terminal' : tab.startsWith('f:') ? 'findings' : tab;
  }
  draw();
  $('main')?.scrollTo(0, 0);
}

let rt;

function listen() {
  const es = new EventSource('/api/events');
  es.onopen = refresh;
  es.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.type == 'toast') toast(d.text);
    if (d.type == 'error') toast(UPPER(d.text), true);
    if (d.type == 'checked') saidNow(+d.text);
    if (d.type == 'oldext') oldExt();
    if (d.type == 'quit') askQuit();
    if (d.type == 'noext') noExt(d.text == 'one');
    if (d.type == 'task') {
      mem(d.text).tab = '';
      ready('dev', d.text);
    }
    if (d.type == 'notmade' && U.page != d.text) toast(`It could not be made. See ${d.text == 'work' ? 'Reviews' : 'Development'}`, true);
    if (d.type == 'goto') {
      const [n, t] = d.text.split(' ');
      refresh().then(() => goTo(n, t));
    }
    if (d.type == 'needs') {
      // the new task is there, but Claude could not start
      const [code, n] = d.text.split(' ');
      refresh().then(async () => {
        if (!(await need(code)) || !S.tasks.some(x => x.name == n)) return;
        goTo(n, 'plan');
        A.dplan();
      });
    }
    if (d.type == 'messages') {
      const x = JSON.parse(d.text);
      Object.assign(mem(x.review).msgs, x.messages);
      toast('Claude wrote the commit message');
      draw();
    }
    if (d.type == 'updated' && !isRun())
      toast(d.text ? `WorkLens ${d.text} is installed. Restart to use it.` : 'The update did not work. Click Update to see why', !d.text);
    if (d.type == 'replies') toast('Claude wrote the replies. See them in the PR comments tab');
    if (d.type == 'skill') {
      toast(`Claude wrote the skill ${d.text}. Check it on the Skills page`);
      U.draft = true;
    }
    if (d.type == 'created') ready('work', d.text);
    clearTimeout(rt);
    rt = setTimeout(refresh, 80);
  };
}
