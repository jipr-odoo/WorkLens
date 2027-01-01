'use strict';
// The buttons that start a review. The button itself starts at once; the arrow next to it
// asks for extra instructions first.

const runBtn = (a, t, c = '', off = '', d = '') =>
  `<span class="split run">${d ? Bi(a, t, '', c, d, off) : B(a, t, '', c, off)}<button class="${c}" data-a="withnote" data-v="${a}" ${off} title="Add instructions for Claude" aria-label="${t}, with extra instructions">${icon(CHEV)}</button></span>`;

Object.assign(A, {
  withnote(v) {
    const w = W(),
      extra = !w.dev && w.extra.trim(),
      t = w.dev ? 'Run self review' : 'Run review';
    dlg(
      `<h2>${t} with instructions</h2><label class="f" for="note1">What should Claude know or focus on?<textarea id="note1" rows="5" placeholder="For example: check only the refund flow, and look well at the rounding"></textarea></label><p class="mut" style="margin-top:8px">Used for this run only.${w.dev ? '' : ' For every run of this review, use Extra instructions in the Skills tab.'}</p>${extra ? `<div class="note" style="margin-top:10px"><b>Also used, from the Skills tab:</b><br>${E(extra)}</div>` : ''}${ERR}<div class="row">${Bi('runnote', t, v, 'p', P.spark)}${B('close', 'Cancel')}</div>`,
    );
  },
  runnote(v) {
    const text = $('#note1').value.trim();
    A.close();
    v == 'dself' ? cmdTell('dev-self', { text }) : claude('run-review', { text });
  },
});
