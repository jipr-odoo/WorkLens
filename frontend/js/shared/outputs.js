'use strict';
// One output large, with the one before and after it, and copying it.

let outAt = '';

const isGif = f => /\.gif$/i.test(f.name);

const copyName = f => ({ image: isGif(f) ? 'Copy GIF' : 'Copy image', video: 'Copy video', text: 'Copy text' })[f.kind];

const copied = f => ({ image: isGif(f) ? 'GIF copied' : 'Image copied', video: 'Video copied', text: 'Text copied' })[f.kind] + '. Paste it with Ctrl+V';

const outTile = (w, f) => {
  const u = outUrl(w, f.name),
    pic =
      f.kind == 'image'
        ? `<img src="${u}" alt="" loading="lazy">`
        : f.kind == 'video'
          ? `<video src="${u}" preload="metadata" muted></video>`
          : `<span class="ft">${E(f.name.includes('.') ? f.name.split('.').pop().toUpperCase() : 'FILE')}</span>`;
  return `<div class="oc">${B('out', pic + `<span>${E(f.name)}</span>`, f.name)}${f.kind ? `<button class="occ" data-a="outcopy" data-v="${E(f.name)}" title="${copyName(f)}" aria-label="${copyName(f)}: ${E(f.name)}">${icon(P.copy)}</button>` : ''}</div>`;
};

const outDlg = async () => {
  const w = W(),
    l = w.outs,
    i = l.findIndex(x => x.name == outAt),
    f = l[i];
  if (!f) return;
  const u = outUrl(w, f.name),
    at = outAt,
    side = (d, t, p) =>
      l.length > 1
        ? `<button class="og ${d > 0 ? 'r' : 'l'}" data-a="outnext" data-v="${d}" title="${t} (arrow key)" aria-label="${t}">${icon(p)}</button>`
        : '';
  let big = '<p>This kind of file opens outside WorkLens. Press Show the folder.</p>';
  if (f.kind == 'image') big = `<img src="${u}" alt="${E(f.name)}">`;
  if (f.kind == 'video') big = `<video src="${u}" controls autoplay muted></video>`;
  if (f.kind == 'text')
    try {
      const r = await fetch(u);
      if (!r.ok) throw Error('That file is gone');
      const t = await r.text();
      if (at != outAt) return; // you went on meanwhile
      big = `<pre tabindex="0">${E(t.slice(0, 300000))}${t.length > 300000 ? '\n... open the file from the folder to see the rest' : ''}</pre>`;
    } catch (e) {
      return toast(e.message, true);
    }
  dlg(
    `<h2>${E(f.name)}</h2><div class="ov" data-out="${E(f.name)}">${side(-1, 'Previous output', '<path d="M15 5l-7 7 7 7"/>')}${big}${side(1, 'Next output', '<path d="M9 5l7 7-7 7"/>')}</div><div class="row">${f.kind ? Bi('outcopy', copyName(f), f.name, 'p', P.copy) : ''}${B('outfolder', 'Show the folder')}${B('outdel', 'Delete file', f.name)}<span class="sp"></span><span class="mut">${i + 1} of ${l.length}</span></div>`,
    true,
  );
};

Object.assign(A, {
  out(v) {
    outAt = v;
    return outDlg();
  },
  async outnext(v) {
    const l = W().outs,
      i = l.findIndex(x => x.name == outAt);
    if (i < 0) return A.close();
    outAt = l[(i + +v + l.length) % l.length].name;
    await outDlg();
    $(`#dlg [data-a=outnext][data-v="${v}"]`)?.focus();
  },
  outcopy(v) {
    $('#omenu')?.remove();
    const f = W().outs.find(x => x.name == v);
    if (f) onW('copy-out', { name: v }, copied(f));
  },
});

document.addEventListener('keydown', e => {
  if (e.key == 'Escape' && $('#omenu')) {
    $('#omenu').remove();
    e.preventDefault();
    return;
  }
  if (!$('#dlg').open || !$('#dlg .ov') || e.target.matches('input,textarea,video')) return;
  if (e.key == 'ArrowRight') A.outnext(1);
  else if (e.key == 'ArrowLeft') A.outnext(-1);
  else if (e.ctrlKey && e.key == 'c' && !String(getSelection())) A.outcopy(outAt);
});

// the right click copies the picture or video itself, not its address
document.addEventListener('contextmenu', e => {
  $('#omenu')?.remove();
  const n = (e.target.closest('.oc')?.querySelector('[data-a=out]') || e.target.closest('.proof'))?.dataset.v || e.target.closest('.ov')?.dataset.out,
    f = n && W()?.outs?.find(x => x.name == n);
  if (!f?.kind || f.kind == 'text') return;
  e.preventDefault();
  const d = $('#dlg').open && $('#dlg');
  (d || document.body).insertAdjacentHTML(
    'beforeend',
    `<div id="omenu">${Bi('outcopy', copyName(f), n, 'q', P.copy)}${B('outfolder', 'Show the folder', '', 'q')}</div>`,
  );
  const m = $('#omenu'),
    b = d ? d.getBoundingClientRect() : { left: 0, top: 0 };
  m.style.left = Math.min(e.clientX, innerWidth - m.offsetWidth - 8) - b.left + 'px';
  m.style.top = Math.min(e.clientY, innerHeight - m.offsetHeight - 8) - b.top + 'px';
});

addEventListener('pointerdown', e => e.target.closest?.('#omenu') || $('#omenu')?.remove());
addEventListener('blur', () => $('#omenu')?.remove());
document.addEventListener('click', e => e.target.closest?.('#omenu button') && $('#omenu')?.remove());
