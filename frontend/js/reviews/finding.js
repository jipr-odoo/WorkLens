'use strict';
// One finding: trying it on the server, and talking to Claude about it.

const RESULT = { Confirmed: 'bad', Different: 'warn', 'Not reproduced': 'ok', 'Could not run': 'warn' };

const busyFinding = f =>
  f.busy == 'proof' ? 'Claude is trying it' : f.busy ? 'Claude is checking' : f.proof ? f.proof.result : answered(f) ? 'Claude answered' : '';

const pictures = (w, p) =>
  p.files
    .map(n => w.outs.find(o => o.name == n))
    .filter(Boolean)
    .map(o =>
      B(
        'out',
        o.kind == 'video'
          ? `<video src="${outUrl(w, o.name)}" preload="metadata" muted></video><span>${icon(P.play)} ${E(o.name)}</span>`
          : `<img src="${outUrl(w, o.name)}" alt="${E(o.name)}" loading="lazy">`,
        o.name,
        'proof',
        `title="Show it large" aria-label="Show ${E(o.name)} large"`,
      ),
    )
    .join('');

const answered = f => f.talk?.length > 0 && !f.talk.at(-1).me;

// the buttons of a finding, and below them only what is going on or came out
function findBox(w, f) {
  if (f.busy)
    return `<div class="fbox">${working(f.busy == 'proof' ? 'Claude is trying this finding on your server' : 'Claude is checking this finding')}<p class="mut">You can go on working. If Claude asks for permission, answer in the Terminal tab.</p><div class="row">${B('claude', 'Show Claude')}${B('fstop', 'Stop')}</div></div>`;
  const p = f.proof;
  return `<div class="row fgo">${B('fshow', p ? 'Show again' : 'Show on screen', '', '', `title="Claude tries it on your server and makes a screenshot or video" ${w.job ? 'disabled' : ''}`)}${B('fask', answered(f) ? "See Claude's answer" : 'Ask Claude', '', '', 'title="Disagree, suggest a change, or give a case to check. Only this finding is checked"')}</div>${p ? proof(w, f, p) : ''}`;
}

function proof(w, f, p) {
  const of = kind => p.files.find(n => w.outs.some(o => o.name == n && o.kind == kind)),
    img = of('image'),
    vid = of('video');
  return `<div class="fbox"><p><b class="${RESULT[p.result]}">${p.result}</b> <span class="mut">${time(p.at)}</span>${p.note ? '<br>' + E(p.note) : ''}</p>${pictures(w, p)}<div class="row">${img ? B('fcopy', 'Copy image', img, '', 'title="Then paste it into your GitHub comment"') : ''}${vid ? B('outfolder', 'Show the folder', '', '', 'title="Drag the video from there into your GitHub comment"') : ''}</div></div>`;
}

const ASK = [
  ['Check again', 'I do not think this is a problem, because '],
  ['Adjust the suggestion', 'Change the suggested code: '],
  ['Check a case', 'Check this case too: '],
];

const showSkills = () => S.skills.map(k => `<option value="${E(k.name)}" ${U.show.skill == k.name ? 'selected' : ''}>${E(k.name)}</option>`).join('');

document.addEventListener('input', e => {
  if (e.target.id == 'fmsg') U.ask[F(W()).id] = e.target.value;
});

Object.assign(A, {
  fask() {
    const f = F(W()),
      b = f.before;
    dlg(
      `<h2>Ask Claude</h2><p style="margin:4px 0 12px"><b>${E(f.title)}</b></p>${f.talk?.length ? `<div class="turns">${f.talk.map(t => `<p class="${t.me ? 'me' : ''}"><b>${t.me ? 'You' : 'Claude'}</b> <span class="mut">${time(t.at)}</span><br>${E(t.text)}</p>`).join('')}</div>` : ''}${b ? `<details class="was"><summary>Claude changed this finding. See the text before</summary><p><b>${E(b.title)}</b> <span class="mut">${E(b.severity)}, line ${b.line}</span></p><pre>${E(b.comment)}</pre>${B('fundo', 'Use the text before')}</details>` : ''}${f.drop && f.status == 'open' ? `<div class="note" role="status" style="margin:10px 0"><b>Claude thinks this is not a real problem.</b><div class="row" style="margin-top:8px">${B('fdrop', 'Dismiss the finding')}</div></div>` : ''}<div class="row" style="margin:12px 0 8px">${ASK.map(([t], i) => Bi('fchip', t, i, '', P.chat)).join('')}</div><textarea id="fmsg" rows="4" aria-label="Your message about this finding" placeholder="Say why you disagree, suggest a change, or give a case to check">${E(U.ask[f.id] || '')}</textarea><p class="mut" style="margin-top:8px">Claude checks and updates only this finding.</p>${ERR}${buttons('fsend', 'Ask Claude', f.id)}`,
    );
    $('#fmsg').focus();
    const l = $('#dlg .turns');
    if (l) l.scrollTop = l.scrollHeight;
  },
  fdrop() {
    A.close();
    A.st('dismissed');
  },
  fchip(v) {
    const t = $('#fmsg');
    t.value = U.ask[F(W()).id] = ASK[v][1];
    t.focus();
    t.setSelectionRange(t.value.length, t.value.length);
  },
  async fsend(v) {
    try {
      await flush();
      await post('finding-ask', { review: W().name, id: v, text: $('#fmsg').value });
      delete U.ask[v];
      A.close();
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  fundo() {
    A.close();
    onW('finding-undo', { id: F(W()).id }, 'The text before is back');
  },
  fstop() {
    onW('finding-stop', { id: F(W()).id }, 'Stopped');
  },
  fcopy(v) {
    onW('copy-image', { name: v }, 'Image copied');
  },
  fshow() {
    const w = W(),
      f = F(w),
      on = w.server == 'running',
      s = U.show;
    dlg(
      `<h2>Show on screen</h2><p style="margin:4px 0 12px"><b>${E(f.title)}</b></p><div role="radiogroup" aria-label="What do you need?" class="row">${[
        ['image', 'Screenshot'],
        ['video', 'Video'],
        ['', 'Let Claude choose'],
      ]
        .map(([v, t]) => `<label class="pick"><input type="radio" name="fkind" value="${v}" ${s.kind == v ? 'checked' : ''}>${t}</label>`)
        .join(
          '',
        )}</div><label class="f" for="fskill" style="margin-top:14px">Skill<select id="fskill"><option value="">None, use the steps of WorkLens</option>${showSkills()}</select></label><label class="f" for="fnote" style="margin-top:12px">Anything Claude should know? (optional)<input type="text" id="fnote" placeholder="For example: use the restaurant shop, with a table"></label><p style="margin-top:14px">${on ? `<b class="ok">Your server is running</b> <span class="mut">localhost:${w.serverPort}, database ${E(w.db)}</span>` : '<b class="warn">Your server is off.</b> WorkLens starts it first. The first start takes a few minutes.'}</p><p class="mut">Claude can make real records, such as orders, in the database ${E(w.db)}.</p>${ERR}${buttons('fshowok', on ? 'Show on screen' : 'Start server and show', f.id)}`,
    );
  },
  async fshowok(v) {
    const s = (U.show = { kind: $('[name=fkind]:checked').value, skill: $('#fskill').value });
    try {
      await flush();
      await post('finding-show', { review: W().name, id: v, key: s.kind, name: s.skill, text: $('#fnote').value });
      A.close();
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
});
