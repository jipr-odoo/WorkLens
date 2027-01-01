'use strict';
// New versions of WorkLens: one message and a popup. Only a big one, like 2.0.0, also has a button in the top bar.

const upOn = () => S.update.run && S.update.run.step < 3 && !S.update.run.error;

const upNew = () => S.update.next;

const upBtn = () =>
  S.update.ready
    ? Bi('uprestart', 'Restart to finish', '', 'upb', I.rebase, `title="WorkLens ${E(S.update.ready)} is installed"`)
    : upOn()
      ? Bi('upd', 'Updating', '', 'upb', I.fetch)
      : upNew() && S.update.big
        ? Bi('upd', 'Update', '', 'upb', I.fetch, `title="WorkLens ${E(S.update.next)} is ready"`)
        : '';

const aboutDlg = () => {
  const u = S.update,
    line = U.upask
      ? 'Checking GitHub...'
      : u.ready
        ? `Version ${E(u.ready)} is installed. Restart to use it.`
        : u.next
          ? `${u.big ? 'Big update' : 'Small update'} ${E(u.next)} is ready.${u.big ? '' : ' Install it when you want.'}`
          : u.error
            ? `<span class="bad">Could not check for a new version.</span> ${E(UPPER(u.error))}`
            : 'This is the newest version.';
  dlg(
    `<h2>About WorkLens</h2><p style="margin:4px 0 10px">Review Odoo PRs and develop Odoo tasks in one place. Each one gets its own folder, server and terminal, and Claude helps with your own skills.</p><p class="mut" style="margin-bottom:16px">WorkLens only reads from GitHub. Comments and pushes are always yours.</p>
<div class="upv"><div><b>Version ${E(u.cur)}</b><br><span class="mut" role="status">${line}</span></div><span class="sp"></span>${u.ready ? Bi('uprestart', 'Restart now', '', 'p', I.rebase) : u.next ? B('upd', "See what's new", '', 'p') : Bi('upcheck', 'Check for updates', '', '', I.fetch, U.upask ? 'disabled' : '')}</div>
<label class="pick upauto"><input type="checkbox" id="upauto" ${u.auto ? 'checked' : ''}>Check for a new version once a day</label>${ABOUT}<div class="row">${B('close', 'Close')}</div>`,
  );
};

const upWhy = {
  changed: [
    'You changed files in the WorkLens folder',
    'To keep your changes safe, WorkLens does not update by itself here. Save your changes first, then run these commands:',
  ],
  folder: [
    'WorkLens cannot find the folder it was built in',
    'It was moved, deleted, or not downloaded with git. Run these commands to install the new version:',
  ],
};

