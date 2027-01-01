'use strict';
// Tasks: what they need from you, and the list on the left.

const Task = () => S.tasks.find(t => t.name == U.dw) || S.tasks[0];

const onT = (action, more, ok) => act(action, { review: Task().name, ...more }, ok);

const scanOf = t => t.trees.map(r => [r, t.scan?.[r]]).filter(x => x[1]);

const openFiles = t => scanOf(t).flatMap(([r, s]) => s.files.map(f => ({ ...f, repo: r })));

const commitsOf = t => scanOf(t).flatMap(([r, s]) => s.commits.map(c => ({ ...c, repo: r })));

const working2 = t => t.claude == 'running' || t.claude == 'asks';

const unanswered = t => (t.dev.sent ? 0 : t.dev.questions.filter(q => !q.answer).length);

const asking = t => !t.dev.sent && t.dev.questions.length > 0 && !t.dev.approved;

const badTests = t => (t.dev.tests ? t.dev.tests.items.filter(x => !x.ok).length + (t.dev.tests.state == 'failed' ? 1 : 0) : 0);

const openFinds = t => t.findings.filter(f => f.status == 'open').length;

const base1 = f => f.split('/').pop();

const title1 = c => c.msg.split('\n')[0];

const sha7 = s => s.slice(0, 7);

const behind = t => scanOf(t).reduce((n, [, s]) => n + s.behind, 0);

const pushedAll = t =>
  scanOf(t)
    .filter(([, s]) => s.commits.length)
    .every(([, s]) => !s.force && s.commits.every(c => c.pushed));

const headsT = t =>
  Object.fromEntries(
    scanOf(t)
      .filter(([, s]) => s.commits.length)
      .map(([r, s]) => [r, s.head]),
  );

const lightT = t => light(commitsOf(t).length ? [[S.bots[t.dev.branch], headsT(t)]] : [], t.dev.bot.off);

// [text, detail, button, tab]
function next(t) {
  const d = t.dev,
    n = openFiles(t).length,
    b = S.bots[d.branch],
    now = commitsOf(t).length && fresh(b, headsT(t)) && S.settings.runbotApi;
  if (!t.scan) return ['Looking at the folders of this task.', 'This takes a moment after the start.', 'See the task', 'task'];
  if (t.login) return ['Sign in to Claude to continue.', 'Your task goes on by itself after that.', 'Open terminal', 'terminal'];
  if (t.claude == 'asks') return ['Claude asks for your permission.', 'Answer it in the terminal.', 'Open terminal', 'terminal'];
  if (t.claude == 'running')
    return [
      d.approved ? 'Claude is working on it.' : d.plan.length || !d.sent ? 'Claude is reading the task and the code.' : 'Claude is making the plan.',
      'You can follow it in the terminal and stop it at any time.',
      'Open terminal',
      'terminal',
    ];
  if (asking(t))
    return unanswered(t)
      ? [`Claude has ${plural(unanswered(t), 'question')} before it writes code.`, 'Your answers go into the plan.', 'Answer', 'plan']
      : ['All questions are answered.', 'Send the answers, then Claude makes the plan.', 'Send the answers', 'plan'];
  if (!d.approved)
    return d.plan.length
      ? ['The plan is ready.', 'Claude writes code only after you approve it.', 'Read the plan', 'plan']
      : ['There is no plan yet.', 'Claude reads the task and makes a plan first.', 'Make the plan', 'plan'];
  if (badTests(t))
    return [
      d.tests.state == 'failed' ? 'Odoo could not run the tests.' : `${plural(badTests(t), 'test')} failed.`,
      'Claude can look at the error and fix it.',
      'See the tests',
      'tests',
    ];
  if (openFinds(t)) return [`${plural(openFinds(t), 'finding')} in your own code.`, 'Fix them now, or skip them.', 'See the findings', 'self'];
  if (n)
    return [
      `${plural(n, 'changed file')} not committed yet.`,
      'Read the changes, edit them in your editor if needed, then commit.',
      'See the changes',
      'changes',
    ];
  if (!commitsOf(t).length) return ['Nothing is changed yet.', 'Ask Claude in the terminal, or open the task in your editor.', 'Open terminal', 'terminal'];
  if (!pushedAll(t))
    return [
      Object.keys(d.remote).length ? 'New commits are not on GitHub yet.' : 'Everything is committed on this computer.',
      'Push it yourself when you are ready. WorkLens never pushes.',
      'See how to push',
      'commits',
    ];
  const o = openNotes(t).filter(c => !asked(c)).length,
    s = openNotes(t).length - o;
  if (o)
    return [
      `${plural(o, 'comment')} from reviewers ${o == 1 ? 'needs' : 'need'} an answer.`,
      'Claude can change the code, or prepare a reply for you.',
      'See the comments',
      'pr',
    ];
  if (s)
    return [
      `${plural(s, 'reply').replace('replys', 'replies')} to send to reviewers.`,
      'Your change is pushed, so you can answer now.',
      'See the comments',
      'pr',
    ];
  if (now && botBad(b).length)
    return [
      `Runbot: ${plural(botBad(b).length, 'build')} failed with a new error.`,
      'It may come from your change. Claude can read the error and fix it.',
      'See the builds',
      'bot',
    ];
  if (now && botBusy(b)) return ['Runbot is testing this branch.', `${plural(botBusy(b), 'build')} not finished yet.`, 'See the builds', 'bot'];
  if (now) return ['Runbot is done with this branch.', 'No build failed with a new error.', 'See the builds', 'bot'];
  return ['Everything is on GitHub.', 'Runbot tests it after the push.', 'See the builds', 'bot'];
}

