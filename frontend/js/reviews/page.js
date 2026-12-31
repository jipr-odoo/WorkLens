'use strict';
// The Reviews page.

const openPr = (w, small) => {
  const k = prs(w),
    t = small ? '' : 'Open PR';
  return k.length == 1
    ? B('pr', icon(I.pr) + t, k[0], small ? 'ic' : '', 'title="Open PR" aria-label="Open PR"')
    : `<details name="rm" id="d-pr" class="pill btn"><summary title="Open PR" aria-label="Open PR">${icon(I.pr)}${t}${icon(CHEV)}</summary><div class="menu">${k.map(r => B('pr', `${r} <span class="m mut">#${w.prs[r].num}</span>`, r)).join('')}${B('pr', `Open all ${k.length}`)}</div></details>`;
};

const TABS = w => [
  ['findings', runBusy(w) ? `Findings ${spin('sm')}` : runWaits(w) ? 'Findings <i class="on askd" title="Claude waits"></i>' : `Findings (${open(w)})`],
  ['comments', `Earlier comments (${left(w)})`],
  ['skills', `Skills (${w.skills.length})`],
  ['terminal', 'Terminal' + (w.claude == 'running' ? ' ' + dot('Claude is running') : '')],
  ['server', 'Server' + (w.server == 'running' ? ' ' + dot('Running') : '')],
  ['diff', 'Files changed' + (U.diff[w.name]?.files ? ` (${U.diff[w.name].files.length})` : '')],
  ['outs', 'Outputs' + (w.outs.length ? ` (${w.outs.length})` : '')],
  ['bot', 'Runbot' + botSay(w)],
];

const bar = w =>
  `<div class="bar">${U.full ? `<b>${E(w.name)}</b>` : ''}<nav>${TABS(w)
    .map(t => B('tab', t[1], t[0], '', cur(U.tab == t[0])))
    .join(
      '',
    )}</nav>${U.full ? openPr(w, 1) + B('runbot', icon(I.bot), '', 'ic', 'title="Open Runbot" aria-label="Open Runbot"') : ''}${U.full && news(w).length ? B('recheck', 'Code updated', '', 'upd', 'title="Fetch the new code and check again"') : ''}${B('full', icon(U.full ? '<path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5"/>' : '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>') + (U.full ? 'Exit' : 'Full page'), '', '', U.full ? 'title="Exit full page"' : 'title="Hide the details above and use the whole window"')}</div>`;

function closedNote(w) {
  const l = shut(w);
  if (!l.some(r => !w.prs[r].closedOk)) return '';
  const all = allShut(w),
    rest = prs(w).filter(r => !w.prs[r].closed);
  return `<div class="new" role="status"><p><b>${l.map(r => `${r} #${w.prs[r].num}`).join(' and ')} ${l.length > 1 ? 'are' : 'is'} closed on GitHub.</b><br>${all ? 'If you are done with it, remove this review to free the space it uses.' : `${rest.map(r => `${r} #${w.prs[r].num}`).join(' and ')} ${rest.length > 1 ? 'are' : 'is'} still open, so you may want to keep this review.`}</p>${B('del', 'Remove review', '', all ? 'p' : '')}${B('closedok', 'Keep it')}</div>`;
}

