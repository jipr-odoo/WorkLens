'use strict';
// What you see when Claude cannot start in its sandbox, is not signed in, or is not there.

const SHIELD = '<path d="M12 3l7 3v5.5c0 4.5-3 7.700-7 9.500-4-1.800-7-5-7-9.500V6z"/>',
  ALARM = '<path d="M12 4L2.500 20h19zM12 10v4.500M12 17.300v.1"/>';

const FIXES = {
  'claude-box-blocked': [
    'Ubuntu blocks the sandbox on this computer.',
    'sudo apt install bubblewrap apparmor-profiles\nsudo ln -sf /usr/share/apparmor/extra-profiles/bwrap-userns-restrict /etc/apparmor.d/\nsudo apparmor_parser -r /etc/apparmor.d/bwrap-userns-restrict',
  ],
  'claude-box-missing': ['The program bwrap is not installed.', 'sudo apt install bubblewrap'],
};

const isNeed = code => code in FIXES || code == 'claude-gone';

// red and clickable when Claude runs without its sandbox
const shieldTag = (w, text) =>
  w.login
    ? ''
    : w.bare
      ? `<button class="nosb" data-a="bare" title="Claude can reach all your files. Click to see how to fix it">${icon(ALARM)}No sandbox</button>`
      : text;

// waiting for your answer: what you pressed goes on after it
let needed = null;

// shows what is missing, and says whether Claude can start now
const need = code =>
  new Promise(done => {
    needed?.(false);
    needed = done;
    code == 'claude-gone' ? goneDlg() : bareDlg(code, true);
  });

const answerNeed = ok => {
  const f = needed;
  needed = null;
  A.close();
  f?.(ok);
};

const bareDlg = (code, asks) => {
  const [why, cmd] = FIXES[code];
  dlg(
    `<h2>${asks ? "Claude's sandbox does not work here" : 'Claude runs without its sandbox'}</h2><p style="margin:2px 0 14px">${why}</p>
<div class="dng"><b>${icon(ALARM)}Danger: without it, Claude can reach everything you can</b><ul><li>Your SSH keys, GitHub login and other files</li><li>Your databases and your local network</li><li>Changes, commits and pushes are held back only by Claude's own questions. Read each one before you answer.</li></ul></div>
<h3>Fix it (recommended)</h3><p class="mut" style="margin:2px 0 0">Run this once in a terminal, then press Try again.</p><div class="upw" style="margin-top:8px"><pre id="bxcmd" tabindex="0" style="margin-top:0">${E(cmd)}</pre>${Bi('upcopy', 'Copy commands', 'bxcmd', '', P.copy)}</div>
<label class="pick" style="margin-top:14px"><input type="checkbox" id="bxkeep" ${S.settings.noBox ? 'checked' : ''}>Remember my choice on this computer</label>${ERR}
<div class="row">${Bi('boxtry', 'Try again', '', 'p', I.rebase)}${asks ? Bi('boxoff', 'Run without sandbox', '', 'dgb', ALARM) + B('close', 'Cancel') : B('close', 'Close')}</div>`,
  );
};

const goneDlg = () =>
  dlg(
    `<h2>Claude Code is not installed</h2><p style="margin:2px 0 0">Run this once in a terminal, then press Try again. Claude asks you to sign in the first time.</p><div class="upw"><pre id="clcmd" tabindex="0" style="margin-top:0">curl -fsSL https://claude.ai/install.sh | bash</pre>${Bi('upcopy', 'Copy command', 'clcmd', '', P.copy)}</div>${ERR}<div class="row" style="margin-top:14px">${Bi('cltry', 'Try again', '', 'p', I.rebase)}${B('close', 'Close')}</div>`,
  );

// above the terminal while you sign in
const loginLine = w =>
  w.login
    ? `<div class="lgn" role="status">${spin()}<div><b>Sign in to Claude to continue</b><br><span class="mut">Needed only once. Answer Claude below, and finish in Chrome. Your ${w.dev ? 'task' : 'review'} goes on by itself after that.</span></div></div>`
    : '';

const ask = async (action, body) => {
  const r = await fetch('/api/' + action, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  return r.ok ? '' : (await r.json()).error;
};

Object.assign(A, {
  bare: () => bareDlg(S.box || 'claude-box-blocked'),
  async boxtry() {
    if (await ask('claude-try', { value: true })) return formErr(Error('The sandbox still does not work'));
    if (needed) answerNeed(true);
    else A.close();
    toast('The sandbox works now' + (claudeOpen(W()) ? '. Start Claude again to use it' : ''));
  },
  async boxoff() {
    const e = await ask('claude-bare', { value: $('#bxkeep').checked });
    e ? formErr(Error(e)) : answerNeed(true);
  },
  async cltry() {
    const e = await ask('claude-try', {});
    if (e == 'claude-gone') return formErr(Error('Claude Code is still not installed'));
    if (e in FIXES) return bareDlg(e, true);
    answerNeed(true);
  },
});

// this comes a moment late, when the next popup can already be open
$('#dlg').addEventListener('close', () => needed && !$('#dlg').open && answerNeed(false));

addEventListener('change', e => {
  if (e.target.id == 'bxkeep' && !needed)
    act('claude-bare', { value: e.target.checked }, e.target.checked ? 'Remembered' : 'WorkLens asks again the next time');
});
