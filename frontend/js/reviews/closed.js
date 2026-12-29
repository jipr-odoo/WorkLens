'use strict';
// Reviews whose PRs are all closed: first in the list, and a notice when it happens.

const doneW = w => allShut(w) && prs(w).some(r => !w.prs[r].closedOk);

const newDone = w => doneW(w) && !w.closedSeen;

// it slides in only the first time it is drawn at the top, not when the app opens
const known = new Map();

const entering = w => {
  const k = known.get(w.name);
  if (k == 'open' || k == null) known.set(w.name, k ? Date.now() : 0);
  return Date.now() - known.get(w.name) < 500;
};

const doneTag = () => '<span class="tag">Closed</span>';

const seeDone = w => {
  if (!w || !newDone(w)) return;
  w.closedSeen = true;
  notices();
  act('closed-seen', { review: w.name });
};

// a card in the corner for each of them, until you close it or open the review
function notices() {
  for (const w of S.reviews) if (!newDone(w)) known.set(w.name, 'open');
  let b = $('#notices');
  if (!b) {
    b = document.createElement('div');
    b.id = 'notices';
    b.setAttribute('role', 'status');
    document.body.append(b);
  }
  const l = S.reviews.filter(w => newDone(w) && !w.closedTold).slice(0, 3);
  for (const e of [...b.children]) if (!l.some(w => w.name == e.dataset.n)) e.remove();
  for (const w of l)
    if (![...b.children].some(e => e.dataset.n == w.name))
      b.insertAdjacentHTML(
        'beforeend',
        `<div class="nt" data-n="${E(w.name)}"><p><b>${E(w.name)}</b><br>Closed on GitHub. If you are done with it, remove the review to free its space.</p><div class="row">${B('ntopen', 'Open', w.name, 'p')}${Bi('ntdel', 'Remove review', w.name, '', P.bin)}</div><button class="ntx" data-a="ntx" data-v="${E(w.name)}" title="Close" aria-label="Close this message">${icon(P.x)}</button></div>`,
      );
}

const told = v => {
  const w = S.reviews.find(r => r.name == v);
  if (w) w.closedTold = true;
  notices();
  return act('closed-told', { review: v });
};

Object.assign(A, {
  ntx: told,
  ntopen(v) {
    U.page = 'work';
    U.full = false;
    A.w(v);
  },
  ntdel(v) {
    told(v);
    A.del(v);
  },
});
