'use strict';
// New review, and adding or removing PRs and repositories.

Object.assign(A, {
  new() {
    dlg(
      `<h2>New review</h2><p class="mut" style="margin:4px 0">Paste a PR link or number. One is enough; add the others if the change spans repositories.</p><div style="display:grid;gap:12px;margin:14px 0">${R.map(r => `<label class="f" for="pr-${r}">${UPPER(r)} PR<input type="text" id="pr-${r}" placeholder="Link or number"></label>`).join('')}</div><div class="row">${B('match', 'Find matching branches in the other repositories', '', 'q')}${B('repoadd', 'Add another repository', '', 'q')}</div><label class="f" for="nrb" style="margin-top:12px">Runbot link (optional)<input type="text" id="nrb" inputmode="url" placeholder="https://runbot.odoo.com/runbot/bundle/..."><span class="mut" style="font-weight:400">Leave empty to search Runbot by branch name.</span></label><div class="g"><label class="f" for="nn">Worktree name<input type="text" id="nn" placeholder="Taken from the branch name"></label><label class="f" for="nb">Target branch<input type="text" id="nb" placeholder="Taken from the PR"></label></div><h3>Skills</h3>${skillList(
        defsOf('reviews').reduce((l, n) => tickSkill(l, n, true), []),
        'nsk',
      )}${ERR}${buttons('create', 'Create and check out')}`,
    );
  },
  async match() {
    const r = R.find(r => $('#pr-' + r).value.trim()),
      m = r && $('#pr-' + r).value.match(/(\d+)\D*$/);
    $('#nerr').textContent = '';
    try {
      if (!m) throw Error('Enter one PR first.');
      toast('Looking for the same branch name');
      const f = await post('match', { repo: r, num: +m[1] });
      for (const k in f) if (!$('#pr-' + k).value) $('#pr-' + k).value = f[k];
      toast(Object.keys(f).length ? 'Found in ' + Object.keys(f).join(' and ') : 'No matching PR in the other repositories');
    } catch (e) {
      formErr(e);
    }
  },
  async create() {
    try {
      await post('create', {
        new: {
          prs: Object.fromEntries(R.map(r => [r, $('#pr-' + r).value])),
          name: $('#nn').value,
          base: $('#nb').value.trim(),
          runbot: $('#nrb').value,
          skills: [...document.querySelectorAll('[data-c=nsk]:checked')].map(e => e.value),
        },
      });
      A.close();
      stay();
      U.page = 'work';
      U.full = false;
      U.q = '';
      draw();
      if ($('aside')) $('aside').scrollTop = 0;
    } catch (e) {
      formErr(e);
    }
  },
  addpr(v) {
    dlg(
      `<h2>Add the ${E(v)} PR</h2><label class="f" for="apr">PR link or number<input id="apr" type="text" placeholder="Link or number"></label><p class="mut" style="margin-top:10px">It is checked out in this review. Your findings stay.</p>${ERR}${buttons('addprok', 'Add PR', v)}`,
    );
  },
  async addprok(v) {
    try {
      await post('add-pr', { review: W().name, repo: v, text: $('#apr').value });
      A.close();
    } catch (e) {
      formErr(e);
    }
  },
  repoadd(v) {
    dlg(
      `<h2>Add repository</h2><div class="g"><label class="f" for="rl">${v ? 'PR link, repository link or name' : 'GitHub link or name'}<input id="rl" type="text" placeholder="odoo/documentation"></label><label class="f" for="rn">Folder name (optional)<input id="rn" type="text" placeholder="Taken from the link"></label></div><p class="mut" style="margin-top:10px">If this folder is already in <code>${E(S.settings.root)}</code>, WorkLens uses it. Otherwise it downloads the repository there. Your SSH key must be able to read it.${v ? ' With a PR link, that PR is also added to this review.' : ''}</p>${ERR}${buttons('repook', 'Add repository', v || '')}`,
    );
  },
  async repook(v) {
    try {
      await post('repo-add', { review: v, text: $('#rl').value, name: $('#rn').value });
      A.close();
      if (!v) A.page('settings:reviews');
    } catch (e) {
      formErr(e);
    }
  },
  repodel(v) {
    dlg(
      `<h2>Remove ${E(v)} from the list?</h2><p style="margin:6px 0 14px">Its folder on your computer stays. You can add it again later.</p>${buttons('repodelok', 'Remove', v)}`,
    );
  },
  repodelok(v) {
    A.close();
    act('repo-remove', { repo: v }, v + ' was removed from the list');
  },
  // v: the review whose icon was pressed in the list, or empty for the open one. U.del keeps the name until the user confirms
  async del(v) {
    const w = v ? S.reviews.find(r => r.name == v) : W();
    if (!w) return;
    U.del = w.name;
    const l = ownDbs(w),
      row = (k, t) => `<li>${t} <span class="mut" id="sz-${k}"></span></li>`;
    dlg(
      `<h2>Remove ${E(w.name)}?</h2><p style="margin:6px 0">Everything made for this review is deleted for good:</p><ul style="padding-left:20px;margin:8px 0 12px;display:grid;gap:6px">${row('code', 'The checked out code (worktrees)')}${row('out', `Outputs: ${plural(w.outs.length, 'file')} such as pictures and videos`)}${row('talk', 'Findings, comments and Claude conversations')}</ul>${l.length ? `<label class="sk"><input type="checkbox" id="dropdb" checked><span>${l.length > 1 ? 'Databases' : 'Database'} and filestore ${l.map(d => `<code>${E(d)}</code>`).join(', ')} <span class="mut" id="sz-db"></span></span></label>` : ''}<p id="sz-all" class="mut">Counting the space</p><p class="mut">The PRs on GitHub, your main checkouts and your own databases are not touched.</p>${ERR}${buttons('delok', 'Remove review')}`,
    );
    try {
      const z = await post('sizes', { review: w.name });
      if (!$('#sz-all') || U.del != w.name) return;
      for (const k of ['code', 'out', 'talk', 'db']) if ($('#sz-' + k)) $('#sz-' + k).textContent = '(' + size(z[k]) + ')';
      $('#sz-all').textContent = `Frees about ${size(z.code + z.out + z.talk + z.db)}.`;
    } catch {
      if ($('#sz-all')) $('#sz-all').textContent = '';
    }
  },
  async delok(v) {
    const drop = v ? v == 'drop' : !!$('#dropdb')?.checked,
      n = U.del;
    try {
      await post('remove', { review: n, force: !!v, dropDB: drop });
      A.close();
      toast(n + ' was removed');
      dropTerms(n);
    } catch (e) {
      const m = e.message.match(/^unsaved:(.*)/);
      if (m)
        dlg(
          `<h2>There is work in ${E(n)}</h2><p style="margin:6px 0">These worktrees have changes or files that are not in the PR: <b>${E(m[1])}</b>. Removing the review deletes them for good.</p>${buttons('delok', 'Delete them and remove', drop ? 'drop' : 'keep')}`,
        );
      else {
        A.close();
        toast(e.message, true);
      }
    }
  },
});
