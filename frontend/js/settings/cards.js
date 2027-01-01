'use strict';
// The cards in Settings.

const ghView = {
  wait: () =>
    `<p><b class="warn">${S.gh.error ? 'GitHub cannot be reached right now' : 'Checking the connection'}</b></p><p class="mut">Your token is saved, so you do not need to connect again. WorkLens keeps trying by itself.</p>${S.gh.error ? `<p style="margin-top:6px">The reason: ${E(S.gh.error)}.</p>` : ''}<div class="row" style="margin-top:10px">${B('ghtest', 'Try now', '', 'p')}${B('ghcancel', 'Disconnect')}</div>`,
  none: () =>
    `<p>Not connected. Connect to read private PRs and earlier comments.</p>${S.gh.error ? `<p class="bad">${E(S.gh.error)}</p>` : ''}<div class="row" style="margin-top:10px">${B('ghlogin', 'Connect GitHub (read only)', '', 'p')}</div>`,
  ok: () =>
    `<p><b class="ok">Connected</b> as ${E(S.gh.user)}</p>${S.gh.rights == 'write' ? `<div class="note" role="status"><b>Warning: this token has write access</b> (${E(S.gh.scopes.join(', '))}).<br>WorkLens does not use it: the app only reads from GitHub. But anyone who gets this token could change things in your name, so a read-only token is safer.</div>` : `<p class="mut">WorkLens only reads from GitHub.${S.gh.rights == 'unknown' ? ' GitHub does not tell apps whether this kind of token can also write. If you gave it write access, WorkLens does not use it, but a read-only token is safer.' : ''}</p>`}<div style="margin:8px 0 14px">${R.map(
      r => {
        const a = S.gh.access?.[r];
        return `<div class="sk" style="grid-template-columns:150px minmax(0,1fr) auto;align-items:center"><b>${r}</b><code>${E(S.repos.find(x => x.name == r).slug)}</code><span class="${a == 'ok' ? 'ok' : a ? 'bad' : 'mut'}">${a == 'ok' ? 'Can read PRs' : E(a || 'Not tested')}</span></div>`;
      },
    ).join(
      '',
    )}</div><div class="row">${B('ghtest', 'Test connection')}${B('ghcancel', 'Disconnect')}</div><p class="mut" style="margin-top:10px">Disconnect removes the token from this computer. To cancel it on GitHub too, delete it under Settings, Developer settings, Personal access tokens.</p>`,
};

const setRunbot = () => {
  const s = S.settings;
  return `<p class="mut">Shows the build results of your tasks and reviews. The API is public and read only, so it needs no key.</p><p style="margin:8px 0">${s.runbotApi ? '<b class="ok">On</b>' : '<b class="warn">Off</b>'}</p><label class="f" for="api">API address<input type="text" id="api" value="${E(U.api ?? s.runbotApi)}" placeholder="${E(S.runbotDefault)}" spellcheck="false"></label><p class="mut" style="margin-top:6px">Leave it empty to turn this off. WorkLens sends only branch names and PR numbers to this address.</p>
<h3 class="evh">Check builds</h3>${everyBox('runbotMin', S.botAt, 'WorkLens asks Runbot only when you press Check now. You get no message when a build fails.', 'It also checks each time WorkLens starts.', checkBtn('botall', S.botting, s.runbotApi ? '' : 'disabled'))}<label class="sk" style="border:0;margin-top:6px"><input type="checkbox" id="bell" ${(U.bell ?? s.runbotBell) ? 'checked' : ''}><span>Notify me when a build fails or all builds are done<br><span class="mut">Once for each push, not at every check. Known errors do not count as failed.</span></span></label><div class="row" style="margin-top:8px">${Bi('rbtest', 'Save and test', '', 'p', P.check)}${Bi('rbsample', 'Show a sample notification', '', '', P.chat)}${s.runbotApi == S.runbotDefault ? '' : Bi('rbreset', 'Use the Odoo Runbot', '', '', P.undo)}</div>`;
};

