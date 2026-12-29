'use strict';
// Conflicts with the target branch: the mark on a repository, and the popup with the lines.

const WARN = '<path d="M12 4L2.500 20h19zM12 10v4.500M12 17.300v.1"/>';

// [files, target branch, PR number] of one repository of a review or task
const clashOf = (w, r) => (w.dev ? [(!w.scan?.[r]?.rebasing && w.scan?.[r]?.clash) || [], w.bases[r]] : [w.prs[r]?.clash || [], w.prs[r]?.base, w.prs[r]?.num]);

const clashes = w => R.filter(r => !w.prs?.[r]?.closed && clashOf(w, r)[0].length);

const clashChip = (w, r) =>
  clashes(w).includes(r)
    ? `<span class="cf" title="Conflicts with ${E(clashOf(w, r)[1])} in ${plural(clashOf(w, r)[0].length, 'file')}">${icon(WARN)}Conflicts</span>`
    : '';

const clashMenu = (w, r) => (clashes(w).includes(r) ? Bi('clash', `See conflicts (${plural(clashOf(w, r)[0].length, 'file')})`, r, 'bad', WARN) : '');

const side = (l, k) => l.map(t => `<div class="${k}"><i></i>${E(t)}</div>`).join('') || `<div class="${k}"><i></i>(removed)</div>`;

Object.assign(A, {
  clash(r) {
    const w = W(),
      [l, base, num] = clashOf(w, r);
    dlg(
      `<h2>${r}${num ? ' #' + num : ''} conflicts with ${E(base)}</h2><p class="mut" style="margin:2px 0 6px">${plural(l.length, 'file')} changed both ${w.dev ? 'in your branch' : 'in this PR'} and in ${E(base)}, at the same place. ${w.dev ? 'Fetch and rebase to solve it before you push.' : 'GitHub cannot merge this PR until its developer solves it.'}</p>${l
        .map(
          f =>
            `<p style="margin-top:14px"><code>${E(f.path)}</code></p>${f.theirs.length + f.ours.length ? `<div class="diff cfd"><div class="hh">In ${E(base)}</div>${side(f.theirs, 'd')}<div class="hh">In ${w.dev ? 'your branch' : 'this PR'}</div>${side(f.ours, 'a')}</div>` : '<p class="mut">One side deleted or renamed this file, or it is not text.</p>'}`,
        )
        .join(
          '',
        )}<div class="row">${w.dev ? Bi('clashgo', 'Fetch and rebase', r, 'p', I.rebase) : B('copynote', 'Copy note for the developer', r, 'p') + Bi('clashgo', 'Rebase my copy', r, '', I.rebase, 'title="Only the folder on this computer. The PR on GitHub stays as it is."')}${B('close', 'Close')}</div>`,
    );
  },
  clashgo(r) {
    A.close();
    W().dev ? A.drebase() : A.rebase(r);
  },
  copynote(r) {
    const [l, base] = clashOf(W(), r),
      t = `This PR has conflicts with ${base} in:\n${l.map(f => `- \`${f.path}\``).join('\n')}\n\nCould you rebase it on the latest ${base}?`;
    A.close();
    act('copy', { text: t }, 'Note copied. Paste it on the PR yourself.');
  },
});
