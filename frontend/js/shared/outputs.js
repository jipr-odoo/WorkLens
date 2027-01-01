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

const outFull = () => $('#dlg').open && $('#dlg').classList.contains('fs');

const fullSay = () => {
  const b = $('#dlg .ofs'),
    on = outFull();
  if (!b) return;
  b.innerHTML = icon(on ? '<path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5"/>' : '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>');
  b.title = on ? 'Leave full screen (Esc)' : 'Full screen (F)';
  b.ariaLabel = on ? 'Leave full screen' : 'Full screen';
};

// only what is inside the full screen part can be seen then
const fullPart = () => document.fullscreenElement?.matches('#dlg .db') && document.fullscreenElement;

const setFull = on => {
  $('#dlg').classList.toggle('fs', on);
  fullSay();
  if (on)
    $('#dlg .db')
      .requestFullscreen?.()
      .catch(() => {}); // without it, the output fills the window
  else if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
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
  const inside = `${side(-1, 'Previous output', '<path d="M15 5l-7 7 7 7"/>')}${big}${side(1, 'Next output', '<path d="M9 5l7 7-7 7"/>')}${f.kind == 'image' || f.kind == 'video' || outFull() ? `<button class="ofs" data-a="outfull"></button>` : ''}<span class="ofn">${E(f.name)}, ${i + 1} of ${l.length}</span>`,
    row = `${f.kind ? Bi('outcopy', copyName(f), f.name, 'p', P.copy) : ''}${B('outfolder', 'Show the folder')}${B('outdel', 'Delete file', f.name)}<span class="sp"></span><span class="mut">${i + 1} of ${l.length}</span>`;
  if (outFull()) {
    // in place, so the screen stays full
    $('#dt').textContent = f.name;
    $('#dlg .ov').dataset.out = f.name;
    $('#dlg .ov').innerHTML = inside;
    $('#dlg .df .row').innerHTML = row;
  } else dlg(`<h2>${E(f.name)}</h2><div class="ov" data-out="${E(f.name)}">${inside}</div><div class="row">${row}</div>`, true);
  fullSay();
};

Object.assign(A, {
  out(v) {
    outAt = v;
    return outDlg();
  },
  outfull() {
    setFull(!outFull());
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
  if (e.key == 'f' && !e.ctrlKey && !e.altKey && $('#dlg .ofs')) A.outfull();
  else if (e.key == 'ArrowRight') A.outnext(1);
  else if (e.key == 'ArrowLeft') A.outnext(-1);
  else if (e.ctrlKey && e.key == 'c' && !String(getSelection())) A.outcopy(outAt);
});

// Esc leaves only the full screen, and the next one closes the popup
$('#dlg').addEventListener('keydown', e => {
  if (e.key != 'Escape' || !outFull() || $('#omenu')) return;
  e.preventDefault();
  setFull(false);
});

document.addEventListener('fullscreenchange', () => document.fullscreenElement || (outFull() && setFull(false)));

$('#dlg').addEventListener('close', () => document.fullscreenElement && document.exitFullscreen().catch(() => {}));

// the right click copies the picture or video itself, not its address
document.addEventListener('contextmenu', e => {
  $('#omenu')?.remove();
  const n = (e.target.closest('.oc')?.querySelector('[data-a=out]') || e.target.closest('.proof'))?.dataset.v || e.target.closest('.ov')?.dataset.out,
    f = n && W()?.outs?.find(x => x.name == n);
  if (!f?.kind || f.kind == 'text') return;
  e.preventDefault();
  const d = $('#dlg').open && $('#dlg');
  (fullPart() || d || document.body).insertAdjacentHTML(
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
