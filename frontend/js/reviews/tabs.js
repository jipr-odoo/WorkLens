'use strict';
// The tabs of a review.

// the skill chosen in the Outputs tab, and whether it gets servers
const outSkill = w => S.skills.find(k => k.name == U.osk) || S.skills.find(k => k.ui) || S.skills.find(k => w.skills.includes(k.name)) || S.skills[0];

const outServers = w => U.osv ?? !!outSkill(w)?.ui;

const outUrl = (w, file) => `/outputs/${encodeURIComponent(w.name)}/${encodeURIComponent(file)}`;

const tabs = {
  findings(w) {
    const on = w.claude == 'running' && !w.run && !Object.keys(w.reviewed).length;
    if (!w.findings.length && w.run && w.run.state != 'done')
      return `<div class="pane">${runLine(w)}<p class="mut">The findings appear here when it finishes.</p></div>`;
    if (!w.findings.length)
      return `<div class="pane">${runLine(w)}<h2>${on ? 'Claude is working on this review' : Object.keys(w.reviewed).length ? 'The review found nothing to report' : 'No findings yet'}</h2><p class="mut" style="margin:6px 0 14px">${on ? 'Findings appear here when it finishes. You can follow it, and answer its questions, in the terminal.' : `Claude opens in the terminal and uses ${w.skills.length ? w.skills.map(s => '/' + E(s)).join(', ') : 'the skills you choose'}.`}</p>${on ? B('claude', 'Show Claude', '', 'p') : B('review', 'Run review', '', 'p')}</div>`;
    const f = F(w);
    return `${runLine(w)}<div class="find"><div class="fl">${w.findings
      .filter(x => !isPast(x))
      .map(x =>
        B(
          'f',
          `<b class="${SEV[x.severity]}">${E(x.severity)}</b> <span class="mut">${x.repo}${x.status != 'open' ? ', ' + x.status : ''}</span><br>${E(x.title)}${runTag(w, x) ? '<br>' + runTag(w, x) : ''}${busyFinding(x) ? `<br><span class="tag">${busyFinding(x)}</span>` : ''}`,
          x.id,
          x.status != 'open' ? 'done' : '',
          cur(x == f),
        ),
      )
      .join(
        '',
      )}<div class="row" style="margin-top:8px">${open(w) ? B('fillall', 'Fill comments on PR', '', 'p', 'title="Choose findings and fill their comments on the PR together. You submit them yourself."') : ''}${againBtn(w)}</div>${w.findings.some(x => !isPast(x)) ? '' : '<p class="mut">Nothing is open. Earlier findings are in the history.</p>'}${pastList(w)}</div>
${
  isPast(f)
    ? pastView(w, f) + '</div>'
    : `<section><h2>${E(f.title)}</h2><p><code>${E(f.path)}:${f.startLine ? f.startLine + '-' : ''}${f.line}</code>${B('indiff', 'See in full diff', '', 'q')}${Bi('dedfind', 'Open file', '', 'q', P.out, `title="Open this line in ${E(edName())}"`)}</p><p class="mut">Found by ${E(f.skill || 'Claude')} in ${f.repo} #${w.prs[f.repo]?.num}</p>
${findBox(w, f)}
${f.code?.length && !U.eye ? code(f.code) : ''}
${commentBox(w, f)}
<div class="row" style="margin-top:12px">${B('line', 'Open line on PR and fill comment', '', 'p')}${B('copy', 'Copy comment')}${B('st', f.status == 'posted' ? 'Reopen' : 'Mark as posted', 'posted')}${B('st', f.status == 'dismissed' ? 'Reopen' : 'Dismiss', 'dismissed', 'q')}</div></section></div>`
}`;
  },
  comments(w) {
    if (!w.comments.length)
      return `<div class="pane"><h2>${w.loaded ? 'No earlier comments on these PRs' : 'Earlier comments are not loaded yet'}</h2><p class="mut" style="margin:6px 0 14px">${S.gh.state == 'ok' ? 'Review comments already on the PRs appear here.' : S.gh.state == 'wait' ? 'GitHub cannot be reached right now. Your token is saved, and WorkLens keeps trying by itself.' : 'Connect GitHub first to read the comments on the PRs.'}</p>${S.gh.state == 'wait' ? '' : S.gh.state == 'ok' ? B('comload', 'Load comments from GitHub', '', 'p') : B('page', 'Connect GitHub', 'settings', 'p')}</div>`;
    const c = C(w),
      n = w.comments.filter(c => c.status == 'changed').length;
    return `<div class="find"><div class="fl">${w.comments.map(x => B('c', `<b class="${ST[x.status][1]}">${ST[x.status][0]}</b> <span class="mut">${x.repo}</span><br>${E(first(x.body))}`, x.id, '', cur(x == c))).join('')}<div class="row" style="margin-top:8px">${B('comload', 'Reload')}${n ? B('comcheck', `Let Claude check ${n}`, '', 'p') : ''}</div></div>
<section><h2>${E(c.mine ? 'Your comment' : 'Comment by ' + c.by)}</h2><p><code>${E(c.path)}:${c.line}</code></p><p class="mut">On ${c.repo} #${w.prs[c.repo]?.num}. On GitHub: ${c.resolved ? 'resolved' : 'not resolved'}.</p><div class="quote">${E(c.body)}</div>
${c.replies.map(r => `<div class="quote reply"><b>${E(r.by)}</b><br>${E(r.body)}</div>`).join('')}
<h3 class="${ST[c.status][1]}">${ST[c.status][0]}</h3><p>${c.status == 'changed' ? 'New code touched this part after the comment. Let Claude check if it is fixed, or decide yourself.' : E(c.why)}</p>
<div class="diff">${!c.now ? `<div class="d"><i>old</i>${E(c.was)}</div><div><i>new</i>This part was removed or moved</div>` : c.was == c.now ? `<div><i>${c.line}</i>${E(c.now)}</div>` : `<div class="d"><i>old</i>${E(c.was)}</div><div class="a"><i>new</i>${E(c.now)}</div>`}</div>
<div class="row">${c.status == 'changed' ? B('comcheck', 'Let Claude check', '', 'p') : ''}${B('thread', 'Open comment on PR')}${B('mark', c.status == 'fixed' ? 'Mark as still needed' : 'Mark as fixed')}</div></section></div>`;
  },
  skills: w =>
    `<div class="pane"><div class="row"><h2>Skills used in this review</h2><span class="sp"></span>${B('page', 'Manage skills', 'skills', 'q')}</div>${skillList(w.skills, 'wsk')}<label class="f" style="margin:16px 0 12px" for="extra">Extra instructions for this review (optional)<input type="text" id="extra" placeholder="For example: focus on the refund flow" value="${E(w.extra)}"></label>${runBusy(w) ? againBtn(w) : B('review', 'Run review', '', 'p', w.skills.length ? '' : 'disabled')}${S.skills.some(k => k.ui) ? `<p class="mut" style="margin-top:12px">Skills that need a running Odoo, such as ${E(S.skills.find(k => k.ui).name)}, start from the Outputs tab.</p>` : ''}</div>`,
  terminal(w) {
    const k = termKind(w);
    return `<div class="row">${termTabs(w)}${k == 'claude' ? '<span class="shield">Runs in a bwrap sandbox</span>' : ''}<span class="sp"></span>${k == 'claude' ? (w.claude == 'running' ? B('stopclaude', 'Stop Claude') : B('review', w.claude ? 'Start Claude again' : 'Run review', '', 'p')) : B('ext', 'Open in GNOME Terminal')}</div>${k == 'claude' && !w.claude ? '<p class="mut" style="margin-top:14px">Claude has not been started for this review. It can read the PR code and your skills, but not your SSH keys, GitHub login, databases or other files.</p>' : '<div class="xt" data-keep="term"></div>'}`;
  },
  server: w => serverTab(w),
  outs(w) {
    const k = outSkill(w),
      url = f => outUrl(w, f.name);
    const pic = f =>
      f.kind == 'image'
        ? `<img src="${url(f)}" alt="" loading="lazy">`
        : f.kind == 'video'
          ? `<video src="${url(f)}" preload="metadata" muted></video>`
          : `<span class="ft">${E(f.name.includes('.') ? f.name.split('.').pop().toUpperCase() : 'FILE')}</span>`;
    return `<div class="pane"><div class="row"><h2>Outputs</h2><span class="sp"></span>${w.outs.length ? B('outdel', 'Delete all') : ''}${B('outfolder', 'Show the folder')}</div><p class="mut" style="margin:6px 0 12px">Files that your skills make for this review: pictures, GIFs, videos, notes or tables. Findings have their own tab.</p>
<div class="row"><label for="osk">Skill</label><select id="osk" style="width:auto;max-width:100%">${S.skills.map(x => `<option ${x.name == k?.name ? 'selected' : ''}>${E(x.name)}</option>`).join('')}</select>${B('outrun', 'Run skill', '', 'p', k && !w.job ? '' : 'disabled')}</div>
<label class="sk" style="border:0"><input type="checkbox" id="osv" ${outServers(w) ? 'checked' : ''}><span>Start two Odoo servers to compare<br><span class="mut">One server with the PR and one with its base branch, for skills that compare before and after. The first start takes a few minutes. Without this, a skill uses your server from the Server tab, if it is running.</span></span></label>
${w.outs.length ? `<div class="shots">${w.outs.map(f => B('out', pic(f) + E(f.name), f.name)).join('')}</div>` : '<p style="margin-top:16px">No files yet.</p>'}</div>`;
  },
  bot: w => botTabW(w),
  diff: () => '<div data-keep="diff" style="display:contents"></div>',
};

