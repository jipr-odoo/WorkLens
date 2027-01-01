'use strict';
// The tabs of a task.

const fileUrl = (t, n) => `/files/${encodeURIComponent(t.name)}/${encodeURIComponent(n)}`;

const atts = (l, url) =>
  l
    .map(
      (a, i) =>
        `<div class="att">${url(a) ? `<img src="${url(a)}" alt="">` : icon(P.diff)}<span><b>${E(a.name)}</b></span>${Bi('attdel', '', i, 'q', P.x, `aria-label="Remove ${E(a.name)}" title="Remove"`)}</div>`,
    )
    .join('');

const dropBox = h =>
  `<div class="drop"><div class="atts">${h}</div><div class="row">${Bi('attadd', 'Add files', '', '', P.folder)}<span class="mut">or paste a photo or screenshot with Ctrl+V, or drop files here</span></div></div>`;

const devTabs = {
  task: t => `<div class="pane"><label class="f" for="dspec">What should be built or fixed<textarea id="dspec" rows="6">${E(t.dev.spec)}</textarea></label><p style="font-weight:500;font-size:14px;margin:14px 0 4px">Screenshots and files</p>${dropBox(atts(t.dev.files, a => (a.kind == 'image' ? fileUrl(t, a.name) : '')))}<label class="f" for="dextra" style="margin-top:14px">Extra instructions for Claude (optional)<textarea id="dextra" rows="3" placeholder="For example: keep the change small, do not touch pos_restaurant">${E(t.extra)}</textarea></label>${t.dev.approved ? '<p class="mut" style="margin-top:10px">Claude already has the task. If you change something here, tell Claude about it in the terminal.</p>' : `<div class="row" style="margin-top:12px">${Bi('dplan', t.dev.plan.length || t.dev.questions.length ? 'Read the task again and make a new plan' : 'Make the plan', '', '', P.spark, working2(t) ? 'disabled' : '')}</div>`}
<h2 style="margin:22px 0 4px">Skills Claude uses</h2><p class="mut">Found on this computer. Tick the ones for this task. Set the defaults for new tasks in Skills, with Edit.</p>${pickSkills(t.dev.skills, 'skills', k => (!isCheck(k) || /guideline/.test(k.name) ? 1 : 0))}</div>`,
  plan: (t, m) => {
    const d = t.dev,
      w = working2(t),
      closed = d.sent || d.approved;
    return `<div class="pane">${
      d.questions.length
        ? `<h2>Questions from Claude</h2>${d.questions
            .map((q, i) => {
              const own = (q.answer && !q.options.includes(q.answer)) || m.own[i];
              return `<div class="qq"><h3>${E(q.question)}</h3><p class="mut">${E(q.why)}</p><div class="row">${q.options.map((o, j) => Bi('dans', E(o), i + ':' + j, '', '', `aria-pressed="${q.answer == o && !m.own[i]}" ${closed ? 'disabled' : ''}`)).join('')}${closed ? (own ? `<b>${E(q.answer)}</b>` : '') : Bi('down', 'Something else', i, 'q', P.fill, `aria-pressed="${!!own}"`)}</div>${own && !closed ? `<label class="f" for="own-${i}" style="margin-top:10px">Your answer<input type="text" id="own-${i}" data-own="${i}" value="${E(q.options.includes(q.answer) ? '' : q.answer)}"></label>` : ''}</div>`;
            })
            .join(
              '',
            )}${closed ? '' : `<div class="row" style="margin-top:14px">${Bi('dsend', 'Send the answers', '', 'p', P.send, unanswered(t) || w ? 'disabled' : '')}${unanswered(t) ? `<span class="mut">${plural(unanswered(t), 'question')} left</span>` : ''}</div>`}`
        : ''
    }
<h2 style="margin-top:${d.questions.length ? 24 : 0}px">Plan</h2>${d.plan.length ? `<ol class="steps">${d.plan.map(p => `<li>${E(p)}</li>`).join('')}</ol>${d.approved ? '<p class="ok"><b>Approved by you</b></p>' : `<label class="f" for="planask">Something to change in the plan? (optional)<textarea id="planask" rows="2">${E(m.note)}</textarea></label><div class="row" style="margin-top:12px">${Bi('dapprove', 'Approve and start coding', '', 'p', P.check, w ? 'disabled' : '')}${Bi('dreplan', 'Ask for a new plan', '', '', P.spark, w ? 'disabled' : '')}</div>`}` : `<p class="mut" style="margin:6px 0 12px">${d.approved ? 'This task has no plan, because it started from a branch you already had.' : w ? 'Claude is reading the task and the code. The plan appears here.' : asking(t) ? 'Claude makes the plan when all questions are answered.' : 'Claude reads the task and the code, asks what is not clear, and makes a plan.'}</p>${d.approved || w || asking(t) ? '' : Bi('dplan', 'Make the plan', '', 'p', P.spark)}`}</div>`;
  },
  terminal(t) {
    const k = termKind(t),
      on = claudeOpen(t);
    return `<div class="row">${termTabs(t)}${k == 'claude' ? shieldTag(t, `<span class="shield">Sandbox: ${t.dev.approved ? "can change only this task's code. No commit, no push, no other files." : 'can only read the code until you approve the plan.'}</span>`) : '<span class="mut">Your own terminal in this folder</span>'}<span class="sp"></span>${k == 'claude' ? (on ? Bi('dstop', t.login ? 'Cancel' : 'Stop Claude', '', '', P.stop) : Bi('dclaude', t.dev.session ? 'Continue with Claude' : 'Start Claude', '', 'p', P.play)) : B('ext', 'Open in GNOME Terminal')}</div>${k == 'claude' && !t.claude ? '<p class="mut" style="margin-top:14px">Claude is not open for this task. It continues the same conversation when you start it again.</p>' : loginLine(t) + '<div class="xt" data-keep="term"></div>'}`;
  },
  changes(t, m) {
    const l = openFiles(t);
    if (!l.length)
      return commitsOf(t).length
        ? none(
            'Everything is committed',
            'New changes appear here when Claude or you edit something in this task.',
            Bi('dtab', 'See the commits', 'commits', '', P.next),
          )
        : none('No changes yet', 'Files appear here as soon as Claude or you change something in this task.');
    loadDev(t);
    const key = f => f.repo + '/' + f.path,
      f = l.find(x => key(x) == m.file) || l[0],
      full = m.diff?.files?.find(x => key(x) == key(f)),
      rs = t.trees.filter(r => l.some(x => x.repo == r)),
      can = rs.filter(r => !t.scan[r].rebasing),
      sum = x => {
        const y = m.diff?.files?.find(y => key(y) == key(x));
        return y ? ` <span class="ok">+${y.add}</span> <span class="bad">-${y.del}</span>` : '';
      },
      off = working2(t);
    const at = m.line,
      row = full?.hunks.flatMap(h => h.lines).find(x => at && (x.n || 0) == at[0] && (x.o || 0) == at[1]);
    const body = !full
      ? m.diff?.err
        ? `<div class="note"><p class="bad">${E(m.diff.err)}</p></div>`
        : '<div class="job"><span class="spin"></span>Reading the changes</div>'
      : full.kind == 'binary'
        ? '<div class="note"><p>Binary file</p></div>'
        : full.hunks
            .map(
              h =>
                `<div class="hh">Line ${h.lines[0]?.n || h.lines[0]?.o || ''} ${E(h.title)}</div>` +
                h.lines
                  .map(
                    x =>
                      `<div class="${x.k} ln ${row == x ? 'sel' : ''}" data-a="dline" data-v="${x.n}:${x.o}" role="button" tabindex="0" aria-pressed="${row == x}" title="Click to give an instruction for this line"><u>${x.n || ''}</u><span class="${x.k}">${x.k == 'a' ? '+' : x.k == 'd' ? '-' : ' '} ${hl(x.t)}</span></div>`,
                  )
                  .join(''),
            )
            .join('') +
            (full.cut ? `<div class="note"><p>This file is long, so only its first part is shown.</p>${B('dwhole', 'Show all of it', key(f))}</div>` : '') ||
          '<div class="note"><p>Only the file\'s rights changed, or it is empty.</p></div>';
    return `<p class="mut" style="margin-bottom:10px">Changes from Claude and from your editor show up here by themselves.</p><div class="find dv"><div class="fl">${rs
      .map(
        r =>
          `<h3>${r}</h3>` +
          l
            .filter(x => x.repo == r)
            .map(
              x =>
                `<div class="fr">${Bi('dfile', `${E(base1(x.path))}${sum(x)}`, key(x), '', '', cur(x == f) + ` title="${E(x.path)}"`)}${Bi('dundo', '', key(x), 'tr', P.bin, `title="Remove all changes in this file" aria-label="Remove all changes in ${E(base1(x.path))}" ${off ? 'disabled' : ''}`)}</div>`,
            )
            .join(''),
      )
      .join(
        '',
      )}</div><section><div class="pf"><div class="row"><code>${E(f.path)}</code><span class="sp"></span><span class="mut">${{ new: 'New', deleted: 'Deleted' }[f.kind] || 'Changed'}</span>${f.kind == 'deleted' ? '' : Bi('dedfile', 'Open file', key(f), '', P.out, `title="Open this file in ${E(edName())}"`)}</div><div class="pd one">${body}</div></div>
<div class="qk">${off ? `<div class="job"><span class="spin"></span><span>${t.claude == 'asks' ? 'Claude asks for permission in the terminal' : 'Claude is working' + (m.said ? ': ' + E(m.said) : '')}</span></div>` : `<label class="f" for="dask">${row ? 'Tell Claude what to change at this line' : 'Tell Claude what to change in this file'}</label>${row ? `<div class="row on1"><code>${E(row.t.trim())}</code>${Bi('dline', 'Whole file', at.join(':'), 'q', P.x)}</div>` : ''}<div class="row qr"><input type="text" id="dask" data-k="${E(key(f))}" value="${E(m.asks[key(f)] || '')}" placeholder="For example: use the same icon as the kitchen screen">${Bi('dsay', 'Send', key(f), 'p', P.send)}</div><p class="mut">Click a line above to point Claude to it.</p>`}</div></section></div>
<div class="qq cm"><div class="row" style="margin:0"><h2>Commit</h2><span class="sp"></span>${can.length > 1 && !off ? Bi('dcommit', `Commit all ${can.length} repositories`, 'all', '', P.check) : ''}</div>${can.length < rs.length ? `<p class="mut">Finish or cancel the rebase first in ${rs.filter(r => !can.includes(r)).join(' and ')}.</p>` : ''}<div class="crs ${can.length == 1 ? 'one' : ''}">${can.map(r => box(t, m, r, l.filter(x => x.repo == r).length)).join('')}</div></div>`;
  },
  tests(t) {
    const x = t.dev.tests,
      bad = badTests(t),
      run = x?.state == 'running',
      any = touched(t).length;
    if (!x)
      return none(
        'No tests run yet',
        "WorkLens runs only the tests of the modules you changed, on a separate database for this task's tests. The first run installs the modules and takes a while.",
        Bi('dtests', 'Run tests', '', 'p', P.play, any ? '' : 'disabled'),
      );
    return `<div class="pane"><div class="row"><h2>${run ? 'Tests are running' : x.state == 'stopped' ? 'You stopped the tests' : x.state == 'failed' ? 'Odoo could not run the tests' : bad ? `${bad} of ${x.total} tests failed` : x.total ? `All ${x.total} tests passed` : 'These modules have no tests'}</h2><span class="sp"></span>${run ? Bi('dtstop', 'Stop', '', '', P.stop) : Bi('dtests', 'Run again', '', bad ? '' : 'p', P.play)}${bad && !run ? Bi('dtfix', 'Ask Claude to fix', '', 'p', P.spark, working2(t) ? 'disabled' : '') : ''}</div><p class="mut" style="margin:6px 0 8px">Modules: ${x.mods.map(E).join(', ')}. ${run ? 'Started' : 'Finished'} at ${time(x.at)}.</p>${x.error ? `<p><code class="bad">${E(x.error)}</code></p>` : ''}${x.items.map(i => `<div class="sk ts"><b class="${i.ok ? 'ok' : 'bad'}">${i.ok ? 'Passed' : 'Failed'}</b><span>${E(i.name)}${i.err ? `<br><code class="bad">${E(i.err)}</code>` : ''}</span></div>`).join('')}<div class="term log" id="log">${E(U.log || 'The log appears here while the tests run.')}</div><p class="mut" style="margin-top:12px">Upgrade scripts have no tests here.</p></div>`;
  },
  self(t) {
    const d = t.dev,
      n = openFinds(t),
      any = touched(t).length,
      no = !any || !d.checks.length || working2(t),
      ran = t.loaded && d.checked.length;
    return `<div class="pane"><div class="row"><h2>${working2(t) && d.checked.length && !t.loaded ? 'Claude is reviewing your changes' : !ran ? 'Review your own code first' : n ? plural(n, 'open finding') : 'No open findings'}</h2><span class="sp"></span>${Bi('dself', ran ? 'Run again' : 'Run self review', '', n ? '' : 'p', P.spark, no ? 'disabled' : '')}</div>
<p class="mut" style="margin:6px 0 4px">${!any ? 'There are no changes to review yet.' : ran ? 'Checked with ' + d.checked.map(E).join(', ') + '.' : 'Checks all changes of this task, so you can fix problems before a reviewer sees them.'}</p>
${t.findings
  .filter(f => f.status == 'open')
  .map(
    f =>
      `<div class="qq"><h3>${fno(f)} <span class="${SEV[f.severity]}">${E(f.severity)}</span> ${E(f.title)}</h3><p class="mut"><code>${E(f.repo + '/' + f.path)}:${f.line}</code></p><p class="md" style="margin:6px 0 4px">${E(f.comment)}</p><p class="mut">Found by ${E(f.skill || 'Claude')}</p><div class="row">${Bi('dfix', 'Ask Claude to fix', f.id, 'p', P.spark, working2(t) ? 'disabled' : '')}${Bi('dskip', 'Skip', f.id, '', P.x)}${Bi('dedat', 'Open file', f.id, '', P.out)}</div></div>`,
  )
  .join('')}
<h2 style="margin:24px 0 2px">Skills for the review</h2><p class="mut">${d.checks.length ? 'Found on this computer. Tick one or more. Set the defaults for new tasks in Skills, with Edit.' : '<span class="bad">Tick at least one skill to run the review.</span>'}</p>${pickSkills(d.checks, 'checks', k => (/(^|-)review$/.test(k.name) ? 4 : isCheck(k) ? 2 : 0) + (k.own ? 1 : 0))}</div>`;
  },
  server: t => serverTab(t),
  commits(t) {
    const l = scanOf(t).filter(([, s]) => s.commits.length);
    if (!l.length) return none('No commits yet', 'Commit your changes in the Changes tab first.', Bi('dtab', 'See the changes', 'changes', 'p', P.next));
    const off = working2(t) || t.job ? 'disabled' : '';
    return `<div class="pane"><h2>Commits on this branch</h2>${l
      .map(
        ([r, s]) =>
          `<h3 style="margin-top:16px">${r}</h3>` +
          [...s.commits]
            .reverse()
            .map(
              (c, i) =>
                `<details class="cl" id="c-${c.sha}"><summary><code>${sha7(c.sha)}</code><span>${E(title1(c))}</span><span class="mut">${c.pushed ? 'On GitHub' : 'Not pushed'}</span></summary><div class="diff" style="padding:10px 0">${c.msg
                  .split('\n')
                  .map(x => `<div>${E(x) || ' '}</div>`)
                  .join(
                    '',
                  )}</div><div class="row" style="margin-bottom:12px">${Bi('dmsg', 'Change message', r + ':' + c.sha, '', P.fill, off)}${i < s.commits.length - 1 ? Bi('dmerge', 'Merge into the commit before', r + ':' + c.sha, '', I.pr, off) : ''}</div></details>`,
            )
            .join(''),
      )
      .join('')}
<h2 style="margin-top:22px">Send it to GitHub yourself</h2><p class="mut">WorkLens only reads from GitHub. Run this in your own terminal, then open the page to create the PR.</p>${l
      .map(([r, s]) => {
        const all = !s.force && s.commits.every(c => c.pushed);
        return `<div class="sk" style="grid-template-columns:110px minmax(0,1fr) auto"><b>${r}</b><span>${all ? '<span class="ok">Everything is pushed</span>' : !s.branch ? '<span class="warn">These commits are not on a branch yet. Commit something here, or make the branch in the terminal.</span>' : `<code>${E(s.push)}</code>${s.foreign ? '<br><span class="bad">The branch on GitHub has commits that are not on this computer, so somebody else pushed to it. Look at them before you push.</span>' : s.force ? '<br><span class="warn">Force push, because you changed a commit that is already on GitHub. It stops if somebody else pushed to this branch.</span>' : ''}`}</span><div class="row">${all || !s.branch ? '' : Bi('dcopy', 'Copy', s.push, '', P.copy)}${s.branch ? Bi('dprpage', 'New PR page', r, '', I.pr) : ''}</div></div>`;
      })
      .join(
        '',
      )}<div class="row" style="margin-top:14px">${B('runbot', ic(I.bot) + 'Open Runbot')}${Bi('dtoreview', 'Add the PR to Reviews', '', '', P.look)}</div></div>`;
  },
  pr: t => notesTab(t),
  bot: t => (!S.settings.runbotApi ? botOff() : `<div class="pane wide">${botView(t.dev.branch, headsT(t), t.dev.bot, true)}</div>`),
};

