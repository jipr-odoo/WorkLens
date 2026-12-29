'use strict';
// Skills: the page, and the lists to choose from.

// every skill that this one uses, also through another one
const usesAll = (n, seen = new Set()) => {
  for (const u of S.skills.find(k => k.name == n)?.uses || [])
    if (u != n && !seen.has(u) && S.skills.some(k => k.name == u && !k.ui)) {
      seen.add(u);
      usesAll(u, seen);
    }
  return [...seen].filter(u => u != n);
};

// ticking a skill also ticks what it uses; unticking only takes that one away
const tickSkill = (sel, n, on) => (on ? [...new Set([...sel, n, ...usesAll(n)])] : sel.filter(x => x != n));

const skillRow = (k, id, attr, sel) => {
  const by = sel.filter(x => S.skills.find(y => y.name == x)?.uses?.includes(k.name)),
    n = usesAll(k.name).length,
    on = sel.includes(k.name),
    hide = U.skq?.[id] && !(k.name + ' ' + k.desc).toLowerCase().includes(U.skq[id].toLowerCase());
  return `<label class="sk" ${hide ? 'hidden' : ''}><input type="checkbox" id="${id}-${E(k.name)}" ${attr}="${id}" value="${E(k.name)}" ${on ? 'checked' : ''}><span><b>${E(k.name)}</b>${k.own ? ' <span class="mut">Your own skill</span>' : ''}${by.length ? ` <span class="tag ${on ? 'fin' : 'old'}">${on ? 'Used by' : 'Skipped, used by'} ${E(by[0])}</span>` : n ? ` <span class="tag old">With ${plural(n, 'more skill')}</span>` : ''}<br><span class="mut">${E(shorten(k.desc))}</span></span></label>`;
};

// a card of its own that scrolls, so a long list does not push the rest away
const skillBox = (sel, id, attr, l) =>
  `<div class="skb" data-box="${id}"><div class="skh"><b>${sel.filter(n => l.some(k => k.name == n)).length} chosen</b>${l.length > 6 ? `<input type="text" id="skq-${id}" data-skq="${id}" aria-label="Find a skill" placeholder="Find a skill" value="${E(U.skq?.[id] || '')}">` : ''}</div><div class="skl" tabindex="-1">${l.map(k => skillRow(k, id, attr, sel)).join('')}</div></div>`;

const skillList = (sel, id) =>
  skillBox(
    sel,
    id,
    'data-c',
    S.skills.filter(k => !k.ui),
  );

// the same for a task, with the most useful ones first
const pickSkills = (sel, id, rank) =>
  skillBox(
    sel,
    id,
    'data-dsk',
    S.skills.filter(k => !k.ui).sort((x, y) => rank(y) - rank(x)),
  );

document.addEventListener('input', e => {
  const id = e.target.dataset.skq;
  if (!id) return;
  (U.skq ??= {})[id] = e.target.value;
  const q = e.target.value.toLowerCase();
  for (const r of e.target.closest('.skb').querySelectorAll('.sk')) r.hidden = !r.textContent.toLowerCase().includes(q);
});

// in the New review window the page is not drawn again, so only the card is
document.addEventListener('change', e => {
  if (e.target.dataset.c != 'nsk') return;
  const b = e.target.closest('.skb'),
    y = b.querySelector('.skl').scrollTop,
    v = e.target.value,
    was = [...b.querySelectorAll('input:checked')].map(x => x.value);
  b.outerHTML = skillList(tickSkill(e.target.checked ? was : [...was, v], v, e.target.checked), 'nsk');
  $('[data-box=nsk] .skl').scrollTop = y;
  document.getElementById('nsk-' + v)?.focus({ preventScroll: true });
});

// where a skill is chosen by itself
const DEF = { reviews: 'New reviews', coding: 'New tasks, for writing code', checks: 'New tasks, for the self review' };

const defsOf = k => S.defaults[k];

const defTags = n => {
  const l = Object.keys(DEF).filter(k => defsOf(k).includes(n));
  return l.length
    ? ` <span class="tag fin">Default: ${l.map(k => ({ reviews: 'reviews', coding: 'coding', checks: 'self review' })[k]).join(', ')}</span>`
    : '';
};

const defCard = n =>
  `<fieldset class="defs"><legend>Choose by default in</legend>${Object.entries(DEF)
    .map(([k, t]) => `<label class="pick"><input type="checkbox" data-def="${k}" ${defsOf(k).includes(n) ? 'checked' : ''}>${t}</label>`)
    .join('')}${usesAll(n).length ? `<p class="mut">Its skills come with it: ${usesAll(n).map(E).join(', ')}.</p>` : ''}</fieldset>`;