const setEditor = () => {
  const s = S.settings;
  return `<p class="mut">The Open editor button opens a review or task in this editor, with the code of all its repositories. Only editors found on this computer are listed.</p>${s.editor != 'other' && !S.editors.some(e => e.found && e.cmd == s.editor) ? `<p class="warn" style="margin-top:8px">${E(edName())} is not on this computer. Choose another editor.</p>` : ''}<div role="radiogroup" aria-label="Editor">${S.editors
    .filter(e => e.found)
    .map(
      e =>
        `<label class="sk ed"><input type="radio" name="ed" id="ed-${e.cmd}" value="${e.cmd}" ${s.editor == e.cmd ? 'checked' : ''}><span><b>${e.name}</b>${e.cmd == 'code' ? ' <span class="mut">Default</span>' : ''}</span></label>`,
    )
    .join(
      '',
    )}<label class="sk ed"><input type="radio" name="ed" id="ed-other" value="other" ${s.editor == 'other' ? 'checked' : ''}><span><b>Another editor</b><br><span class="mut">Any program you can start from the terminal</span></span></label></div>${s.editor == 'other' ? `<label class="f" for="edcmd" style="margin-top:12px">Command<input type="text" id="edcmd" placeholder="For example: gedit" value="${E(s.editorCmd)}"></label><p class="mut" style="margin:6px 0 10px">WorkLens adds the task's folder at the end.</p>${Bi('edsave', 'Save command', '', '', P.save)}` : ''}<div class="row" style="margin-top:14px">${Bi('dedtest', 'Try it', '', '', P.out)}</div>`;
};

const setVenv = () => {
  const s = S.settings,
    known = S.venvs.some(v => v.path == s.venv),
    other = U.venv || (s.venv && !known),
    now = other ? 'other' : s.venv,
    row = (v, id, t, sub) =>
      `<label class="sk ed"><input type="radio" name="venv" id="venv-${id}" value="${E(v)}" ${now == v ? 'checked' : ''}><span><b>${E(t)}</b><br><span class="mut">${E(sub)}</span></span></label>`,
    differs = s.venv && !S.venvGone && !U.venv && !s.python.startsWith(s.venv + '/bin/');
  return `<p class="mut">Every new terminal opens with this Python virtual env already on, also the server terminal.</p>${S.venvGone ? `<p class="warn" style="margin-top:8px">${E(s.venv)} is not there any more, so terminals open without it.</p>` : ''}<div role="radiogroup" aria-label="Virtual env for terminals">${row('', 'none', 'None', 'Terminals open without a virtual env')}${S.venvs.map((v, i) => row(v.path, i, v.name, v.version ? 'Python ' + v.version : 'Virtual env')).join('')}${row('other', 'other', 'Another folder', 'Any virtual env on this computer')}</div>${other ? `<label class="f" for="venvdir" style="margin:12px 0 10px">Folder of the virtual env<input type="text" id="venvdir" placeholder="For example: ~/venvs/odoo-18" value="${E(known ? '' : s.venv)}" spellcheck="false"></label>${Bi('venvsave', 'Save folder', '', '', P.save)}` : ''}${differs ? `<div class="note" role="status" style="margin-top:12px"><b>Start server uses another Python:</b> <code>${E(s.python)}</code><br>So your terminals and your servers can have different packages.<div class="row" style="margin-top:8px">${B('venvserver', 'Use this env for servers too')}</div></div>` : ''}<p class="mut" style="margin-top:12px">Type <code>deactivate</code> in a terminal to turn it off there. Terminals that are already open do not change, and neither does Claude's own terminal.</p>`;
};

const setEnding = () =>
  `<p class="mut">WorkLens suggests a branch name from the target and the short name of a task, such as <code>master-split-bill-by-guest${S.settings.ending ? '-' + E(S.settings.ending) : ''}</code>. You can always change it, and WorkLens asks before it makes a branch.</p><label class="f" for="ending" style="margin:12px 0">Ending for every suggestion (optional)<input type="text" id="ending" value="${E(S.settings.ending)}" placeholder="For example your initials" spellcheck="false"></label>${Bi('endsave', 'Save', '', '', P.save)}`;

