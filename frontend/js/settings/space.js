'use strict';
// Settings > Storage: how much space every review and task takes.

const BIG = 5e9;

const PART = { rest: 'Base branch', db: 'Database', out: 'Outputs', talk: 'Claude' };

const partsOf = z => [...Object.entries(z.repos), ...Object.entries(PART).map(([k, t]) => [t, z[k]])].filter(x => x[1] > 0);

const sumOf = z => partsOf(z).reduce((n, x) => n + x[1], 0);

const bigOnes = () => (U.space ? [...S.reviews, ...S.tasks].filter(w => U.space[w.name] && sumOf(U.space[w.name]) > BIG) : []);

function spaceCard() {
  const dev = U.spaceTab == 'dev',
    of = l => l.filter(w => U.space?.[w.name]).map(w => [w, U.space[w.name], sumOf(U.space[w.name])]),
    sum = l => of(l).reduce((n, x) => n + x[2], 0),
    l = of(dev ? S.tasks : S.reviews).sort((a, b) => b[2] - a[2]),
    top = Math.max(BIG, ...l.map(x => x[2])),
    tab = (v, t, x) =>
      B(
        'sptab',
        `${t} (${x.length}) <span class="mut">${size(sum(x))}</span>${of(x).some(y => y[2] > BIG) ? ' <i class="over" title="Something here is above 5 GB"></i>' : ''}`,
        v,
        '',
        cur(dev == (v == 'dev')),
      );
  if (!U.space) return working('Measuring');
  return `<div class="row"><p class="mut">Code, database, outputs and Claude's files together. Red is above 5 GB.</p><span class="sp"></span>${Bi('spagain', 'Measure again', '', '', I.rebase)}</div>
<nav aria-label="Storage" style="margin:10px 0 4px">${tab('work', 'Reviews', S.reviews)}${tab('dev', 'Development', S.tasks)}</nav>
<div class="sps">${
    l
      .map(([w, z, n]) => {
        const t = w.dev?.title || w.name,
          big = n > BIG;
        return `<div class="spr ${big ? 'toobig' : ''}"><div class="spn"><b>${E(t)}</b><b class="spz">${big ? '<span class="sr">Above 5 GB: </span>' : ''}${size(n)}</b></div><div class="spb" aria-hidden="true"><i style="width:${(n / top) * 100}%"></i>${top > BIG ? `<u style="left:${(BIG / top) * 100}%"></u>` : ''}</div><p class="mut">${partsOf(
          z,
        )
          .map(([k, v]) => `${E(k)} ${size(v)}`)
          .join(
            ' · ',
          )}</p><div class="spa">${B(dev ? 'spdev' : 'spopen', 'Open', w.name, 'q')}${Bi(dev ? 'ddel' : 'del', '', w.name, 'ic', P.bin, `title="${dev ? 'Delete this task, keep its branch' : 'Remove this review'}" aria-label="${dev ? 'Delete' : 'Remove'} ${E(t)}"`)}</div></div>`;
      })
      .join('') || `<p class="mut" style="padding:14px 0">${dev ? 'No tasks.' : 'No reviews.'}</p>`
  }</div><p class="mut">${size(U.disk)} free on this disk.</p>`;
}

async function measure() {
  const r = await act('space');
  if (!r) return;
  U.space = r.space;
  U.disk = r.free;
  draw();
}

Object.assign(A, {
  sptab(v) {
    U.spaceTab = v;
    draw();
  },
  spagain() {
    U.space = null;
    draw();
    measure();
  },
  spopen(v) {
    U.page = 'work';
    A.w(v);
  },
  spdev(v) {
    U.page = 'dev';
    A.dw(v);
  },
});