const isCheck = k => !k.ui && /review|guideline|security|lint|check/.test(k.name);

const draftCard = () =>
  S.draft
    ? `<div class="note" role="status" style="margin:12px 0"><b>${E(S.draft.name)} is written, but not saved yet.</b><br>Check it first. Claude cannot use it before you save it.<div class="row" style="margin-top:8px">${B('skdraft', 'Check the draft', '', 'p')}${B('skdrop', 'Discard')}</div></div>`
    : '';

// what deleting a skill does, in words
const GONE = {
  folder: k =>
    `Its folder <code>${E(k.where)}</code> is removed, so Claude cannot use this skill any more, also outside WorkLens. A copy is kept in <code>${E(S.deletedSkills)}</code>.`,
  link: k => `Only the link in your skills folder is removed, so Claude does not find it any more. The files in <code>${E(k.where)}</code> stay.`,
  clone: () =>
    `The link and the copy that WorkLens downloaded are removed, so Claude cannot use this skill any more. That copy is kept in <code>${E(S.deletedSkills)}</code>. The repository online does not change.`,
};

const skillsPage = () =>
  `<main class="full"><div style="max-width:980px;margin:auto"><div class="row"><h1>Skills</h1><span class="sp"></span>${B('skcheck', 'Check for updates')}${S.skills.some(k => k.update) ? B('skup', 'Update all') : ''}${B('addsk', 'Add skill', '', 'p')}</div><p class="mut" style="margin:8px 0 12px">Skills found on this computer. Updates never change your own skills or your checked out branches.</p>${S.drafting ? `<div class="row">${working(S.job)}${B('skstop', 'Stop')}</div>` : working(S.job)}${draftCard()}${S.skills.map(k => `<div class="sk" style="grid-template-columns:minmax(0,1fr) auto"><div><b>${E(k.name)}</b>${defTags(k.name)} <span class="${k.update ? 'warn' : 'mut'}">${k.own ? 'Your own skill' : k.update ? 'Update available' : k.copy ? 'Updated copy' : 'From ' + E(k.repo)}</span><br><span class="mut">${E(shorten(k.desc))}</span><br><code>${E(k.where)}</code></div><div class="row">${k.update ? B('skup', 'Update', k.name) : ''}${B('edit', 'Edit', k.name)}${B('skdel', '', k.name, '', k.delete ? `title="Delete this skill" aria-label="Delete ${E(k.name)}"` : `disabled title="This skill belongs to your ${E(k.repo)} checkout, so WorkLens does not delete it" aria-label="${E(k.name)} cannot be deleted here"`)}</div></div>`).join('')}</div></main>`;

