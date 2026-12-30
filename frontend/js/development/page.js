'use strict';
// The Development page.

const TABS2 = t => {
  const b = S.bots[t.dev.branch],
    bad = b && fresh(b, headsT(t)) ? botBad(b).length : 0,
    on = b && botBusy(b),
    q = asking(t) ? unanswered(t) : 0;
  return [
    ['task', 'Task'],
    ['plan', 'Plan' + (q ? ` (${q})` : '')],
    ['terminal', 'Terminal' + (working2(t) ? ' ' + dot('Claude is working') : '')],
    ['changes', `Changes (${openFiles(t).length})`],
    ['tests', 'Tests' + (t.dev.tests?.state == 'running' ? ' ' + dot('Running') : badTests(t) ? ` (${badTests(t)} failed)` : '')],
    ['self', 'Self review' + (openFinds(t) ? ` (${openFinds(t)})` : '')],
    ['server', 'Server' + (t.server == 'running' ? ' ' + dot('Running') : '')],
    ['commits', `Commits (${commitsOf(t).length})`],
    ['pr', 'PR comments' + (openNotes(t).length ? ` (${openNotes(t).length})` : '')],
    ['bot', 'Runbot' + (bad ? ` (${bad} failed)` : on ? ' ' + dot('Testing') : '')],
  ];
};

function devPage() {
  const t = Task();
  if (!t)
    return `<main class="full"><div class="empty"><h1>Start your first task</h1><p class="mut">Paste a task, a spec or a bug report. Claude asks its questions, makes a plan and writes the code in its own folder. Your own checkouts stay as they are.</p>${makingAlone('dev')}<div class="row">${Bi('dnew', 'New task', '', 'p', P.plus, S.job ? 'disabled' : '')}</div></div></main>`;
  const n = next(t),
    m = mem(t.name),
    tab = devTab(t),
    d = t.dev,
    b = behind(t),
    busy = working2(t) || t.job,
    conf = Object.entries(d.conflict);
  return `<aside>${Bi('dnew', 'New task', '', 'p', P.plus, S.job ? 'disabled' : '')}<input type="text" id="dq" aria-label="Search tasks" placeholder="Search tasks" value="${E(U.dq || '')}"><div class="list">${devList()}</div></aside><main>
<div class="row hd"><div><h1>${E(d.title)}</h1><p class="mut" style="margin-top:6px">Target ${E(t.base)}. ${scanOf(t).some(([, s]) => s.branch) ? 'Branch' : 'Branch at the first commit:'} <code>${E(d.branch)}</code></p></div>${B('runbot', ic(I.bot) + 'Open Runbot')}${Bi('drebase', 'Fetch and rebase' + (b ? ` <span class="cnt">${b} new</span>` : ''), '', '', I.rebase, `title="Gets the latest ${E(t.base)} and puts your work on top of it. Changes you have not committed are kept." ${busy ? 'disabled' : ''}`)}${Bi('dedit', 'Open editor', '', '', CODE, `title="Opens this task in ${E(edName())}"`)}${Bi('ddel', '', t.name, 'ic', P.bin, 'title="Delete this task, keep its branch" aria-label="Delete this task, keep its branch"')}</div>
${working(t.job || pageJob())}${conf.map(([r, l]) => `<div class="new"><p><b>${r} has conflicts with ${E(t.bases[r])}.</b><br>${l.map(E).join(', ')}</p>${B('term', 'Solve in terminal', r)}${Bi('dsettled', 'I finished the rebase', r, '', P.check)}${Bi('dabort', 'Cancel the rebase', r, '', P.x)}</div>`).join('')}
${conf.length || t.job ? '' : `<div class="new" role="status"><p><b>${E(n[0])}</b><br>${E(n[1])}</p>${tab == n[3] ? '' : Bi('dtab', n[2], n[3], 'p', P.next)}</div>`}
<div class="repos">${t.trees
    .map(r => {
      const s = t.scan?.[r],
        on = s?.touched;
      return `<details class="pill ${on ? (s.behind || s.rebasing ? 'behind' : '') : 'none'} ${clashes(t).includes(r) ? 'clash' : ''}" name="rm" id="dd-${r}"><summary>${on ? '<i></i>' : ''}<b>${r}</b><span>${!s ? 'Looking' : s.rebasing ? 'Rebase not finished' : s.err ? 'Cannot be read' : on ? plural(on, 'file') + ' changed' : 'No changes'}</span>${clashChip(t, r)}${icon(CHEV)}</summary><div class="menu"><code>${s?.err ? E(s.err) : s?.branch ? 'Branch ' + E(s.branch) : `On ${E(t.bases[r])}. No branch here yet. WorkLens asks you before it makes one.`}</code>${clashMenu(t, r)}${s?.branch ? B('runbot', 'Open Runbot', r) + B('rblink', 'Set Runbot link', r) : ''}${B('term', 'Terminal', r)}</div></details>`;
    })
    .join('')}</div>
<div class="bar"><nav aria-label="Task">${TABS2(t)
    .map(x => B('dtab', x[1], x[0], '', cur(tab == x[0])))
    .join('')}</nav></div>${devTabs[tab](t, m)}</main>`;
}