function stateTag(t) {
  const n = openFiles(t).length,
    b = S.bots[t.dev.branch],
    now = commitsOf(t).length && fresh(b, headsT(t)) && S.settings.runbotApi;
  const [s, ok] = t.job
    ? [t.job]
    : Object.keys(t.dev.conflict).length
      ? ['Conflicts']
      : t.claude == 'asks'
        ? ['Asks for permission']
        : t.claude == 'running'
          ? ['Claude is working']
          : asking(t)
            ? ['Needs your answer']
            : !t.dev.approved
              ? [t.dev.plan.length ? 'Plan ready' : 'No plan yet']
              : t.dev.tests?.state == 'running'
                ? ['Tests are running']
                : badTests(t)
                  ? ['Test failed']
                  : openFinds(t)
                    ? ['Findings to fix']
                    : n
                      ? [`${plural(n, 'file')} to commit`]
                      : !commitsOf(t).length
                        ? ['No changes yet']
                        : !pushedAll(t)
                          ? ['Committed', 1]
                          : openNotes(t).length
                            ? ['Reviewer commented']
                            : now && botBad(b).length
                              ? ['Runbot failed']
                              : now && botBusy(b)
                                ? ['Runbot is testing']
                                : now
                                  ? ['Runbot passed', 1]
                                  : ['On GitHub', 1];
  return `<span class="tag ${ok ? 'fin' : ''}">${E(s)}</span>`;
}

const devTab = t => {
  const m = mem(t.name);
  if (m.tab) return m.tab;
  if (!t.scan) return 'task';
  // a new task opens on its plan, also when Claude was quick to start
  return (m.tab = t.claude == 'running' && !t.dev.approved ? 'plan' : next(t)[3]);
};

const touched = t =>
  scanOf(t)
    .filter(([, s]) => s.touched)
    .map(x => x[0]);

const devList = () =>
  making('dev') +
  (S.tasks
    .filter(t => (t.dev.title + ' ' + t.dev.branch).toLowerCase().includes((U.dq || '').toLowerCase()))
    .map(
      (t, _, __, f = isFresh(t, Task())) =>
        `<div class="ti ${f ? 'fresh' : ''}" ${f ? since(FRESH.get(t.name)) : ''}>${B('dw', `${lightT(t)}<span><b>${E(t.dev.title)}</b><span class="mut">${touched(t).join(', ') || 'No changes yet'}<br>Target ${E(t.base)}</span>${f ? freshTag + ' ' : '<br>'}${stateTag(t)}${clashes(t).length ? ' <span class="tag cft">Conflicts</span>' : ''}</span>`, t.name, '', cur(t == Task()))}${Bi('ddel', '', t.name, 'tr', P.bin, `title="Delete this task, keep its branch" aria-label="Delete ${E(t.dev.title)}, keep its branch"`)}</div>`,
    )
    .join('') || `<p class="mut">${S.tasks.length ? 'No matching task.' : 'No tasks.'}</p>`);

const cmdTell = async (action, more, tab = true) => {
  const t = Task(),
    on = claudeOpen(t) && action != 'dev-approve';
  if (!on) reopen(t.name);
  const r = await onT(action, more);
  if (r) {
    if (tab) showClaude();
    await refresh();
    draw();
  }
  return r;
};

const showClaude = () => {
  mem(Task().name).tab = 'terminal';
  U.term = 'claude';
};

Object.assign(A, {
  dw(v) {
    U.dw = v;
    const m = mem(v);
    m.tab = Task().scan ? next(Task())[3] : '';
    m.line = null;
    U.log = '';
    draw();
    $('main').scrollTop = 0;
  },
});