// Settings: groups in the menu on the left, one card for each setting.
// [id, name, icon, what is in it, cards as [title, extra words to find it by, content]]
const SETS = () => {
  const s = S.settings;
  return [
    [
      'general',
      'General',
      P.gear,
      'Editor, virtual env and work tasks',
      [
        ['Editor', 'vs code vscode codium sublime cursor pycharm zed open command', setEditor()],
        ['Virtual env for terminals', 'venv virtualenv python activate deactivate terminal shell', setVenv()],
        ['Work task', 'odoo project link url address base task id number open', setTask()],
      ],
    ],
    [
      'connect',
      'Connections',
      P.link,
      'GitHub, Chrome and Runbot',
      [
        ['GitHub', 'token connect sign in login access permission', `${ghView[S.gh.state]()}`],
        [
          'Chrome extension',
          'fill comments setup load unpacked key',
          `<p class="mut">Fills your comments into the PR and reuses the PR tab that is already open. It never submits anything.</p><p style="margin:8px 0">${S.extSeen ? '<b class="ok">Connected.</b> Nothing to do here. It updates itself together with WorkLens.' : '<b class="warn">Not connected since WorkLens started.</b> If you loaded it before, open Chrome first. Otherwise follow these steps once.'}</p>
<p class="mut">WorkLens already made the extension's files and its secret key on this computer, and keeps them up to date. You only show Chrome where they are, once on each computer.</p>
${S.extSeen ? `<details class="help"><summary>How to set it up in another Chrome profile</summary>${extSteps()}</details>` : extSteps()}${extHelp()}<div class="row" style="margin-top:10px">${B('extension', 'Show the folder')}</div><p class="mut" style="margin-top:10px">Do not share that folder: the key in it belongs to this computer. On another computer, install WorkLens there and it makes its own.</p>`,
        ],
        ['Runbot', 'builds api address status notification notify check ci', setRunbot()],
      ],
    ],
    [
      'reviews',
      'Reviews',
      P.look,
      'New code, repositories and folders',
      [
        [
          'Checking for new code',
          'poll interval minutes notification closed pr update refresh',
          `<p class="mut">WorkLens asks GitHub whether a PR has new commits. Your worktrees only change when you fetch.</p>${everyBox('pollMin', S.polled, 'WorkLens asks GitHub only when you press Check now. You get no message about new commits, reviewer comments or closed PRs.', 'If WorkLens is closed then, it checks when you open it.', checkBtn('checknow', S.checking))}`,
        ],
        [
          'Repositories',
          'repo add remove community enterprise upgrade',
          `<p class="mut">Reviews can have a PR in each of these. Repositories you add are checked out only when a review has a PR in them.</p>${working(pageJob())}<div style="margin:8px 0 14px">${S.repos.map(x => `<div class="sk" style="grid-template-columns:150px minmax(0,1fr) auto;align-items:center"><b>${E(x.name)}</b><code>${E(x.slug)}</code>${CORE.includes(x.name) ? '<span class="mut">Always there</span>' : B('repodel', 'Remove', x.name, 'q')}</div>`).join('')}</div>${B('repoadd', 'Add repository', '', '', S.job ? 'disabled' : '')}`,
        ],
        [
          'Folders',
          'path root python odoo server worktree',
          `<div class="g"><label class="f" for="root">Odoo folder (holds community, enterprise and upgrade)<input type="text" id="root" value="${E(s.root)}"></label><label class="f" for="python">Python for the Odoo server<input type="text" id="python" value="${E(s.python)}"></label></div>${B('folders', 'Save folders')}`,
        ],
      ],
    ],
    ['dev', 'Development', CODE, 'Branch names', [['Branch names', 'ending suffix initials suggestion create', setEnding()]]],
    [
      'looks',
      'Appearance',
      P.cols,
      'Colour and background',
      [
        [
          'Colour',
          'color theme accent teal blue dark light',
          `<p class="mut">Used for the top bar, main buttons and selected items.</p><div class="row">${COL.map(([n, h]) => B('accent', `<span class="dot" style="background:${h}"></span>${n}`, h, '', `aria-pressed="${h == s.accent}"`)).join('')}<label class="row" for="accent"><input type="color" id="accent" value="${E(s.accent)}">Custom colour</label></div><p class="mut" style="margin:12px 0">Very light custom colours are darkened so white text stays readable.</p>`,
        ],
        [
          'Background',
          'picture image photo pattern strength theme reset',
          `<p class="mut">Ready-made designs follow your colour and theme. Text areas stay mostly solid so code is easy to read.</p><div class="bgs">${BG.map(b => thumb(b[0], b[1])).join('')}${s.hasPhoto ? thumb('photo', 'Your picture') : ''}</div><div class="g"><label class="f" for="bgfile">Use your own picture<input type="file" id="bgfile" accept="image/*"></label><label class="f" for="bgstr"><span>Strength: <span id="strv">${s.bgStr}</span>%</span><input type="range" id="bgstr" min="5" max="40" value="${s.bgStr}"></label></div>${B('lookreset', 'Reset appearance')}`,
        ],
      ],
    ],
    [
      'space',
      'Storage',
      P.bin,
      'See and free up space',
      [
        ['Space used', 'size disk big worktree folder database review task gb', spaceCard()],
        [
          'Leftovers',
          'delete clean space disk free storage',
          `${S.leftovers ? `<p class="mut">Conversations and outputs of reviews that you removed with an older version of WorkLens.</p>${B('leftdel', 'Delete leftovers')}` : '<p class="mut">Nothing to clean up. Removing a review already deletes everything that was made for it.</p>'}`,
        ],
      ],
    ],
  ];
};

