'use strict';
// New task: its text, files and suggested branch name.

let N = []; // for the New task window: {id, name, url}

const inNew = () => $('#dlg').open && !!$('#ndrop');

async function addFiles(l) {
  const ids = [];
  for (const f of l)
    try {
      if (f.id) {
        ids.push(f);
        continue;
      }
      const name = f.name && f.name != 'image.png' ? f.name : `Screenshot ${new Date().toTimeString().slice(0, 8).replace(/:/g, '.')}.png`;
      const r = await fetch('/upload?name=' + encodeURIComponent(name), { method: 'PUT', body: f }),
        j = await r.json();
      if (!r.ok) throw Error(j.error);
      ids.push({ ...j, url: f.type.startsWith('image/') ? URL.createObjectURL(f) : '' });
    } catch (e) {
      toast(UPPER(e.message), true);
    }
  if (!ids.length) return;
  if (inNew()) {
    N.push(...ids);
    showNew();
    toast(plural(ids.length, 'file') + ' added');
  } else onT('dev-attach', { ids: ids.map(x => x.id) }, plural(ids.length, 'file') + ' added');
}

const showNew = () => {
  $('#ndrop .atts').innerHTML = atts(N, a => a.url);
};

const takesFiles = () => inNew() || (!$('#dlg').open && U.page == 'dev' && Task() && devTab(Task()) == 'task');

document.addEventListener('paste', async e => {
  if (!S || !takesFiles()) return;
  const l = [...(e.clipboardData?.files || [])],
    text = e.clipboardData?.getData('text/plain');
  if (l.length && !text) {
    e.preventDefault();
    return addFiles(l);
  }
  if (!text)
    try {
      const j = await post('dev-paste');
      addFiles([{ ...j, url: '' }]);
    } catch {} // the window did not hand the picture over, so WorkLens reads it itself
});

document.addEventListener('dragover', e => {
  if (S && [...(e.dataTransfer?.types || [])].includes('Files')) {
    e.preventDefault();
    e.dataTransfer.dropEffect = takesFiles() ? 'copy' : 'none';
  }
});

document.addEventListener('drop', e => {
  if (e.dataTransfer?.files?.length) {
    e.preventDefault();
    if (S && takesFiles()) addFiles([...e.dataTransfer.files]);
  }
});

const suggest = () => {
  const n = $('#nname')
      .value.toLowerCase()
      .replace(/ß/g, 'ss')
      .normalize('NFKD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
      .slice(0, 50)
      .replace(/-$/, ''),
    b = $('#nbase').value.trim();
  return n && b ? [b, n, S.settings.ending].filter(Boolean).join('-') : '';
};

const fromMine = () => $('[data-a=dfrom][data-v=branch]')?.getAttribute('aria-pressed') == 'true';

Object.assign(A, {
  dnew() {
    N = [];
    const l = [...new Set(['master', ...S.tasks.map(t => t.base), ...S.reviews.map(r => r.base)])].filter(b => /^(master|(saas-)?\d+\.\d+)$/.test(b));
    dlg(`<h2>New task</h2><div class="row" role="group" aria-label="Start from">${[
      ['spec', 'A task or spec'],
      ['branch', 'A branch I already have'],
    ]
      .map(([v, t], i) => B('dfrom', t, v, '', `aria-pressed="${!i}"`))
      .join('')}</div>
<label class="f" for="nname" style="margin-top:14px">Short name<input type="text" id="nname" placeholder="Split bill by guest" autocomplete="off"><span class="mut" style="font-weight:400">Only a label for the task list and its folder.</span></label>
<div class="g"><label class="f" for="nbase">Target branch<input type="text" id="nbase" list="bases" value="master" autocomplete="off" spellcheck="false"><datalist id="bases">${l.map(b => `<option value="${E(b)}">`).join('')}</datalist></label><label class="f" for="nbranch">Branch name<input type="text" id="nbranch" autocomplete="off" spellcheck="false" placeholder="Suggested from the short name"></label></div><p class="mut" id="nbhint">This is a suggestion, so change it if you want. WorkLens makes the branch only at your first commit, and asks you before.</p>
<label class="f" for="nspec" id="lspec" style="margin-top:14px"><span id="tspec">Paste the task, spec or bug report</span><textarea id="nspec" rows="6" placeholder="You can paste text, photos and screenshots here"></textarea></label><div id="ndrop" style="margin-top:10px">${dropBox('')}</div>
<p class="mut" style="margin-top:14px">Claude gets ${R.join(', ')}, all on the target branch. Your own checkouts stay as they are.</p>${ERR}${buttons('dcreate', 'Create task')}`);
  },
  dfrom(v) {
    document.querySelectorAll('[data-a=dfrom]').forEach(b => b.setAttribute('aria-pressed', b.dataset.v == v));
    const own = v == 'branch',
      b = $('#nbranch');
    if (own && !b.dataset.typed) b.value = '';
    if (!own && !b.dataset.typed) b.value = suggest();
    b.placeholder = own ? 'master-pos-split-bill-abcd' : 'Suggested from the short name';
    $('#nbhint').textContent = own
      ? 'A branch on this computer or on GitHub. In a repository that has no branch with this name, WorkLens asks you before it makes one.'
      : 'This is a suggestion, so change it if you want. WorkLens makes the branch only at your first commit, and asks you before.';
    $('#tspec').textContent = own ? 'What should Claude do next? (optional)' : 'Paste the task, spec or bug report';
  },
  async dcreate() {
    try {
      await post('dev-create', {
        task: {
          title: $('#nname').value,
          branch: $('#nbranch').value,
          base: $('#nbase').value,
          spec: $('#nspec').value,
          mine: fromMine(),
          files: N.map(x => x.id),
        },
      });
      A.close();
      stay();
      U.page = 'dev';
      U.dq = '';
      draw();
      if ($('aside')) $('aside').scrollTop = 0;
    } catch (e) {
      formErr(e);
    }
  },
  attadd() {
    const i = document.createElement('input');
    i.type = 'file';
    i.multiple = true;
    i.onchange = () => addFiles([...i.files]);
    i.click();
  },
  attdel(v) {
    if (inNew()) {
      N.splice(v, 1);
      showNew();
    } else onT('dev-detach', { name: Task().dev.files[v].name }, 'File removed');
  },
});