Object.assign(A, {
  f(v) {
    flush();
    U.f = v;
    draw();
  },
  c(v) {
    U.c = v;
    draw();
  },
  st(v) {
    const f = F(W());
    onW('finding-status', { id: f.id, text: f.status == v ? 'open' : v });
  },
  copy() {
    act('copy', { text: F(W()).comment }, 'Comment copied');
  },
  line() {
    const f = F(W());
    onW('open-line', { id: f.id }, 'Opening the line in Chrome');
  },
  comload() {
    onW('load-comments');
  },
  comcheck() {
    onW('check-comments').then(r => {
      if (r) A.claude();
    });
  },
  thread() {
    onW('open-comment', { id: C(W()).id });
  },
  mark() {
    const c = C(W());
    onW('comment-status', { id: c.id, text: c.status == 'fixed' ? 'left' : 'fixed' });
  },
  async out(v) {
    const f = W().outs.find(x => x.name == v),
      u = outUrl(W(), v);
    if (!f) return;
    let h = '<p style="margin:12px 0">This kind of file opens outside WorkLens. Press Show the folder.</p>';
    if (f.kind == 'image') h = `<img class="big" src="${u}" alt="${E(v)}">`;
    if (f.kind == 'video')
      h = `<video class="big" src="${u}" controls autoplay muted></video><p class="mut">If the video does not play here, open it from the folder.</p>`;
    if (f.kind == 'text')
      try {
        const t = await (await fetch(u)).text();
        h = `<pre class="big">${E(t.slice(0, 300000))}${t.length > 300000 ? '\n... open the file from the folder to see the rest' : ''}</pre>`;
      } catch (e) {
        return toast(e.message, true);
      }
    dlg(`<h2>${E(v)}</h2>${h}<div class="row">${B('close', 'Close', '', 'p')}${B('outfolder', 'Show the folder')}${B('outdel', 'Delete file', v)}</div>`, true);
  },
  outfolder() {
    onW('out-folder');
  },
  outrun() {
    runSkill();
  },
  outdel(v) {
    const n = W().outs.length;
    dlg(
      `<h2>${v ? 'Delete ' + E(v) + '?' : 'Delete all outputs?'}</h2><p style="margin:6px 0 14px">${v ? 'The file is' : `${n == 1 ? 'The file' : `All ${n} files`} and any folders in the outputs folder of this review are`} deleted for good. Findings and databases stay.</p>${buttons('outdelok', v ? 'Delete file' : 'Delete all', v || '')}`,
    );
  },
  outdelok(v) {
    A.close();
    onW('out-delete', { name: v || '' }, v ? 'File deleted' : 'Outputs deleted');
  },
});