// How to make a token on GitHub. WorkLens opens no page by itself: you follow the steps.
const ghAddr = () => 'https://github.com/settings/' + (U.gk == 'classic' ? 'tokens' : 'personal-access-tokens');

const ghDlg = () => {
  const keep = $('#ghtok')?.value || '',
    old = U.gk == 'classic',
    all = U.gw == 'all',
    seg = (a, l, now) =>
      `<div class="seg">${l.map(([v, t, s]) => `<button data-a="${a}" data-v="${v}" aria-pressed="${v == now}"><b>${t}</b><span>${s}</span></button>`).join('')}</div>`,
    go = `<li>On GitHub, click your <b>profile picture</b>, then <b>Settings</b>, <b>Developer settings</b>, <b>Personal access tokens</b>, <b>${old ? 'Tokens (classic)' : 'Fine-grained tokens'}</b>.<div class="gad"><code>${ghAddr().slice(8)}</code>${Bi('ghaddr', 'Copy address', '', '', P.copy)}</div></li>`,
    steps = old
      ? [
          'Choose <b>Generate new token</b>, then <b>Generate new token (classic)</b>.',
          'Write a <b>Note</b>, such as <code>WorkLens</code>, and choose when it expires.',
          all
            ? 'Under <b>Select scopes</b>, tick only <b>repo</b>.<div class="note gnote"><b>This scope can also write.</b> GitHub has no read-only classic token for private repositories. WorkLens only reads, but keep the token secret.</div>'
            : 'Under <b>Select scopes</b>, tick <b>nothing</b>.<div class="gok">Without scopes, the token can only read public information.</div>',
          'Press <b>Generate token</b> and copy it. GitHub shows it only once.' +
            (all ? ' If you see <b>Configure SSO</b> next to it, authorize <b>odoo</b> there.' : ''),
        ]
      : [
          'Press <b>Generate new token</b>. Write a name, such as <code>WorkLens</code>, and choose when it expires.',
          all
            ? 'Under <b>Resource owner</b>, choose <b>odoo</b>. Under <b>Repository access</b>, choose <b>Only select repositories</b> and pick the ones you review.'
            : 'Under <b>Repository access</b>, choose <b>Public repositories</b>.',
          ...(all
            ? ['Under <b>Permissions</b>, add <b>Pull requests</b> and keep it on <b>Read-only</b>.<div class="gok">This token cannot change anything.</div>']
            : []),
          'Press <b>Generate token</b> and copy it.' + (all ? ' The odoo organization may have to approve it before it works for private repositories.' : ''),
        ];
  dlg(
    `<h2>Connect GitHub</h2><h3 class="gh3">Which PRs do you want to read?</h3>${seg(
      'ghwhat',
      [
        ['all', 'All odoo repositories', 'Also enterprise and upgrade'],
        ['public', 'Community only', 'Public, no extra rights'],
      ],
      U.gw,
    )}<h3 class="gh3">Kind of token</h3>${seg(
      'ghkind',
      [
        ['classic', 'Classic token', 'Simple, no approval of each token'],
        ['fine', 'Fine-grained token', 'Safest, really read only'],
      ],
      U.gk,
    )}<h3 class="gh3">Steps on GitHub</h3><ol class="gst">${go}${steps.map(s => `<li>${s}</li>`).join('')}</ol><label class="f" for="ghtok">Paste the token here<input type="password" id="ghtok" autocomplete="off" spellcheck="false"></label><p class="mut" style="margin-top:8px">It is saved on this computer, in a file only your user can read. WorkLens only reads from GitHub.</p>${ERR}${buttons('ghsave', 'Connect')}`,
  );
  $('#ghtok').value = keep;
};