Object.assign(A, {
  skcheck() {
    act('skill-check');
  },
  skup(v) {
    act('skill-update', { name: v }, 'Updated');
  },
  async edit(v) {
    try {
      const { text, skill: k } = await get('/api/skill?name=' + encodeURIComponent(v));
      dlg(
        `<h2>Edit ${E(v)}</h2><p><code>${E(k.where)}/SKILL.md</code></p>${k.repo && !k.copy ? `<p class="warn">This file belongs to your ${E(k.repo)} checkout, so saving changes that checkout.</p>` : k.copy ? '<p class="warn">The next update replaces this copy.</p>' : ''}${defCard(v)}<textarea id="ske" rows="14" style="margin:12px 0" aria-label="Skill text">${E(text)}</textarea>${ERR}${buttons('skok', 'Save', v)}`,
        true,
      );
    } catch (e) {
      toast(e.message, true);
    }
  },
  async skok(v) {
    try {
      const d = Object.fromEntries(
        Object.keys(DEF).map(k => [
          k,
          defsOf(k)
            .filter(n => n != v)
            .concat($(`[data-def=${k}]`).checked ? [v] : []),
        ]),
      );
      await post('skill-save', { name: v, text: $('#ske').value });
      await post('settings', { settings: { defaults: d } });
      await refresh();
      A.close();
      draw();
      toast('Saved. The version before is kept as a backup.');
    } catch (e) {
      formErr(e);
    }
  },
  addsk() {
    dlg(
      `<h2>Add skill</h2><div class="g"><label class="f" for="sf">How<select id="sf"><option value="claude">Let Claude write it</option><option value="new">Write it myself</option><option value="folder">Folder on this computer</option><option value="git">Git repository</option></select></label><label class="f" for="sn">Name<input id="sn" type="text" placeholder="For example: pos-tour-check" spellcheck="false"></label></div>
<label class="f" for="swhat" id="swhatl" style="margin-top:12px"><span>What should this skill do, and when should Claude use it?</span><textarea id="swhat" rows="6" placeholder="For example: Check that every new Point of Sale screen has a tour test. Look at the changed files, list the screens without a test and suggest one. Use it when I review a PR for Point of Sale."></textarea></label>
<label class="f" for="sp" id="spl" style="margin-top:12px"><span></span><input id="sp" type="text" spellcheck="false"></label><p class="mut" id="shelp" style="margin-top:8px"></p>${ERR}${buttons('addok', 'Add skill')}`,
    );
    A.skfrom();
  },
  skfrom() {
    const f = $('#sf').value,
      own = f == 'claude' || f == 'new';
    $('#swhatl').style.display = own ? '' : 'none';
    $('#spl').style.display = own ? 'none' : '';
    $('#spl span').textContent = f == 'git' ? 'Repository link' : 'Folder';
    $('#shelp').textContent = {
      claude: 'Claude writes it in the sandbox, which takes a minute or two. You check it before it is saved.',
      new: 'WorkLens makes the file with your description, and you write the rest.',
      folder: 'WorkLens links to this folder and does not copy it. Only add skills you trust.',
      git: 'WorkLens downloads it. Only add skills you trust.',
    }[f];
    $('#dlg .df button').innerHTML = ic(f == 'claude' ? P.spark : P.plus) + (f == 'claude' ? 'Create with Claude' : 'Add skill');
    $('#nerr').textContent = '';
  },
  async addok() {
    const n = $('#sn').value.trim(),
      f = $('#sf').value,
      own = f == 'claude' || f == 'new',
      text = $(own ? '#swhat' : '#sp').value;
    try {
      if (f == 'claude') await post('skill-draft', { name: n, text });
      else await post('skill-add', { name: n, from: f, text });
      A.close();
      await refresh();
      if (f == 'new') A.edit(n);
      else toast(f == 'claude' ? 'Claude is writing the skill. You can go on working' : 'Skill added');
    } catch (e) {
      formErr(e);
    }
  },
  skstop() {
    act('skill-draft-stop');
  },
  skdraft() {
    const d = S.draft;
    dlg(
      `<h2>Check ${E(d.name)}</h2><p class="mut">You asked for: ${E(shorten(d.what))}</p><textarea id="ske" rows="16" style="margin:12px 0" aria-label="Skill text" spellcheck="false">${E(d.text)}</textarea><label class="f" for="skch">Something to change? (optional)<input id="skch" type="text" placeholder="For example: make it shorter, and also check the translations"></label>${ERR}<div class="row">${B('sksave', 'Save skill', d.name, 'p')}${B('skask', 'Let Claude change it', d.name)}${B('close', 'Later')}</div>`,
      true,
    );
  },
  async sksave(v) {
    try {
      await post('skill-draft-save', { name: v, text: $('#ske').value });
      A.close();
      toast(`${v} is saved. You can choose it in reviews and tasks`);
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  async skask(v) {
    const text = $('#skch').value.trim();
    if (!text) {
      $('#skch').focus();
      return formErr(new Error('write what Claude should change'));
    }
    try {
      await post('skill-draft', { name: v, text, key: $('#ske').value });
      A.close();
      toast('Claude is changing the skill');
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
  skdrop() {
    dlg(`<h2>Discard the draft of ${E(S.draft.name)}?</h2><p>The text that Claude wrote is removed.</p>${ERR}${buttons('skdropok', 'Discard draft')}`);
  },
  async skdropok() {
    if (await act('skill-draft-drop', {}, 'Draft discarded')) A.close();
  },
  // two questions, with the buttons in another order, so a double click cannot answer both
  skdel(v) {
    const k = S.skills.find(k => k.name == v),
      n = S.reviews.filter(r => r.skills.includes(v)).length + S.tasks.filter(t => t.dev.skills.includes(v) || t.dev.checks.includes(v)).length;
    dlg(
      `<h2>Delete ${E(v)}?</h2><p>${GONE[k.delete](k)}</p>${n ? `<p class="warn" style="margin-top:8px">It is chosen in ${n} of your reviews and tasks. They go on without it.</p>` : ''}<div class="row">${B('skdel2', 'Delete skill', v, 'p')}${B('close', 'Cancel')}</div>`,
    );
  },
  skdel2(v) {
    dlg(
      `<h2>Are you sure?</h2><p>This is the last question. <b>${E(v)}</b> will be deleted.</p>${ERR}<div class="row">${B('close', 'No, keep it', '', '', 'autofocus')}${B('skdelok', 'Yes, delete it', v, 'p')}</div>`,
    );
    $('#dlg .df button').focus();
  },
  async skdelok(v) {
    try {
      await post('skill-delete', { name: v });
      A.close();
      toast(`${v} is deleted`);
      refresh();
    } catch (e) {
      formErr(e);
    }
  },
});
