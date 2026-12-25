'use strict';
// Files changed: kept as one element, rebuilt only when something in it changed.

const headsOf = w =>
  prs(w)
    .map(r => w.prs[r].head)
    .join();

async function loadDiff(w) {
  const k = headsOf(w),
    d = U.diff[w.name];
  if (d?.k == k) return;
  U.diff[w.name] = { k, files: null };
  try {
    U.diff[w.name].files = await get(diffUrl(w.name));
  } catch (e) {
    U.diff[w.name].err = e.message;
  }
  draw();
}

const seenNow = (w, f) => {
  const s = w.seen[f.repo + '/' + f.path];
  return s ? (s == w.prs[f.repo].head ? 1 : 2) : 0;
};

function fileView(w, f, i) {
  const seen = seenNow(w, f),
    two = U.two;
  const notes = n =>
    !n
      ? ''
      : w.findings
          .filter(x => x.repo == f.repo && x.path == f.path && x.line == n && x.status != 'dismissed')
          .map(
            x =>
              `<div class="note"><p><b class="${SEV[x.severity]}">${E(x.severity)}</b>${x.status == 'posted' ? ', posted' : ''}<br>${E(x.title)}</p>${B('gofind', 'Open finding', x.id)}</div>`,
          )
          .join('') +
        w.comments
          .filter(x => x.repo == f.repo && x.path == f.path && x.line == n && x.now)
          .map(
            x =>
              `<div class="note"><p><b class="${ST[x.status][1]}">Earlier comment: ${ST[x.status][0].toLowerCase()}</b><br>${E(first(x.body))}</p>${B('gocom', 'Open comment', x.id)}</div>`,
          )
          .join('');
  const cell = (x, k) => `<u class="${x ? x.k : 'x'}">${x ? x[k] || '' : ''}</u><span class="${x ? x.k : 'x'}">${x ? hl(x.t) : ''}</span>`;
  const body = () =>
    f.hunks
      .map(h => {
        const L = h.lines;
        let out = `<div class="hh">Line ${L[0]?.n || L[0]?.o || ''} ${E(h.title)}</div>`;
        if (!two)
          return (
            out +
            L.map(
              x =>
                `<div><u class="${x.k}">${x.o || ''}</u><u class="${x.k}">${x.n || ''}</u><span class="${x.k}">${x.k == 'a' ? '+' : x.k == 'd' ? '-' : ' '} ${hl(x.t)}</span></div>${notes(x.n)}`,
            ).join('')
          );
        for (let j = 0; j < L.length;) {
          if (!L[j].k) {
            out += `<div>${cell(L[j], 'o')}${cell(L[j], 'n')}</div>${notes(L[j].n)}`;
            j++;
            continue;
          }
          const D = [],
            P = [];
          while (L[j]?.k) (L[j].k == 'd' ? D : P).push(L[j++]);
          for (let m = 0; m < Math.max(D.length, P.length); m++) out += `<div>${cell(D[m], 'o')}${cell(P[m], 'n')}</div>${P[m] ? notes(P[m].n) : ''}`;
        }
        return out;
      })
      .join('') +
    (f.cut ? `<div class="note"><p>This file is long, so only its first part is shown.</p>${B('whole', 'Show all of it', i)}</div>` : '') +
    (f.kind == 'binary' ? '<div class="note"><p>Binary file</p></div>' : '');
  return `<article class="pf" id="file-${i}"><div class="row"><code>${f.old ? E(f.old) + ' → ' : ''}${E(f.path)}</code>${f.kind ? `<span class="tag">${f.kind == 'new' ? 'new file' : f.kind}</span>` : ''}<span class="plus">+${f.add}</span><span class="bad">-${f.del}</span>${seen == 2 ? '<span class="tag">Changed since you viewed it</span>' : ''}<span class="sp"></span>${f.kind == 'deleted' ? '' : Bi('deddiff', 'Open file', i, 'q', P.out, `title="Open this file in ${E(edName())}"`)}<label><input type="checkbox" id="seen-${i}" data-c="seen" value="${i}" ${seen == 1 ? 'checked' : ''}>Viewed</label></div>${seen == 1 ? '' : `<div class="pd ${two ? 'two' : ''}">${body()}</div>`}</article>`;
}

