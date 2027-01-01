'use strict';
// The PR comments tab of a task: what reviewers wrote, and your answers.

const NOTE = {
  open: ['Needs an answer', 'warn'],
  answered: ['You answered', 'ok'],
  done: ['Done', 'ok'],
  resolved: ['Resolved', 'ok'],
};

const openNotes = t => (t.comments || []).filter(c => c.status == 'open');

const asked = c => c.asked > '2000';

const noteState = c => (c.status != 'open' ? NOTE[c.status] || NOTE.open : c.draft ? ['Reply ready', 'ok'] : asked(c) ? ['Sent to Claude', 'mut'] : NOTE.open);

const Note = t => {
  const l = t.comments,
    v = mem(t.name).note1;
  return l.find(c => c.id == v) || l.find(c => c.status == 'open') || l[0];
};

function notesTab(t) {
  const d = t.dev,
    l = t.comments,
    prs = Object.entries(d.prs),
    off = working2(t),
    m = mem(t.name);
  if (S.gh.state == 'wait' && !l.length)
    return none('Waiting for GitHub', 'GitHub cannot be reached right now. Your token is saved, and WorkLens keeps trying by itself.');
  if (S.gh.state == 'none')
    return none(
      'Connect GitHub to see the comments',
      'WorkLens reads what reviewers write on your PR. It never writes to GitHub.',
      Bi('page', 'Connect GitHub', 'settings', 'p', P.key),
    );
  const load = c => Bi('nload', d.prAt > '2000' ? 'Check again' : 'Load the comments', '', c, I.fetch, t.job ? 'disabled' : '');
  if (!l.length)
    return prs.length
      ? none(
          'No comments from reviewers yet',
          `Looked at ${prs.map(([r, n]) => `${r} #${n}`).join(' and ')} at ${time(d.prAt)}. WorkLens looks again by itself and notifies you.`,
          load(''),
        )
      : none(
          d.prAt > '2000' ? 'No open PR found for this branch' : 'Comments on your PR',
          d.prAt > '2000'
            ? `Push the branch ${E(d.branch)} and create the PR on GitHub first.`
            : 'What reviewers write on your PR appears here. Claude can change the code or prepare a reply for you.',
          load('p'),
        );
  const c = Note(t),
    open = openNotes(t).filter(c => !asked(c)),
    st = noteState(c),
    done = c.status == 'done' || c.status == 'resolved';
  return `<div class="find"><div class="fl">${l
    .map(x =>
      B(
        'note',
        `${cno(x)}<b class="${noteState(x)[1]}">${noteState(x)[0]}</b> <span class="mut">${E(x.by)}, ${x.repo}</span><br>${E(first(x.body))}`,
        x.id,
        x.status == 'open' ? 'nf' : 'nf done',
        cur(x == c),
      ),
    )
    .join(
      '',
    )}<div class="row" style="margin-top:8px">${load('')}${open.length > 1 ? Bi('nall', `Ask Claude to fix all ${open.length}`, '', '', P.spark, off || !d.approved ? 'disabled' : '') : ''}</div></div>
<section><div class="row"><h2>${E(c.by)}</h2><span class="${st[1]}">${st[0]}</span><span class="sp"></span>${Bi('nopen', 'Open on GitHub', c.id, '', P.out)}</div><p class="mut">${c.path ? `<code>${E(c.path)}:${c.line}</code> in ${c.repo} #${d.prs[c.repo] || ''}${c.outdated ? '. The code changed after this comment' : ''}` : `About the whole PR, ${c.repo} #${d.prs[c.repo] || ''}`}</p>
${c.path && c.was ? `<div class="diff"><div><i>${c.line}</i>${E(c.was)}</div></div>` : ''}<div class="quote">${E(c.body)}</div>${c.replies.map(r => `<div class="quote reply"><b>${E(r.by == S.gh.user ? 'You' : r.by)}</b><br>${E(r.body)}</div>`).join('')}
${
  c.status == 'resolved'
    ? '<p class="ok">This conversation is resolved on GitHub.</p>'
    : `${
        off
          ? `<div class="job"><span class="spin"></span>${t.claude == 'asks' ? 'Claude asks for permission in the terminal' : 'Claude is working'}</div>`
          : `<div class="row nk">${Bi('nfix', asked(c) ? 'Ask Claude to change it again' : 'Ask Claude to make this change', c.id, asked(c) || done ? '' : 'p', P.spark, d.approved ? '' : 'disabled title="Approve the plan first"')}${Bi('nwrite', 'Ask Claude for a reply only', c.id, '', P.chat)}</div><label class="f" for="nx">Anything Claude should know? (optional)<input type="text" id="nx" data-k="${E(c.id)}" value="${E(m.notes?.[c.id] || '')}" placeholder="For example: do it, but keep the old name"></label>`
      }${asked(c) && !off ? '<p class="mut">After the change: look at it in Changes, commit, push it yourself, then send the reply.</p>' : ''}
<label class="f" for="nreply" style="margin-top:14px">Your reply<textarea id="nreply" data-k="${E(c.id)}" rows="4" placeholder="Write a reply, or let Claude prepare one">${E(c.draft)}</textarea></label>
<div class="row" style="margin-top:12px">${Bi('nfill', 'Fill reply on PR', c.id, '', P.fill, c.draft.trim() ? '' : 'disabled')}${Bi('ncopy', 'Copy reply', c.id, '', P.copy, c.draft.trim() ? '' : 'disabled')}${Bi('ndone', c.status == 'done' ? 'Reopen' : 'Mark as done', c.id, 'q', c.status == 'done' ? P.undo : P.check)}</div><p class="mut">The reply is filled in on GitHub in Chrome. You check it and post it yourself.</p>`
}</section></div>`;
}

const askNotes = async (ids, value) => {
  const t = Task(),
    m = mem(t.name),
    text = ids.length == 1 ? m.notes?.[ids[0]] || '' : '';
  if (await cmdTell('dev-pr-ask', { ids, text, value }, false)) {
    if (m.notes) delete m.notes[ids[0]];
    toast(value ? 'Claude is working on it. It also prepares a reply' : 'Claude is writing a reply');
    draw();
  }
};

// Typing a reply saves it, and Claude's own version does not replace it on the screen meanwhile.
document.addEventListener('input', e => {
  const x = e.target,
    t = S && U.page == 'dev' && Task();
  if (!t) return;
  if (x.id == 'nx') (mem(t.name).notes ??= {})[x.dataset.k] = x.value;
  if (x.id != 'nreply') return;
  const c = t.comments.find(c => c.id == x.dataset.k),
    text = x.value;
  if (!c) return;
  c.draft = text;
  for (const a of ['nfill', 'ncopy']) $(`[data-a=${a}]`).disabled = !text.trim();
  later('note' + c.id, () => post('dev-pr-draft', { review: t.name, id: c.id, text }));
});

Object.assign(A, {
  note(v) {
    flush();
    mem(Task().name).note1 = v;
    document.activeElement?.blur(); // the boxes keep their id for every comment
    draw();
  },
  nload() {
    onT('dev-pr-load');
  },
  nfix(v) {
    askNotes([v], true);
  },
  nwrite(v) {
    askNotes([v], false);
  },
  nall() {
    askNotes(
      openNotes(Task())
        .filter(c => !asked(c))
        .map(c => c.id),
      true,
    );
  },
  nfill(v) {
    onT('dev-pr-fill', { id: v }, 'Opening the comment in Chrome. The reply is copied too');
  },
  ncopy(v) {
    act('copy', { text: Task().comments.find(c => c.id == v).draft }, 'Reply copied');
  },
  ndone(v) {
    onT('dev-pr-done', { id: v, value: Task().comments.find(c => c.id == v).status != 'done' });
  },
  nopen(v) {
    onT('dev-pr-open', { id: v });
  },
});