function work() {
  const w = W();
  if (!w)
    return `<main class="full"><div class="empty"><h1>Start your first review</h1><p class="mut">Paste a community, enterprise or upgrade PR. WorkLens checks it out in its own worktree, so your own checkouts stay as they are.</p>${makingAlone('work')}<div class="row">${B('new', 'New review', '', 'p')}${S.gh.state == 'none' ? B('page', 'Connect GitHub', 'settings:connect') : ''}</div></div></main>`;
  if (U.full) return `<main>${bar(w)}${working(w.job)}${tabs[U.tab](w)}</main>`;
  const n = news(w),
    conf = prs(w).filter(r => w.prs[r].conflict);
  return `<aside>${B('new', 'New review', '', 'p')}<input type="text" id="q" aria-label="Search reviews" placeholder="Search reviews or PR number" value="${E(U.q)}"><div class="list">${list()}</div></aside><main>
<div class="row hd"><div><h1>${E(w.name)}</h1><p class="mut" style="margin-top:6px">Target ${E(w.base)}. Folder <code>${E(w.dir)}</code></p></div><span class="sp"></span>${openPr(w)}${B('runbot', icon(I.bot) + 'Open Runbot')}${B('fetch', icon(I.fetch) + 'Fetch all')}${B('rebase', icon(I.rebase) + 'Rebase all')}${Bi('dedit', 'Open editor', '', '', CODE, `title="Opens the code of this review in ${E(edName())}"`)}${B('del', icon(P.bin), '', 'ic', 'title="Remove this review" aria-label="Remove this review"')}</div>
${working(w.job || pageJob())}${closedNote(w)}${conf.map(r => `<div class="new"><p><b>${r} has conflicts with ${E(w.prs[r].base)}.</b><br>${(w.prs[r].conflictIn || []).map(E).join(', ')}</p>${B('term', 'Solve in terminal', r)}${B('settled', 'I finished the rebase', r)}${B('abort', 'Cancel the rebase', r)}</div>`).join('')}${n.length ? `<div class="new" role="status"><p><b>Code updated${Object.keys(w.reviewed).length ? ' after your review' : ''}. Please check again.</b><br>${n.map(r => `${r}: ${newText(w.prs[r])}, seen at ${time(w.prs[r].seenAt)}`).join('. ')}.</p>${B('recheck', 'Fetch and check again', '', 'p')}${B('commits', 'See what changed')}</div>` : ''}
<div class="repos">${R.map(r => {
    const p = w.prs[r];
    return `<details name="rm" id="d-${r}" class="pill ${!p ? 'none' : p.closed ? 'shut' : p.incoming ? 'up' : p.behind || p.conflict ? 'behind' : ''} ${clashes(w).includes(r) ? 'clash' : ''}"><summary>${p ? `<i></i><b>${r}</b><span class="m">#${p.num}</span><span>${p.closed ? 'Closed' : p.conflict ? 'Conflicts' : p.incoming ? newText(p) : p.behind ? p.behind + ' behind' : 'Up to date'}</span>${p.conflict ? '' : clashChip(w, r)}` : `<b>${r}</b><span>No PR</span>`}${icon(CHEV)}</summary><div class="menu"><code>${E(p ? p.branch : w.bases[r])}</code>${clashMenu(w, r)}${p ? '' : B('addpr', 'Add PR', r)}${p ? B('pr', 'Open PR', r) + B('runbot', 'Open Runbot', r) + B('rblink', 'Set Runbot link', r) + B('fetch', 'Fetch latest', r) + B('rebase', 'Rebase on ' + E(p.base), r) : ''}${w.trees.includes(r) ? B('term', 'Terminal', r) : ''}</div></details>`;
  }).join('')}${B('repoadd', 'Add repository', w.name, 'more', w.job || S.job ? 'disabled' : '')}</div>
${bar(w)}${tabs[U.tab](w)}</main>`;
}

Object.assign(A, {
  tab(v) {
    U.tab = v;
    if (v == 'server') {
      U.log = '';
      dbs();
    }
    draw();
    if (v == 'comments' && S.gh.state == 'ok' && !W().loaded && !W().job) onW('load-comments');
  },
  full() {
    U.full = !U.full;
    draw();
    $('[data-a=full]').focus();
    sizeTerm();
  },
  term(v) {
    U.term = v;
    setTab('terminal');
    draw();
  },
  pr(v) {
    onW('open-pr', { repo: v });
  },
  fetch(v) {
    onW('update', { repo: v });
  },
  recheck() {
    onW('recheck');
  },
  rebase(v) {
    onW('rebase', { repo: v });
  },
  settled(v) {
    onW('settle', { repo: v });
  },
  abort(v) {
    onW('settle', { repo: v, value: true }, 'Rebase cancelled');
  },
  commits() {
    const w = W();
    dlg(
      `<h2>New commits</h2>${news(w)
        .map(r => `<h3 style="margin-top:14px">${r}: ${newText(w.prs[r])}</h3><ul>${(w.prs[r].newLog || []).map(l => `<li>${E(l)}</li>`).join('')}</ul>`)
        .join('')}<div class="row">${B('recheck2', 'Fetch and check again', '', 'p')}${B('close', 'Close')}</div>`,
    );
  },
  recheck2() {
    A.close();
    A.recheck();
  },
  closedok() {
    onW('closed-ok');
  },
});