function diffView(w) {
  const d = U.diff[w.name];
  if (d?.err) return `<h2>The diff could not be read</h2><p class="mut">${E(d.err)}</p>`;
  if (!d?.files) return '<div class="job"><span class="spin"></span>Reading the changes</div>';
  const rs = prs(w),
    R0 = rs.includes(U.dr) ? U.dr : '',
    fs = d.files.map((f, i) => [f, i]).filter(([f]) => !R0 || f.repo == R0);
  const sum = k => fs.reduce((n, [f]) => n + f[k], 0);
  return `<div class="row dt">${['', ...rs].map(x => B('dr', x || 'All', x, '', `aria-pressed="${x == R0}"`)).join('')}<span class="sp">${plural(fs.length, 'file')}, <span class="plus">+${sum('add')}</span> <span class="bad">-${sum('del')}</span>, ${fs.filter(([f]) => seenNow(w, f) == 1).length} viewed</span>${B('two', U.two ? 'Show in one column' : 'Show side by side')}</div>
<div class="find dv"><div class="fl">${rs
    .filter(x => !R0 || x == R0)
    .map(
      x =>
        `<h3>${x} <span class="m mut">#${w.prs[x].num}</span></h3>` +
        fs
          .filter(([f]) => f.repo == x)
          .map(([f, i]) => {
            const n = w.findings.filter(q => q.repo == x && q.path == f.path && q.status == 'open').length;
            return B(
              'file',
              `${seenNow(w, f) == 1 ? '<span class="ok">Viewed</span> ' : ''}${E(f.path.split('/').pop())}${n ? ` <span class="tag">${plural(n, 'finding')}</span>` : ''}`,
              i,
              '',
              `title="${E(f.path)}"`,
            );
          })
          .join(''),
    )
    .join('')}</div><section>${fs.map(([f, i]) => fileView(w, f, i)).join('')}</section></div>`;
}

const diffEl = document.createElement('div');

diffEl.style.display = 'contents';

let diffSig = '';

function showDiff(w) {
  loadDiff(w);
  const d = U.diff[w.name],
    sig = JSON.stringify([
      w.name,
      d?.k,
      !!d?.files,
      d?.err,
      d?.v,
      U.two,
      U.dr,
      w.seen,
      w.findings.map(f => [f.id, f.line, f.status, f.title]),
      w.comments.map(c => [c.id, c.status]),
    ]);
  if (sig != diffSig) {
    const y = diffEl.querySelector('section')?.scrollTop,
      l = diffEl.querySelector('.fl')?.scrollTop,
      same = diffSig.startsWith(JSON.stringify([w.name]).slice(0, -1));
    diffSig = sig;
    diffEl.innerHTML = diffView(w);
    $('[data-keep=diff]').replaceChildren(diffEl);
    if (same && y) diffEl.querySelector('section').scrollTop = y;
    if (same && l) diffEl.querySelector('.fl').scrollTop = l;
  } else $('[data-keep=diff]').replaceChildren(diffEl);
}

Object.assign(A, {
  dr(v) {
    U.dr = v;
    draw();
  },
  two() {
    U.two = !U.two;
    draw();
  },
  gofind(v) {
    U.f = v;
    U.tab = 'findings';
    draw();
  },
  gocom(v) {
    U.c = v;
    U.tab = 'comments';
    draw();
  },
  file(v) {
    document.querySelectorAll('[data-a=file]').forEach(b => b.setAttribute('aria-current', b.dataset.v == v));
    document.getElementById('file-' + v)?.scrollIntoView({ block: 'start' });
  },
  async whole(v) {
    const w = W(),
      d = U.diff[w.name],
      f = d.files[v];
    try {
      const [n] = await get(diffUrl(w.name, f.repo, f.path));
      if (n) {
        d.files[v] = n;
        d.v = (d.v || 0) + 1;
        draw();
      }
    } catch (e) {
      toast(e.message, true);
    }
  },
  async indiff() {
    const w = W(),
      f = F(w);
    U.tab = 'diff';
    U.dr = '';
    await loadDiff(w);
    draw();
    const i = U.diff[w.name].files?.findIndex(x => x.repo == f.repo && x.path == f.path);
    if (i >= 0) A.file(i);
    else toast('That file is not part of the PR diff');
  },
});
