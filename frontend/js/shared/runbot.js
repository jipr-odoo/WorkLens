'use strict';
// Builds from Runbot, for reviews and tasks.

const botBad = b => b.builds.filter(x => x.done && !x.ok && !x.known);

const botBusy = b => b.builds.filter(x => !x.done).length;

const slugEnd = r => (S.repos.find(x => x.name == r)?.slug || '').split('/')[1];

// the builds belong to the code you have now
const fresh = (b, heads) => !!b?.batch && b.builds.length > 0 && Object.entries(heads).every(([r, h]) => !b.shas[slugEnd(r)] || b.shas[slugEnd(r)] == h);

function light(l, paused) {
  // l: [bot, heads]; the worst one wins
  const on = S.settings.runbotApi && l.length && l.some(([b, h]) => fresh(b, h)),
    bs = l.filter(([b, h]) => fresh(b, h)).map(x => x[0]);
  const [c, d, s] = !on
    ? ['off', '<path d="M8 12h8"/>', 'Runbot: no builds for this code yet']
    : bs.some(b => botBad(b).length)
      ? ['red', '<path d="M8 8l8 8M16 8l-8 8"/>', 'Runbot: a build failed']
      : bs.some(botBusy)
        ? ['yel', '<path d="M12 7v5.500l3.500 2"/>', 'Runbot: still testing']
        : bs.some(b => b.builds.some(x => !x.ok))
          ? ['yel', '<path d="M12 7v6M12 16.500v.1"/>', 'Runbot: only known errors']
          : ['gre', '<path d="M7.500 12.500l3 3 6-6.500"/>', 'Runbot: all builds passed'];
  const old = c != 'off' && (paused || !S.settings.runbotMin),
    x = s + (old ? '. Automatic checks are off, so this can be old' : '');
  return `<span class="lt ${c} ${old ? 'old' : ''}" role="img" aria-label="${x}" title="${x}"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2.600" stroke-linecap="round" stroke-linejoin="round">${d}</svg></span>`;
}

const branchesW = w => {
  const m = {};
  for (const r of prs(w)) (m[w.prs[r].branch] ??= {})[r] = w.prs[r].incoming || w.prs[r].head;
  return Object.entries(m);
};

const lightW = w =>
  light(
    branchesW(w).map(([b, h]) => [S.bots[b], h]),
    prs(w).every(r => w.prs[r].bot.off),
  );

const dur = s => (s >= 90 ? Math.round(s / 60) + ' min' : s ? s + ' s' : '');

