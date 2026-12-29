'use strict';
// Who made this app. Small on the page, the rest only when asked.

const ABOUT = `<dl class="ab"><dt>Made by</dt><dd>Jitendra Prajapat (jipr)</dd><dt>License</dt><dd>MIT, free to use and change</dd><dt>Source code</dt><dd>${B('source', 'github.com/jipr-odoo/WorkLens', '', 'q')}</dd></dl>`;

const byMark = () =>
  `<div class="by1"><button data-a="about" title="About WorkLens" aria-label="About WorkLens, made by jipr">${icon(DEV)}<b>&lt;</b><span>jipr</span><b>/&gt;</b></button></div>`;

Object.assign(A, {
  source() {
    act('open-source');
  },
  about() {
    dlg(
      `<h2>About WorkLens</h2><p style="margin:4px 0 10px">Review Odoo PRs and develop Odoo tasks in one place. Each one gets its own folder, server and terminal, and Claude helps with your own skills.</p><p class="mut" style="margin-bottom:16px">WorkLens only reads from GitHub. Comments and pushes are always yours.</p>${ABOUT}<div class="row">${B('close', 'Close')}</div>`,
    );
  },
});
