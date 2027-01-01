'use strict';
// Running Claude for a review.

const askRestart = v =>
  dlg(
    `<h2>Claude is still open for this review</h2><p style="margin:6px 0">Starting again closes that conversation. Findings you already have are kept.</p>${buttons('restart', 'Start again', v)}`,
  );

async function claude(action, body = {}) {
  try {
    await flush();
    await post(action, { review: W().name, ...body });
    U.tab = 'terminal';
    U.term = 'claude';
    reopen(W().name);
    await refresh();
    draw();
  } catch (e) {
    U.again = body; // also when it starts again
    if (e.message == 'claude-running') askRestart(action);
    else toast(UPPER(e.message), true);
  }
}

async function runSkill(restart = false) {
  const w = W(),
    body = { name: outSkill(w).name, value: outServers(w), restart };
  if (!body.value) return claude('run-skill', body);
  try {
    await post('run-skill', { review: w.name, ...body });
    toast('Preparing two servers. Claude opens in the terminal when they are ready.');
  } catch (e) {
    if (e.message == 'claude-running') askRestart('run-skill');
    else toast(e.message, true);
  }
}

Object.assign(A, {
  claude() {
    U.term = 'claude';
    setTab('terminal');
    draw();
  },
  review() {
    claude('run-review');
  },
  restart(v) {
    A.close();
    v == 'run-skill' ? runSkill(true) : claude(v, { ...U.again, restart: true });
  },
  stopclaude() {
    onW('stop-claude');
  },
});
