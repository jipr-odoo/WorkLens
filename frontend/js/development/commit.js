'use strict';
// Commits: where changes go, their messages, and permission for a new branch.

// where the changes of a repository go: 'new', or one of its commits. The last commit is the default
const goal = (t, m, r) => {
  const l = t.scan[r].commits;
  return m.to[r] == 'new' || !l.length ? null : l.find(c => c.sha == m.to[r]) || l[l.length - 1];
};

const msgOf = (t, m, r) => m.msgs[r] ?? goal(t, m, r)?.msg ?? '';

const hint = (t, m, r) => {
  const c = goal(t, m, r);
  return !c
    ? t.scan[r].commits.length
      ? 'Makes a separate commit after the others.'
      : t.scan[r].branch
        ? ''
        : 'WorkLens asks you before it makes the branch.'
    : (msgOf(t, m, r).trim() == c.msg ? 'The message stays as it is.' : 'The message changes too.') +
        (c.pushed ? ' This commit is already on GitHub, so the next push must be a force push.' : '');
};

function box(t, m, r, n) {
  const l = t.scan[r].commits,
    c = goal(t, m, r),
    off = working2(t) || t.job;
  return `<div class="cr"><div class="row"><h3>${r}</h3><span class="mut">${plural(n, 'changed file')}</span><span class="sp"></span>${Bi('dwrite', 'Write with Claude', r, 'q', P.spark, 'title="Claude writes the commit message from your changes" ' + (off ? 'disabled' : ''))}</div>
${
  l.length
    ? `<label class="f to" for="to-${r}">Put the changes in<select id="to-${r}" data-to="${r}">${[...l]
        .reverse()
        .map((x, i) => `<option value="${x.sha}" ${x == c ? 'selected' : ''}>${i ? 'Commit' : 'Last commit'} ${sha7(x.sha)}: ${E(title1(x))}</option>`)
        .join('')}<option value="new" ${c ? '' : 'selected'}>A new, separate commit</option></select></label>`
    : ''
}
<label class="f ms" for="msg-${r}">${c ? 'Message, change it if you want' : 'Commit message'}<textarea id="msg-${r}" data-msg="${r}" rows="5" placeholder="[FIX] point_of_sale: what this commit does">${E(msgOf(t, m, r))}</textarea></label>
<div class="row go">${Bi('dcommit', off ? 'Wait until Claude is done' : !c ? `Commit ${plural(n, 'file')}` : c == l[l.length - 1] ? 'Amend last commit' : `Add to commit ${sha7(c.sha)}`, r, 'p', P.check, off ? 'disabled' : '')}<span class="mut" id="hint-${r}">${hint(t, m, r)}</span></div></div>`;
}

const msgDlg = (h, p, msg, a, v, b) =>
  dlg(`<h2>${h}</h2>${p}<label class="f" for="cm">Commit message<textarea id="cm" rows="10">${E(msg)}</textarea></label>${ERR}${buttons(a, b, v)}`);

const splitKey = v => {
  const i = v.indexOf('/');
  return [v.slice(0, i), v.slice(i + 1)];
};

const commitAt = v => {
  const [r, sha] = v.split(':'),
    l = Task().scan[r].commits,
    i = l.findIndex(c => c.sha == sha);
  return [r, l[i], l[i - 1]];
};

async function sendCommit(l, branch) {
  const t = Task(),
    m = mem(t.name);
  await flush();
  const r = await post('dev-commit', { review: t.name, commits: l, name: branch || '' });
  if (r.ask) {
    // permission first
    m.pending = l;
    const many = r.ask.length > 1;
    return dlg(
      `<h2>Create this branch?</h2><p style="margin:6px 0 12px">${r.ask.join(' and ')} ${many ? 'have' : 'has'} no branch for this task yet. WorkLens makes it on this computer, puts the commit on it and does not push it.</p><label class="f" for="bname">Branch name<input type="text" id="bname" value="${E(r.branch)}" ${r.fixed ? 'readonly' : ''} spellcheck="false"></label><p class="mut" style="margin-top:8px">${r.fixed ? 'The same name as in the other repository, so Runbot tests them together.' : 'You can change it now. All repositories of this task use the same name.'}</p>${ERR}${buttons('dbranchok', 'Create branch and commit')}`,
    );
  }
  for (const c of l) {
    delete m.msgs[c.repo];
    delete m.to[c.repo];
  }
  m.file = '';
  m.line = null;
  if ($('#dlg').open) A.close();
  await refresh();
  if (!openFiles(Task()).length) m.tab = 'commits';
  draw();
  toast(l.map(c => `${c.repo}: ${c.to == 'new' ? 'new commit' : 'added to "' + c.text.split('\n')[0] + '"'}`).join('. '));
}

Object.assign(A, {
  async dcommit(v) {
    const t = Task(),
      m = mem(t.name),
      rs =
        v == 'all'
          ? scanOf(t)
              .filter(([, s]) => s.files.length && !s.rebasing)
              .map(x => x[0])
          : [v],
      e = rs.find(r => !msgOf(t, m, r).trim());
    if (e) {
      toast(`Write a commit message for ${e} first`);
      return $('#msg-' + e).focus();
    }
    try {
      await sendCommit(rs.map(r => ({ repo: r, to: goal(t, m, r)?.sha || 'new', text: msgOf(t, m, r) })));
    } catch (e) {
      toast(UPPER(e.message), true);
    }
  },
  async dbranchok() {
    const n = $('#bname').value.trim();
    if (!n) return formErr(Error('Write the branch name'));
    try {
      await sendCommit(mem(Task().name).pending, n);
    } catch (e) {
      if ($('#dlg').open) formErr(e);
      else toast(UPPER(e.message), true);
    }
  },
  dwrite(r) {
    const t = Task(),
      m = mem(t.name);
    cmdTell('dev-message', { commits: [{ repo: r, to: goal(t, m, r)?.sha || 'new', text: '' }] }, false).then(
      ok => ok && ((m.said = 'Writing the commit message'), toast('Claude writes the message. It appears here.')),
    );
  },
  dmsg(v) {
    const [, c] = commitAt(v);
    msgDlg(
      'Change the commit message',
      c.pushed ? '<p class="warn" style="margin-bottom:10px">This commit is already on GitHub, so the next push must be a force push.</p>' : '',
      c.msg,
      'dmsgok',
      v,
      'Save message',
    );
  },
  async dmsgok(v) {
    const [repo, id] = v.split(':');
    try {
      await post('dev-reword', { review: Task().name, repo, id, text: $('#cm').value });
      A.close();
      toast('Message changed');
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  dmerge(v) {
    const [, c, b] = commitAt(v);
    msgDlg(
      'Merge two commits',
      `<p style="margin-bottom:10px">The code of <b>${E(title1(c))}</b> goes into <b>${E(title1(b))}</b>. One commit is left, with this message:</p>${b.pushed ? '<p class="warn" style="margin-bottom:10px">It is already on GitHub, so the next push must be a force push.</p>' : ''}`,
      b.msg,
      'dmergeok',
      v,
      'Merge',
    );
  },
  async dmergeok(v) {
    const [repo, id] = v.split(':');
    try {
      await post('dev-reword', { review: Task().name, repo, id, text: $('#cm').value, value: true });
      A.close();
      toast('Merged into one commit');
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
});