const upDlg = o => {
  const u = S.update,
    w = upWhy[o.why];
  dlg(
    `<h2>WorkLens ${E(u.next)}</h2><p class="mut" style="margin:2px 0 12px">${u.big ? 'Big update.' : 'Small update.'} You have ${E(u.cur)}. Released on ${new Date(u.date).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })}.</p>${u.notes?.length ? `<h3>What's new</h3><ul class="upl">${u.notes.map(n => `<li>${E(n)}</li>`).join('')}</ul>` : ''}<p style="margin:12px 0 0">${Bi('uprel', 'Read it on GitHub', '', 'q lnk', P.out)}</p>
${w ? `<div class="upw"><b>${w[0]}</b><p>${w[1]}</p><pre id="upcmds" tabindex="0">${E(o.cmds)}</pre>${Bi('upcopy', 'Copy commands', 'upcmds', '', P.copy)}</div>` : `<p class="mut" style="margin-top:12px">Your reviews, tasks and settings stay as they are.${u.deb ? ' Ubuntu asks for your password before it installs.' : ''}</p>`}
<div class="row">${w ? '' : Bi('upgo', 'Update now', '', 'p', I.fetch)}${B('uplater', u.big ? 'Later' : 'Not now')}</div>`,
  );
};

const runDlg = () => {
  const r = S.update.run,
    bad = r.error,
    done = r.step == 3,
    on = done ? runsNow() : [];
  dlg(
    `<h2>${bad ? 'The update did not work' : done ? `WorkLens ${E(r.version)} is installed` : `Updating to ${E(r.version)}`}</h2><p class="mut" style="margin:2px 0 12px">${bad ? `You still have version ${E(S.update.cur)}, and it works as before.` : done ? 'Restart WorkLens to use it.' : 'You can keep working. Close this window and it goes on.'}</p>${bad ? `<p class="bad" style="margin:0 0 12px">${E(UPPER(bad))}</p>` : ''}
<ol class="ups">${(S.update.deb ? ['Download the new version', 'Check that the file is complete and not changed', 'Install it. Ubuntu asks for your password'] : ['Get the new version', 'Build it on this computer', 'Install it']).map((t, i) => `<li class="${i < r.step ? 'ok' : i == r.step ? (bad ? 'no' : 'now') : ''}"><i>${i < r.step ? icon(P.check) : i == r.step && bad ? icon(P.x) : ''}</i>${t}</li>`).join('')}</ol><pre class="term upt" id="uplog" tabindex="0" aria-label="Output">${E(r.log)}</pre>
${on.length ? `<div class="upw"><b>This is still running. A restart stops it:</b>${runsList(on)}</div>` : ''}
<div class="row">${bad ? Bi('upgo', 'Try again', '', 'p', I.fetch) + (r.file ? Bi('updeb', 'Show the file', '', '', P.folder) : Bi('upcopy', 'Copy output', 'uplog', '', P.copy)) + B('close', 'Close') : done ? Bi('upagain', 'Restart now', '', 'p', I.rebase) + B('close', 'Restart later') : B('close', 'Hide')}</div>`,
  );
  $('#uplog').scrollTop = 1e6;
};

const isRun = () => $('#dlg').open && $('#dlg .ups');

// draws an open popup of this file again, and keeps the button you were on
const redo = f => {
  const k = document.activeElement?.closest('#dlg') && document.activeElement.dataset.a;
  f();
  if (k) $(`#dlg [data-a=${k}]`)?.focus();
};

let upLast = '';

// the message closes by itself; the time stands still while you point at it or do not see the window
let upLeft = 0;

setInterval(() => {
  const e = $('#upn');
  if (!e || document.hidden || e.matches(':hover, :focus-within') || $('#dlg').open) return;
  if (--upLeft > 0) return;
  e.remove();
  act('update-told');
}, 1000);

// after every change of the state
function upShow() {
  const u = S.update,
    t = JSON.stringify([u, u.run?.step == 3 && runsNow()]);
  if (t == upLast) return;
  upLast = t;
  if (isRun() && u.run) redo(runDlg);
  if ($('#dlg').open && $('#dlg .upv')) redo(aboutDlg);
  $('#upn')?.remove();
  if (upNew() && !upOn() && u.told != u.next) {
    upLeft ||= 8;
    document.body.insertAdjacentHTML(
      'beforeend',
      `<div id="upn" role="status"><div class="nt ${u.big ? '' : 'few'}"><p><b>${u.big ? `WorkLens ${E(u.next)} is ready` : `Small update ${E(u.next)}`}</b>${u.notes?.length ? '<br>' + E(u.notes[0]) : ''}</p><div class="row">${u.big ? B('upd', "See what's new", '', 'p') + B('uplater', 'Later') : B('upd', 'Update') + B('uplater', 'Not now', '', 'q')}</div></div></div>`,
    );
  } else upLeft = 0;
}

Object.assign(A, {
  async upd() {
    if (S.update.run) return runDlg();
    if (S.update.told != S.update.next) act('update-told');
    const o = await act('update-look');
    if (o) upDlg(o);
  },
  uplater() {
    if ($('#dlg').open) A.close();
    act('update-told', {}, S.update.big ? 'The Update button stays in the top bar' : 'You can install it later in Settings, About WorkLens');
  },
  async upcheck() {
    U.upask = true;
    aboutDlg();
    await act('update-check');
    U.upask = false;
    await refresh();
    if ($('#dlg').open && $('#dlg .upv')) aboutDlg();
  },
  async upgo() {
    if (!(await act('update-start'))) return;
    await refresh();
    if (S.update.run) runDlg();
  },
  uprestart: () => runDlg(),
  async upagain() {
    await flush();
    if (await act('update-restart')) toast('Restarting WorkLens');
  },
  upcopy(id) {
    act('copy', { text: document.getElementById(id).textContent }, 'Copied');
  },
  updeb() {
    act('update-file');
  },
  uprel() {
    act('update-page');
  },
});

addEventListener('change', e => {
  if (e.target.id == 'upauto') act('update-auto', { value: e.target.checked });
});
