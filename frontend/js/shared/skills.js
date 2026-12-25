'use strict';
// Skills: the page, and the lists to choose from.

// your own review skill when you have one, otherwise the one from Odoo
const reviewSkill = () => S.skills.find(k => k.own && !k.ui && /(^|-)review$/.test(k.name))?.name || 'odoo-review';

const skillRow = (k, id, attr, on) =>
  `<label class="sk"><input type="checkbox" id="${id}-${E(k.name)}" ${attr}="${id}" value="${E(k.name)}" ${on ? 'checked' : ''}><span><b>${E(k.name)}</b>${k.own ? ' <span class="mut">Your own skill</span>' : ''}<br><span class="mut">${E(shorten(k.desc))}</span></span></label>`;

const skillList = (sel, id) =>
  S.skills
    .filter(k => !k.ui)
    .map(k => skillRow(k, id, 'data-c', sel.includes(k.name)))
    .join('');

const isCheck = k => !k.ui && /review|guideline|security|lint|check/.test(k.name);

// the same for a task, with the most useful ones first
const pickSkills = (sel, id, rank) =>
  S.skills
    .filter(k => !k.ui)
    .sort((x, y) => rank(y) - rank(x))
    .map(k => skillRow(k, id, 'data-dsk', sel.includes(k.name)))
    .join('');

const skillsPage = () =>
  `<main class="full"><div style="max-width:980px;margin:auto"><div class="row"><h1>Skills</h1><span class="sp"></span>${B('skcheck', 'Check for updates')}${S.skills.some(k => k.update) ? B('skup', 'Update all') : ''}${B('addsk', 'Add skill', '', 'p')}</div><p class="mut" style="margin:8px 0 12px">Skills found on this computer. Updates never change your own skills or your checked out branches.</p>${working(S.job)}${S.skills.map(k => `<div class="sk" style="grid-template-columns:minmax(0,1fr) auto"><div><b>${E(k.name)}</b> <span class="${k.update ? 'warn' : 'mut'}">${k.own ? 'Your own skill' : k.update ? 'Update available' : k.copy ? 'Updated copy' : 'From ' + E(k.repo)}</span><br><span class="mut">${E(shorten(k.desc))}</span><br><code>${E(k.where)}</code></div><div class="row">${k.update ? B('skup', 'Update', k.name) : ''}${B('edit', 'Edit', k.name)}</div></div>`).join('')}</div></main>`;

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
        `<h2>Edit ${E(v)}</h2><p><code>${E(k.where)}/SKILL.md</code></p>${k.repo && !k.copy ? `<p class="warn">This file belongs to your ${E(k.repo)} checkout, so saving changes that checkout.</p>` : k.copy ? '<p class="warn">The next update replaces this copy.</p>' : ''}<textarea id="ske" rows="18" style="margin:12px 0" aria-label="Skill text">${E(text)}</textarea>${ERR}${buttons('skok', 'Save', v)}`,
        true,
      );
    } catch (e) {
      toast(e.message, true);
    }
  },
  async skok(v) {
    try {
      await post('skill-save', { name: v, text: $('#ske').value });
      A.close();
      toast('Saved. The version before is kept as a backup.');
    } catch (e) {
      formErr(e);
    }
  },
  addsk() {
    dlg(
      `<h2>Add skill</h2><div class="g"><label class="f" for="sf">From<select id="sf"><option value="folder">Folder on this computer</option><option value="git">Git repository</option><option value="new">Write a new one</option></select></label><label class="f" for="sn">Name<input id="sn" type="text"></label></div><label class="f" for="sp">Folder or repository link<input id="sp" type="text"></label><p class="mut" style="margin-top:8px">It is added to ~/.claude/skills, so Claude finds it outside WorkLens too. Only add skills you trust.</p>${ERR}${buttons('addok', 'Add skill')}`,
    );
  },
  async addok() {
    const n = $('#sn').value.trim(),
      f = $('#sf').value;
    try {
      await post('skill-add', { name: n, from: f, text: $('#sp').value });
      A.close();
      await refresh();
      if (f == 'new') A.edit(n);
      else toast('Skill added');
    } catch (e) {
      formErr(e);
    }
  },
});
