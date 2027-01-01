'use strict';
// What every page uses. The server owns the data (S); U is only what this view
// remembers, D the same for each task.

// WorkLens interface. The server owns the data (S); U is only what this view remembers.
const $ = s => document.querySelector(s);

const CORE = ['community', 'enterprise', 'upgrade'];

let S = null;

let R = CORE; // R: every repository, also the ones added in Settings

const U = {
  page: 'work',
  set: 'connect',
  sq: '',
  eye: false, // comments are shown as on GitHub
  lines: {}, // the code above such a comment
  ask: {}, // what you are writing about a finding
  show: { kind: 'image', skill: '' },
  w: '',
  tab: 'findings',
  f: '',
  c: '',
  q: '',
  term: 'community',
  full: false,
  two: false,
  dr: '',
  diff: {},
  log: '',
  dbs: null,
};

// D is what this page remembers for a task: chosen tab and file, and text you are still writing.
const D = {};

const mem = n => (D[n] ??= { tab: '', file: '', line: null, asks: {}, msgs: {}, to: {}, own: {}, diff: null, note: '' });

// what the buttons do: data-a on a button is the name here. Every file adds its own
const A = {};

const B = (a, t, v = '', c = '', x = '') => `<button data-a="${a}" data-v="${E(v)}" class="${c}" ${x}>${t.includes('<svg') ? '' : bi(a, v, t)}${t}</button>`;

const Bi = (a, t, v = '', c = '', d = '', x = '') => B(a, (d ? ic(d) : '') + t, v, c, x);

const cur = b => `aria-current="${!!b}"`;

const plural = (n, w) => `${n} ${w}${n == 1 ? '' : 's'}`;

const UPPER = s => s.slice(0, 1).toUpperCase() + s.slice(1);

const time = t => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

const size = n => (n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : n >= 1e6 ? Math.round(n / 1e6) + ' MB' : n > 0 ? 'less than 1 MB' : 'nothing');

const shorten = t => {
  const s = t.split(/(?<=\.) /)[0];
  return s.length > 190 ? s.slice(0, 187) + '...' : s;
};

const first = t => {
  const l =
    t
      .trim()
      .split('\n')
      .find(l => l.trim() && !l.startsWith('```')) || t;
  return l.length > 110 ? l.slice(0, 107) + '...' : l;
};

const code = (l, base = '') => `<div class="diff">${l.map(x => `<div class="${x.k}"><i>${x.n || x.o || base}</i>${E(x.t)}</div>`).join('')}</div>`;

const dot = t => `<i class="on" title="${t}"></i>`;

const isOn = server => server == 'running' || server == 'starting';

const claudeOpen = w => w.claude && w.claude != 'ended';

const none = (h, p, b = '') => `<div class="pane"><h2>${h}</h2><p class="mut" style="margin:8px 0 14px">${p}</p>${b}</div>`;

const working = t => (t ? `<div class="job" role="status"><span class="spin"></span>${E(t)}</div>` : '');

// the open review, or the open task on the Development page: they share the terminal, server and database code
const tabNow = () => (U.page == 'dev' ? Task() && devTab(Task()) : U.tab);

const setTab = v => {
  if (U.page == 'dev') mem(Task().name).tab = v;
  else U.tab = v;
};

const W = () => (U.page == 'dev' ? Task() : S.reviews.find(r => r.name == U.w) || S.reviews[0]);
