'use strict';
// The blinking card in the list for a review or task that is being made, and the mark on one that is new.

// name: when it was ready. Gone once you open it
const FRESH = new Map();

// a new drawing goes on where the animation was
const since = t => `style="--d:-${Math.max(0, Date.now() - t)}ms"`;

// what other slow work shows on the open page; what is being made has its card
const pageJob = () => (S.makingJob ? '' : S.job);

const making = kind => {
  const m = S.making;
  if (m?.kind != kind) return '';
  const at = Math.max(0, m.step);
  return `<div class="ti mk ${m.error ? 'bad1' : ''}" role="status" ${since(m.at)}><div class="mkb"><span class="lt">${m.error ? icon('<path d="M12 8v5M12 16.500v.1"/><circle cx="12" cy="12" r="9"/>') : '<span class="spin"></span>'}</span><span><b>${E(m.name)}</b><span class="mut">${m.error ? 'Could not be made: ' + E(m.error) : E(m.text)}</span>${
    m.error
      ? Bi('mkagain', 'Try again', '', '', I.rebase, S.job ? 'disabled' : '')
      : `<span class="mks"><i style="--a:${(at / m.steps) * 100}%;--b:${((at + 0.9) / m.steps) * 100}%;--s:-${Math.max(0, Date.now() - m.stepAt)}ms"></i></span>`
  }</span></div>${m.error ? B('mkx', icon(P.x), '', 'tr', 'title="Close" aria-label="Close this message"') : ''}</div>`;
};

// for a page that has no list yet
const makingAlone = kind => (making(kind) ? `<div class="list mk1">${making(kind)}</div>` : working(pageJob()));

const isFresh = (w, now) => {
  if (w == now) FRESH.delete(w.name);
  return FRESH.has(w.name);
};

const freshTag = '<br><span class="tag newt">New, ready</span>';

// you stay where you are when the new one comes in above it
const stay = () => {
  U.w = (S.reviews.find(r => r.name == U.w) || S.reviews[0])?.name || '';
  U.dw = Task()?.name || '';
};

const ready = (kind, name) => {
  if (kind == 'work' ? U.w : U.dw) FRESH.set(name, Date.now());
  else if (kind == 'work') U.tab = 'findings';
  if (U.page != kind || U.full) toast(`${name} is ready. See ${kind == 'work' ? 'Reviews' : 'Development'}`);
};

Object.assign(A, {
  mkagain() {
    stay();
    act('make-again');
  },
  mkx() {
    act('make-close');
  },
});
