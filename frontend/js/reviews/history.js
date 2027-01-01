'use strict';
// Findings of earlier reviews that are solved or dismissed.

// the number of a finding never changes
const fno = f => `<span class="fno" title="Finding ${f.num}">${f.num}</span>`;

// comments have a letter, E for earlier comments and C for those on your own PR, so that nobody mixes them up with findings
const cno = c => {
  const n = (W().dev ? 'C' : 'E') + c.num;
  return `<span class="fno" title="Comment ${n}">${n}</span>`;
};

const PAST = { solved: ['Solved', 'ok'], gone: ['Not found again', 'warn'], dismissed: ['Dismissed', 'mut'] };

const isPast = f => f.status in PAST;

const pastOf = f => PAST[f.status];

const day = t => new Date(t).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });

const runName = (w, n) => `review ${n}, ${day(w.runs[n - 1].at)}`;

// new or still there, once there is more than one review
const runTag = (w, f) =>
  w.runs.length < 2 || f.status != 'open' ? '' : f.run == w.runs.length ? '<span class="tag">New</span>' : `<span class="tag old">Since review ${f.run}</span>`;

const pastList = w => {
  const l = w.findings.filter(isPast);
  if (!l.length) return '';
  const ends = [...new Set(l.map(f => f.solved?.run || f.run))].sort((a, b) => b - a);
  return `<details id="hist" class="hist" ${U.hist ? 'open' : ''}><summary>${icon(CHEV)}History (${l.length})</summary>${ends
    .map(
      n =>
        `<p class="mut hr">Review ${n}, ${day(w.runs[n - 1].at)}</p>${l
          .filter(f => (f.solved?.run || f.run) == n)
          .map(f =>
            B(
              'f',
              `${fno(f)}<b class="${pastOf(f)[1]}">${pastOf(f)[0]}</b> <span class="mut">${f.repo}, ${E(f.severity.toLowerCase())}</span><br>${E(f.title)}`,
              f.id,
              'nf',
              cur(f == F(w)),
            ),
          )
          .join('')}`,
    )
    .join('')}</details>`;
};

const pastView = (w, f) => {
  const s = f.solved,
    p = w.prs[f.repo];
  return `<section><h2>${E(f.title)}</h2><p><code>${E(f.path)}:${f.line}</code></p><p class="mut">Found in ${runName(w, f.run)}, in ${f.repo} #${p?.num}${s?.was == 'posted' ? '. You posted it on the PR' : ''}</p>
<div class="fbox"><p><b class="${pastOf(f)[1]}">${pastOf(f)[0]}</b> ${s ? `<span class="mut">in ${runName(w, s.run)}</span>` : ''}<br>${E(s ? s.text || (f.status == 'gone' ? 'The last review did not report it, so it may be solved.' : 'Claude saw in the code that it is solved.') : 'You dismissed this finding.')}</p></div>
${f.code?.length ? `<h3 style="margin-top:14px">${s?.now?.length ? 'Code then' : 'Code'}</h3>${code(f.code)}` : ''}${s?.now?.length ? `<h3>Code now</h3>${code(s.now)}` : ''}
<h3 style="margin-top:14px">Comment</h3><div class="quote">${E(f.comment)}</div>
${f.proof ? proof(w, f, f.proof) : ''}${f.talk?.length ? `<details class="was"><summary>Your talk with Claude (${f.talk.length})</summary>${f.talk.map(t => `<p><b>${t.me ? 'You' : 'Claude'}</b><br>${E(t.text)}</p>`).join('')}</details>` : ''}
<div class="row" style="margin-top:12px">${Bi('hback', s ? 'Still a problem, open it again' : 'Open it again', f.id, '', P.undo)}${f.status == 'gone' ? Bi('hok', 'Mark as solved', f.id, 'p', P.check) : ''}</div></section>`;
};

document.addEventListener('toggle', e => e.target.id == 'hist' && (U.hist = e.target.open), true);

Object.assign(A, {
  hback(v) {
    onW('finding-status', { id: v, text: 'open' }, 'The finding is open again');
  },
  hok(v) {
    onW('finding-status', { id: v, text: 'solved' }, 'Marked as solved');
  },
});
