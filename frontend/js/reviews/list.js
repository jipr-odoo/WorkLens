'use strict';
// Reviews: what they need from you, and the list on the left.

const F = w => w.findings.find(f => f.id == U.f) || w.findings[0];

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

const list = () =>
  S.reviews
    .filter(w =>
      (
        w.name +
        ' ' +
        prs(w)
          .map(r => w.prs[r].num + ' ' + w.prs[r].branch)
          .join(' ')
      )
        .toLowerCase()
        .includes(U.q.toLowerCase()),
    )
    .map(
      w =>
        `<div class="ti">${B('w', `${lightW(w)}<span><b>${E(w.name)}</b><span class="mut">${prs(w).join(', ')}<br>${open(w) ? plural(open(w), 'open finding') : Object.keys(w.reviewed).length ? 'All handled' : 'Not reviewed'}${w.server == 'running' ? ', server on' : ''}${w.claude == 'running' ? ', Claude on' : ''}</span>${allShut(w) ? '<br><span class="tag">PR closed</span>' : news(w).length ? '<br><span class="tag">Code updated</span>' : ''}</span>`, w.name, '', cur(w == W()))}${B('del', '', w.name, 'tr', `title="Remove this review" aria-label="Remove ${E(w.name)}"`)}</div>`,
    )
    .join('') || '<p class="mut">No matching review.</p>';

Object.assign(A, {
  w(v) {
    U.w = v;
    U.f = U.c = '';
    U.log = '';
    draw();
    $('main').scrollTop = 0;
  },
});
