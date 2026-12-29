'use strict';
// Who made this app. Small on the page, the rest only when asked.

const ABOUT = `<dl class="ab"><dt>Made by</dt><dd>Jitendra Prajapat (jipr)</dd><dt>License</dt><dd>MIT, free to use and change</dd><dt>Source code</dt><dd>${B('source', 'github.com/jipr-odoo/WorkLens', '', 'q lnk')}</dd></dl>`;

const byMark = () =>
  `<div class="by1">${upNew() && !S.update.big ? B('about', `Update ${E(S.update.next)}`, '', 'upd1') : ''}<button data-a="about" title="About WorkLens" aria-label="About WorkLens, made by jipr">${icon(DEV)}<b>&lt;</b><span>jipr</span><b>/&gt;</b></button></div>`;

Object.assign(A, {
  source() {
    act('open-source');
  },
  about: () => aboutDlg(),
});
