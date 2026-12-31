'use strict';
// Reviews: what they need from you, and the list on the left.

const F = w => w.findings.find(f => f.id == U.f) || w.findings.find(f => !isPast(f)) || w.findings[0];

const C = w => w.comments.find(c => c.id == U.c) || w.comments[0];

const open = w => w.findings.filter(f => f.status == 'open').length;

const left = w => w.comments.filter(c => c.status == 'changed' || c.status == 'left').length;

const news = w => R.filter(r => w.prs[r]?.incoming && w.prs[r].newKind != 'rebased');

const shut = w => R.filter(r => w.prs[r]?.closed);

const allShut = w => shut(w).length > 0 && shut(w).length == Object.keys(w.prs).length;

const newText = p =>
  p.newKind == 'rewritten' ? 'Branch was rewritten' : p.newKind == 'rebased' ? 'Rebased, no code changes' : plural(p.newCount, 'new commit');

const ST = {
  changed: ['Code changed, check again', 'warn'],
  left: ['Change still needed', 'bad'],
  fixed: ['Fixed', 'ok'],
  resolved: ['Resolved on GitHub', 'mut'],
};

const SEV = { Blocking: 'bad', 'Should fix': 'warn', Minor: 'mut' };

const prs = w => R.filter(r => w.prs[r]);

const found = () =>
  S.reviews.filter(w =>
    (
      w.name +
      ' ' +
      prs(w)
        .map(r => w.prs[r].num + ' ' + w.prs[r].branch)
        .join(' ')
    )
      .toLowerCase()
      .includes(U.q.toLowerCase()),
  );

// the closed ones first, in a group of their own
const list = () => {
  const l = found(),
    d = l.filter(doneW),
    o = l.filter(w => !doneW(w));
  return (
    making('work') +
    ((d.length ? `<p class="grp">Closed on GitHub (${d.length})</p>${rows(d)}${o.length ? '<p class="grp">Open</p>' : ''}` : '') + rows(o) ||
      '<p class="mut">No matching review.</p>')
  );
};

// a new drawing goes on where the pulse was
const rows = l =>
  l
    .map(
      (w, _, __, f = isFresh(w, W())) =>
        `<div class="ti ${f ? 'fresh' : ''} ${doneW(w) ? 'done' : ''} ${newDone(w) ? (entering(w) ? 'enter' : 'pulse') : ''}" ${f ? since(FRESH.get(w.name)) : newDone(w) && !entering(w) ? `style="animation-delay:-${Date.now() % 1800}ms"` : ''}>${B('w', `${lightW(w)}<span><b>${E(w.name)}</b><span class="mut">${prs(w).join(', ')}<br>${runTell(w) || (open(w) ? plural(open(w), 'open finding') : Object.keys(w.reviewed).length ? 'All handled' : 'Not reviewed')}${w.server == 'running' ? ', server on' : ''}${w.claude == 'running' && !runTell(w) ? ', Claude on' : ''}</span>${f ? freshTag : ''}${allShut(w) ? '<br>' + doneTag() : news(w).length ? '<br><span class="tag">Code updated</span>' : ''}${clashes(w).length ? `${news(w).length ? ' ' : '<br>'}<span class="tag cft">Conflicts</span>` : ''}</span>`, w.name, '', cur(w == W()))}${B('del', '', w.name, 'tr', `title="Remove this review" aria-label="Remove ${E(w.name)}"`)}</div>`,
    )
    .join('');

Object.assign(A, {
  w(v) {
    seeDone(S.reviews.find(r => r.name == v));
    U.w = v;
    U.f = U.c = '';
    U.log = '';
    draw();
    $('main').scrollTop = 0;
  },
});