Object.assign(A, {
  ghlogin() {
    U.gk = 'classic';
    U.gw = 'all';
    $('#ghtok')?.remove(); // never keep an old token
    ghDlg();
  },
  ghkind(v) {
    U.gk = v;
    ghDlg();
    $(`#dlg [data-a=ghkind][data-v=${v}]`).focus();
  },
  ghwhat(v) {
    U.gw = v;
    ghDlg();
    $(`#dlg [data-a=ghwhat][data-v=${v}]`).focus();
  },
  ghaddr() {
    act('copy', { text: ghAddr() }, 'Address copied. Paste it in Chrome');
  },
  async ghsave() {
    try {
      await post('gh-login', { text: $('#ghtok').value });
      A.close();
      await refresh();
      toast(S.gh.rights == 'write' ? 'GitHub connected. This token has write access, but WorkLens only reads.' : 'GitHub connected. WorkLens only reads.');
    } catch (e) {
      formErr(e);
    }
  },
  ghcancel() {
    act('gh-cancel');
  },
  ghtest() {
    act('gh-test', {}, 'Testing');
  },
  extcopy() {
    act('copy', { text: S.extPath }, 'Path copied');
  },
  exturl() {
    act('copy', { text: 'chrome://extensions' }, 'Address copied. Paste it in Chrome');
  },
  extension() {
    act('extension');
  },
  async folders() {
    if (await act('settings', { settings: { root: $('#root').value.trim(), python: $('#python').value.trim() } }, 'Saved')) refresh();
  },
  rbtest() {
    const v = $('#api').value;
    act('runbot-set', { text: v, value: $('#bell').checked }).then(r => {
      if (r) {
        U.api = U.bell = null;
        toast(v.trim() ? 'Runbot answered. Saved.' : 'Runbot status is off');
        refresh();
      }
    });
  },
  botall() {
    act('builds-now');
  },
  rbsample() {
    act('runbot-sample', {}, 'Sample sent');
  },
  rbreset() {
    $('#api').value = S.runbotDefault;
    A.rbtest();
  },
  async edsave() {
    if (await act('settings', { settings: { editorCmd: $('#edcmd').value } }, 'Saved')) refresh();
  },
  async venvsave() {
    if (!(await act('settings', { settings: { venv: $('#venvdir').value } }, 'Saved'))) return;
    U.venv = false;
    await refresh();
    if ($('#venvdir')) $('#venvdir').value = S.settings.venv;
  },
  async venvserver() {
    if (await act('settings', { settings: { python: S.settings.venv + '/bin/python' } }, 'Servers use this env from the next start')) refresh();
  },
  async endsave() {
    if (await act('settings', { settings: { ending: $('#ending').value } }, 'Saved')) refresh();
  },
  leftdel() {
    act('leftovers', {}, 'Leftovers deleted');
  },
});