// one branch in the Runbot tab
function botView(branch, heads, opt, own) {
  const set = S.settings,
    b = S.bots[branch],
    auto = set.runbotMin > 0,
    go = auto && !opt.off,
    now = fresh(b, heads),
    known = b?.batch && b.builds.length;
  const tog = (k, l, on, off, why) =>
    `<label class="tg ${off ? 'no' : ''}" title="${why}"><input type="checkbox" role="switch" id="bo-${k}-${E(branch)}" data-bot="${k}" data-branch="${E(branch)}" ${on ? 'checked' : ''} ${off ? 'disabled' : ''}>${l}</label>`;
  const say = !auto
    ? 'WorkLens checks only when you press Check now.'
    : opt.off
      ? 'Automatic checks are paused for this branch.'
      : `Checks ${everyText(set.runbotMin)}${!set.runbotBell ? ', notifications are off in Settings' : opt.mute ? ', notifications are muted' : ''}.`;
  const bad = known ? botBad(b).length : 0,
    n = known ? botBusy(b) : 0,
    v = x => (!x.done ? ['mut', 'Testing'] : x.ok ? ['ok', 'Passed'] : [x.known ? 'warn' : 'bad', 'Failed']);
  return `<div class="row"><h2>${!known ? 'No builds yet' : bad ? `${plural(bad, 'build')} failed` : n ? 'Runbot is testing' : 'Builds are done'}</h2><span class="sp"></span>${tog('off', 'Auto check', go, !auto, !auto ? 'Off for all branches in Settings' : opt.off ? 'Paused for this branch' : `Checks this branch ${everyText(set.runbotMin)}`)}${tog('mute', 'Notify', go && set.runbotBell && !opt.mute, !go || !set.runbotBell, !set.runbotBell ? 'Off for all branches in Settings' : !go ? 'Needs Auto check' : opt.mute ? 'Muted for this branch' : 'Tells you when a build fails or all are done')}${Bi('botnow', 'Check now', '', '', I.rebase)}${B('runbot', ic(I.bot) + 'Open Runbot', own ? '' : Object.keys(heads)[0])}${own && bad ? Bi('dbotfix', 'Ask Claude to fix', '', 'p', P.spark, working2(Task()) ? 'disabled' : '') : ''}</div>
<p class="mut" style="margin:6px 0 8px">Branch <code>${E(branch)}</code>. ${b?.at > '2000' ? `Checked at ${time(b.at)}. ` : ''}${say}</p>${b?.err ? `<p class="bad">${E(b.err)}</p>` : ''}${
    !known
      ? `<p class="mut">${b || auto ? 'Runbot starts when the branch is pushed.' : 'Press Check now to see the builds.'}</p>`
      : (now ? '' : '<p class="warn">These builds are for older code. New ones start when the branch is pushed.</p>') +
        [...b.builds]
          .sort((x, y) => (x.done && !x.ok ? (x.known ? 1 : 0) : x.done ? 3 : 2) - (y.done && !y.ok ? (y.known ? 1 : 0) : y.done ? 3 : 2))
          .map(
            x =>
              `<div class="sk bb"><b class="${v(x)[0]}">${v(x)[1]}</b><span><b>${E(x.name)}</b>${x.known ? ' <span class="tag">Known error, seen before in other builds</span>' : ''}${x.err ? `<br><code class="${x.known ? 'mut' : 'bad'}">${E(x.err)}</code><br><span class="mut">${E(x.file)}</span>` : ''}</span><span class="row"><span class="mut">${x.done ? dur(x.time) : ''}</span>${Bi('build', 'Open', x.id, 'q', P.out)}</span></div>`,
          )
          .join('')
  }`;
}

const botOff = () =>
  `<div class="pane"><h2>Runbot status is off</h2><p class="mut" style="margin:8px 0 14px">Set the Runbot API address in Settings to see the builds here.</p>${Bi('page', 'Open settings', 'settings:connect', 'p', P.gear)}</div>`;

const botTabW = w =>
  !S.settings.runbotApi
    ? botOff()
    : `<div class="pane wide">${branchesW(w)
        .map(
          ([b, h], i) =>
            `<div ${i ? 'style="margin-top:28px"' : ''}><p class="mut" style="margin-bottom:4px">${Object.keys(h)
              .map(r => `${r} #${w.prs[r].num}`)
              .join(', ')}</p>${botView(b, h, w.prs[Object.keys(h)[0]].bot)}</div>`,
        )
        .join('')}</div>`;

const botSay = w => {
  const l = branchesW(w)
      .filter(([b, h]) => fresh(S.bots[b], h))
      .map(x => S.bots[x[0]]),
    n = l.reduce((n, b) => n + botBad(b).length, 0);
  return n ? ` (${n} failed)` : l.some(botBusy) ? ' ' + dot('Testing') : '';
};

Object.assign(A, {
  runbot(v) {
    onW('open-runbot', { repo: v });
  },
  rblink() {
    dlg(
      `<h2>Runbot link</h2><label class="f" for="rb">Link for this ${W().dev ? 'task' : 'review'}<input type="text" id="rb" value="${E(W().runbot)}" placeholder="https://runbot.odoo.com/runbot/bundle/..."></label><p class="mut">Leave empty to search Runbot by branch name.</p>${ERR}${buttons('rbsave', 'Save')}`,
    );
  },
  async rbsave() {
    try {
      await post('set-runbot', { review: W().name, text: $('#rb').value });
      A.close();
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  botnow() {
    act('builds', { review: W().name }, 'Asking Runbot');
  },
  build(v) {
    act('open-build', { num: +v });
  },
});