// the lines of the changed files, read again when something in the folders changed
async function loadDev(t) {
  const m = mem(t.name),
    k = JSON.stringify(scanOf(t).map(([r, s]) => [r, s.head, s.sig]));
  if (m.diff?.k == k || m.loading) return;
  m.loading = true;
  let files = m.diff?.files,
    err;
  try {
    files = await get(diffUrl(t.name));
  } catch (e) {
    err = e.message;
  }
  m.loading = false;
  m.diff = { k, files, err };
  if (U.page == 'dev' && Task()?.name == t.name) draw();
}

setInterval(() => {
  if (S && U.page == 'dev' && Task() && document.visibilityState == 'visible') post('dev-look', { review: Task().name }).catch(() => {});
}, 3000);

Object.assign(A, {
  dplan() {
    cmdTell('dev-plan', {}, false);
  },
  dans(v) {
    const [i, j] = v.split(':'),
      q = Task().dev.questions[i];
    delete mem(Task().name).own[i];
    q.answer = q.options[j];
    draw();
    onT('dev-answer', { num: +i, text: q.answer });
  },
  down(v) {
    mem(Task().name).own[v] = true;
    draw();
    $('#own-' + v)?.focus();
  },
  dsend() {
    mem(Task().name).own = {};
    cmdTell('dev-answers', {}, false);
  },
  dapprove() {
    cmdTell('dev-approve');
  },
  async dreplan() {
    const m = mem(Task().name);
    if (await cmdTell('dev-replan', { text: m.note }, false)) {
      m.note = '';
      draw();
    }
  },
  dclaude() {
    cmdTell('dev-claude');
  },
  dstop() {
    onT('dev-stop');
  },
  dfile(v) {
    const m = mem(Task().name);
    m.file = v;
    m.line = null;
    draw();
  },
  dline(v) {
    const m = mem(Task().name),
      n = v.split(':').map(Number);
    m.line = m.line?.join(':') == v ? null : n;
    draw();
    $('#dask')?.focus();
  },
  async dwhole(v) {
    const [r, p] = splitKey(v),
      t = Task(),
      m = mem(t.name);
    try {
      const [n] = await get(diffUrl(t.name, r, p)),
        i = m.diff.files.findIndex(f => f.repo == r && f.path == p);
      if (n && i >= 0) {
        m.diff.files[i] = n;
        draw();
      }
    } catch (e) {
      toast(UPPER(e.message), true);
    }
  },
  async dsay(v) {
    const [repo, name] = splitKey(v),
      t = Task(),
      m = mem(t.name),
      text = (m.asks[v] || '').trim(),
      row =
        m.line &&
        m.diff?.files
          ?.find(f => f.repo + '/' + f.path == v)
          ?.hunks.flatMap(h => h.lines)
          .find(x => x.n == m.line[0] && x.o == m.line[1]);
    if (!text) {
      toast('Write what Claude should change');
      return $('#dask').focus();
    }
    if (await cmdTell('dev-ask', { repo, name, text, num: row?.n || row?.o || 0, key: row?.t || '' }, false)) {
      m.said = text;
      delete m.asks[v];
      m.line = null;
      draw();
    }
  },
  dundo(v) {
    const [r, p] = splitKey(v),
      f = openFiles(Task()).find(f => f.repo == r && f.path == p),
      was = commitsOf(Task()).some(c => c.repo == r);
    dlg(
      `<h2>Remove the changes in this file?</h2><p style="margin:6px 0"><code>${E(p)}</code></p><p style="margin:8px 0 14px">${f.kind == 'new' ? 'This is a new file, so it is deleted.' : was ? 'The file goes back to your last commit.' : `The file goes back to how it is in ${E(Task().bases[r])}.`} Changes from Claude and from you are both removed, and you cannot get them back.</p>${ERR}${buttons('dundook', 'Remove changes', v)}`,
    );
  },
  async dundook(v) {
    const [repo, name] = splitKey(v);
    try {
      await post('dev-discard', { review: Task().name, repo, name });
      mem(Task().name).line = null;
      A.close();
      toast(`Changes in ${base1(name)} removed`);
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  dtests() {
    U.log = '';
    onT('dev-tests');
  },
  dtstop() {
    onT('dev-tests-stop');
  },
  dtfix() {
    cmdTell('dev-tests-fix');
  },
  dself() {
    cmdTell('dev-self');
  },
  dfix(v) {
    cmdTell('dev-fix', { id: v });
  },
  dskip(v) {
    onT('dev-skip', { id: v });
  },
  dbotfix() {
    cmdTell('dev-bot-fix');
  },
  dcopy(v) {
    act('copy', { text: v }, 'Copied');
  },
  dprpage(v) {
    onT('dev-prpage', { repo: v }, 'Opening GitHub. You create the PR there yourself');
  },
  async dtoreview() {
    const f = (await onT('dev-findpr')) || {},
      b = Task().dev.branch;
    A.new();
    for (const r in f) if ($('#pr-' + r)) $('#pr-' + r).value = f[r];
    $('#nn').value = b.slice(0, 60) + '-review';
    if (!Object.keys(f).length) toast('Paste the PR link here');
  },
});
