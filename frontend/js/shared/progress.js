'use strict';
// Shows that WorkLens or Claude is still busy, so that nobody presses the button again.

// a new drawing goes on where the spinner was
const spin = (c = '') => `<span class="spin ${c}" style="animation-delay:-${Date.now() % 1000}ms"></span>`;

const checkBtn = (a, busy, x = '') => (busy ? `<button class="busy" disabled>${spin()}Checking</button>` : Bi(a, 'Check now', '', '', I.rebase, x));

const TICK = '<path d="M5 12.500l4.500 4.500L19 7.500"/>',
  MARK = '<path d="M12 8v5M12 16.500v.1"/><circle cx="12" cy="12" r="9"/>';

// what the last check found, in the bottom bar for a few seconds
let said = null;

const saidNow = n => {
  said = { n, at: Date.now() };
  draw();
  setTimeout(draw, 6100);
};

const footSay = () => {
  if (S.checking) return `<span class="ft" role="status">${spin()}Checking GitHub for new code</span>`;
  if (!said || Date.now() - said.at > 6000) return '';
  return `<span class="ft ${said.n ? 'warn' : 'ok'}" role="status">${icon(said.n ? MARK : TICK)}${said.n ? `${plural(said.n, 'PR')} with new code` : 'No new code'}</span>`;
};

const ago = ms => {
  const s = Math.max(0, Math.round(ms / 1000));
  return s < 60 ? `${s} s` : s < 3600 ? `${Math.floor(s / 60)} min ${s % 60} s` : `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`;
};

setInterval(() => {
  for (const e of document.querySelectorAll('[data-ago]')) e.textContent = ago(Date.now() - e.dataset.ago);
}, 1000);

const runBusy = w => w.run?.state == 'busy';

const runWaits = w => w.run?.state == 'asks' || w.run?.state == 'login' || w.run?.state == 'paused';

// for the list on the left
const runTell = w =>
  runBusy(w)
    ? `<span class="rv">${spin('sm')}Claude is reviewing</span>`
    : w.run?.state == 'asks'
      ? '<span class="rv warn">Claude has a question</span>'
      : w.login
        ? '<span class="rv warn">Sign in to Claude</span>'
        : '';

const againBtn = w => (runBusy(w) ? `<button class="busy" disabled>${spin()}Reviewing</button>` : runWaits(w) ? '' : runBtn('review', 'Run review again'));

// one line in Findings, from Run review until you have seen the result
const runLine = w => {
  const x = w.run,
    line = (c, i, t, more) => `<p class="rn ${c}" role="status">${i}<b>${t}</b>${more}</p>`,
    link = (a, t) => `<button class="lk" data-a="${a}">${t}</button>`;
  if (!x) return '';
  if (x.state == 'busy')
    return line(
      '',
      spin(),
      x.again ? 'Claude is reviewing again' : 'Claude is reviewing',
      `<span class="mut" data-ago="${x.at}">${ago(Date.now() - x.at)}</span>${link('claude', 'Show Claude')}`,
    );
  if (x.state == 'login') return line('warn', icon(MARK), 'Sign in to Claude to continue', link('claude', 'Open terminal'));
  if (x.state == 'asks') return line('warn', icon(MARK), 'Claude waits for your answer', link('claude', 'Answer it'));
  if (x.state == 'paused') return line('warn', icon(MARK), 'Claude paused, and may wait for you', link('claude', 'Show Claude'));
  if (x.state == 'stopped')
    return line('bad', icon('<path d="M7 7l10 10M17 7L7 17"/>'), 'The review stopped before it finished', link('review', 'Run it again'));
  return line('ok', icon(TICK), `Review finished, ${x.new ? plural(x.new, 'new finding') : 'nothing new found'}`, `<span class="mut">in ${ago(x.took)}</span>`);
};

// that it is finished goes away by itself, once you have looked at Findings for a moment
let seeing = '';

const seeRun = () => {
  const w = U.page == 'work' && U.tab == 'findings' && !document.hidden && W(),
    k = w && w.run?.state == 'done' ? w.name + w.run.at : '';
  if (!k || k == seeing) return;
  seeing = k;
  setTimeout(() => {
    seeing = '';
    if (U.page == 'work' && U.tab == 'findings' && W()?.name + W()?.run?.at == k) act('run-seen', { review: w.name });
  }, 8000);
};