Object.assign(A, {
  dtab(v) {
    mem(Task().name).tab = v;
    U.log = '';
    if (v == 'server') dbs();
    draw();
  },
  drebase() {
    onT('dev-rebase');
  },
  dsettled(v) {
    onT('dev-settle', { repo: v });
  },
  dabort(v) {
    onT('dev-settle', { repo: v, value: true }, 'Rebase cancelled');
  },
  ddel(v) {
    const t = S.tasks.find(t => t.name == v),
      n = openFiles(t).length,
      l = scanOf(t).filter(([, s]) => s.branch && (s.commits.length || t.dev.mine)),
      k = l.reduce((n, [, s]) => n + s.commits.length, 0),
      run = [isOn(t.server) && 'the server', t.dev.tests?.state == 'running' && 'the tests', claudeOpen(t) && 'Claude'].filter(Boolean).join(' and ');
    U.ddel = v;
    dlg(
      `<h2>Delete "${E(t.dev.title)}"?</h2>${n ? `<div class="new" style="margin:0 0 14px"><p><b>${plural(n, 'changed file')} not committed.</b><br>The branch does not have these changes, so they would be lost.</p>${Bi('ddelsee', 'See the changes', v, '', P.diff)}</div>` : ''}<div class="kd"><div><h3 class="ok">Stays</h3>${l.length ? `<p>The branch with ${plural(k, 'commit')}, in ${l.map(x => x[0]).join(' and ')}:</p><code>${E(t.dev.branch)}</code>` : '<p>Nothing. There are no commits on a branch yet.</p>'}</div><div><h3 class="bad">Is deleted</h3><ul><li>The folder of this task, in every repository</li><li>Databases and filestores that WorkLens made for it</li><li>Screenshots, files and outputs</li><li>The task text, the plan and the conversation with Claude</li></ul></div></div>${run ? `<p style="margin-top:12px">WorkLens stops ${run} first.</p>` : ''}${l.length ? '<p class="mut" style="margin-top:12px">To continue later, press New task and choose "A branch I already have".</p>' : ''}${ERR}${buttons('ddelok', n ? 'Delete and lose the changes' : 'Delete task', n)}`,
    );
  },
  ddelsee(v) {
    A.close();
    U.dw = v;
    mem(v).tab = 'changes';
    draw();
  },
  // force only for the loss you were told about
  async ddelok(n) {
    const v = U.ddel,
      t = S.tasks.find(t => t.name == v),
      b = commitsOf(t).length;
    try {
      await post('remove', { review: v, force: +n > 0, dropDB: true });
      A.close();
      delete D[v];
      dropTerms(v);
      toast(b ? `Deleted. The branch ${t.dev.branch} is still there` : 'Deleted');
      refresh();
    } catch (e) {
      if (/^unsaved:/.test(e.message)) {
        await refresh();
        A.ddel(v);
        toast('There are changes that are not committed');
      } else formErr(e);
    }
  },
});
