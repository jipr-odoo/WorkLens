'use strict';
// Fills comments on the PR in Chrome. You submit them yourself.

const extSteps = () =>
  `<ol class="steps"><li><b>Open Chrome's extensions page.</b> Paste this address in a new Chrome tab: <code>chrome://extensions</code><div class="row">${B('exturl', 'Copy the address')}</div></li><li><b>Turn on Developer mode</b> with the switch at the top right. Leave it on, because the extension stops working without it.</li><li><b>Press Load unpacked</b> at the top left. A window to choose a folder opens.</li><li><b>Choose the extension's folder.</b> Press <b>Ctrl+L</b>, paste this path and press Enter: <code>${E(S.extension)}</code><br><span class="mut">The folder is hidden, so you will not see it in the list. If a button to select or open it remains, press it.</span><div class="row">${B('extcopy', 'Copy the folder path')}</div></li><li><b>Check it.</b> <b>WorkLens comment filler</b> is in the list in Chrome, and Settings here says <b>Connected</b>. Reload PR tabs that were already open.</li></ol>`;

const extHelp = () =>
  `<details class="help"><summary>If it does not work</summary><ul class="steps"><li><b>Still not connected:</b> on <code>chrome://extensions</code>, check that Developer mode and the extension are on, then press the round reload arrow on it.</li><li><b>It says "Manifest file is missing":</b> another folder was chosen. Copy the path again and repeat step 4.</li><li><b>Another Chrome profile:</b> each profile needs these steps once.</li><li><b>You deleted WorkLens' data folder:</b> start WorkLens, then load the extension again.</li></ul></details>`;

const oldExt = () =>
  dlg(
    `<h2>Reload the Chrome extension</h2><p style="margin:6px 0">Chrome is still running an older version, so the comments were not filled in.</p><ol style="padding-left:20px;margin:10px 0;display:grid;gap:8px"><li>Open <code>chrome://extensions</code>.</li><li>Press the round reload arrow on <b>WorkLens comment filler</b>.</li><li>Come back here and fill the comments again.</li></ol><div class="row">${B('close', 'Close', '', 'p')}</div>`,
  );

const noExt = one =>
  dlg(
    `<h2>${one ? 'The comment was' : 'The comments were'} not filled in</h2><p style="margin:6px 0">The WorkLens extension in Chrome did not answer.${one ? ' The comment is copied, so you can paste it with Ctrl+V now.' : ''}</p><p>To fill comments and reuse the open PR tab, load the extension once. WorkLens already made its files, so you only show Chrome where they are:</p>${extSteps()}<div class="row">${B('close', 'Close', '', 'p')}</div>`,
  );

// The list of open findings, to fill in on the PR page.
async function choose() {
  await flush();
  const w = W(),
    l = w.findings.filter(f => f.status == 'open');
  let bad;
  try {
    bad = await post('fill-check', { review: w.name });
  } catch (e) {
    return toast(e.message, true);
  }
  const ok = l.filter(f => !bad[f.id]),
    upd = news(w).filter(r => ok.some(f => f.repo == r));
  dlg(`<h2>Fill comments on PR</h2><p class="mut" style="margin:4px 0 8px">Opens the PR in Chrome and fills a comment box for each finding you select. Nothing is posted: you check and submit each comment yourself.</p>${upd.length ? `<p class="warn" style="margin:0 0 8px">${upd.join(' and ')} has newer code than you reviewed, so some lines may have moved.</p>` : ''}
${ok.length > 1 ? `<label class="sk"><input type="checkbox" id="pall" data-c="pall" checked><b>Select all</b></label>` : ''}${prs(w)
    .filter(r => l.some(f => f.repo == r))
    .map(
      r =>
        `<h3 style="margin-top:14px">${r} <span class="m mut">#${w.prs[r].num}</span></h3>` +
        l
          .filter(f => f.repo == r)
          .map(
            f =>
              `<div class="sk"><input type="checkbox" id="p-${f.id}" data-c="pone" value="${f.id}" ${bad[f.id] ? 'disabled' : 'checked'}><div><label for="p-${f.id}">${fno(f)} <b class="${SEV[f.severity]}">${E(f.severity)}</b> ${E(f.title)}</label><br><code>${E(f.path)}:${f.startLine && f.startLine < f.line ? f.startLine + '-' : ''}${f.line}</code>${bad[f.id] ? `<br><span class="warn">Not possible here: ${E(bad[f.id])}.</span>` : ''}<details><summary class="mut">Show comment</summary><div class="quote md">${E(f.comment)}</div></details></div></div>`,
          )
          .join(''),
    )
    .join('')}
${ERR}${buttons('chosen', 'Fill')}`);
  A.pcount();
}

Object.assign(A, {
  fillall() {
    choose();
  },
  pcount() {
    const b = $('#dlg [data-a=chosen]'),
      all = [...document.querySelectorAll('[data-c=pone]:not(:disabled)')],
      n = all.filter(x => x.checked).length,
      t = $('#pall');
    b.innerHTML = bi('chosen') + (n ? `Fill ${plural(n, 'comment')}` : 'Nothing selected');
    b.disabled = !n;
    if (t) {
      t.checked = n == all.length;
      t.indeterminate = n > 0 && n < all.length;
    }
  },
  async chosen() {
    const b = $('#dlg [data-a=chosen]'),
      ids = [...document.querySelectorAll('[data-c=pone]:checked')].map(x => x.value);
    $('#nerr').textContent = '';
    b.disabled = true;
    b.textContent = 'Opening';
    try {
      await post('fill', { review: W().name, ids });
      A.close();
      toast('Opening the PR in Chrome');
      refresh();
    } catch (e) {
      if (b.isConnected) {
        formErr(e);
        A.pcount();
      } else toast(e.message, true);
    }
  },
});
