'use strict';
// Popups.

const dlg = (h, wide) => {
  const d = $('#dlg');
  document.body.append($('#toast'));
  d.className = wide ? 'wide' : '';
  d.innerHTML = `<div class="dh"></div><div class="db">${h}</div><div class="df"></div>`;
  const [H, M, F] = d.children,
    t = M.querySelector('h2'),
    e = M.querySelector('#nerr');
  t.id = 'dt';
  d.setAttribute('aria-labelledby', 'dt');
  H.append(t);
  H.insertAdjacentHTML('beforeend', `<button data-a="close" title="Close" aria-label="Close">${icon(P.x)}</button>`);
  if (e) F.append(e);
  F.append(M.lastElementChild);
  (M.querySelector('input,textarea,select') || F.querySelector('button')).autofocus = true;
  if (!d.open) d.showModal();
  M.scrollTop = 0;
};

// where formErr writes what is wrong
const ERR = '<p id="nerr" class="bad" role="alert"></p>';

const buttons = (a, t, v = '') => `<div class="row">${B(a, t, v, 'p')}${B('close', 'Cancel')}</div>`;

const formErr = e => {
  const p = $('#dlg').open && $('#nerr');
  p ? (p.textContent = UPPER(e.message)) : toast(UPPER(e.message), true);
};

// what stops when WorkLens closes
const runsNow = () =>
  [...S.reviews, ...S.tasks]
    .flatMap(w => [
      claudeOpen(w) && `Claude in <b>${E(w.name)}</b>`,
      w.dev?.tests?.state == 'running' && `The tests of <b>${E(w.name)}</b>`,
      (isOn(w.server) || isOn(w.baseServer)) && `The Odoo server of <b>${E(w.name)}</b>`,
      w.job && `${E(w.name)}: ${E(w.job)}`,
    ])
    .concat(S.job && E(S.job), upOn() && 'The update of WorkLens')
    .filter(Boolean);

const runsList = l => `<ul style="padding-left:20px;margin:8px 0 12px;display:grid;gap:6px">${l.map(x => `<li>${x}</li>`).join('')}</ul>`;

// a popup of its own, so that one you are filling in stays as it is
function askQuit() {
  const d = $('#quit'),
    on = runsNow();
  d.innerHTML = `<div class="dh"><h2 id="qt">Close WorkLens?</h2></div><div class="db">${on.length ? `<p style="margin:6px 0">This is still running and will be stopped:</p>${runsList(on)}` : '<p style="margin:6px 0">Nothing is running.</p>'}<p class="mut">Your reviews, tasks, findings and outputs are saved.</p></div><div class="df"><div class="row">${B('quitok', 'Close WorkLens', '', 'p')}${B('quitno', 'Cancel', '', '', 'autofocus')}</div></div>`;
  if (!d.open) d.showModal();
  post('quit-asked').catch(() => {});
}

Object.assign(A, {
  close() {
    document.body.append($('#toast'));
    $('#dlg').close();
  },
  async quitok() {
    $('#quit').close();
    try {
      await flush();
      await post('quit');
    } catch (e) {
      toast(e.message, true);
    }
  },
  quitno() {
    $('#quit').close();
  },
});
