'use strict';
// How a comment will look on the PR. It is drawn here; nothing goes to GitHub.

const mdLine = t =>
  t
    .split(/(`[^`\n]+`)/)
    .map((x, i) =>
      i % 2
        ? `<code>${E(x.slice(1, -1))}</code>`
        : E(x)
            .replace(/\[([^\]\n]+)\]\((https?:[^)\s]+)\)/g, '<span class="a" title="$2">$1</span>')
            .replace(/\*\*([^*\n]+)\*\*/g, '<b>$1</b>')
            .replace(/(^|[\s(])[*_]([^*_\n]+)[*_](?=$|[\s).,:;!?])/gm, '$1<i>$2</i>'),
    )
    .join('');

// one paragraph, list, title or quote after the other
function mdText(t) {
  const out = [];
  let kind = '',
    l = [];
  const end = () => {
    if (l.length) out.push(kind == 'p' ? `<p>${l.map(mdLine).join('<br>')}</p>` : `<${kind}>${l.map(x => `<li>${mdLine(x)}</li>`).join('')}</${kind}>`);
    l = [];
  };
  for (const x of t.split('\n')) {
    const li = x.match(/^\s*([-*+]|\d+[.)])\s+(.*)/),
      h = x.match(/^#{1,6}\s+(.*)/),
      q = x.match(/^>\s?(.*)/),
      k = li ? (/\d/.test(li[1]) ? 'ol' : 'ul') : 'p';
    if (h || q || !x.trim()) {
      end();
      if (h) out.push(`<p><b>${mdLine(h[1])}</b></p>`);
      if (q) out.push(`<blockquote>${mdLine(q[1])}</blockquote>`);
      continue;
    }
    if (!li && kind != 'p' && l.length) {
      l[l.length - 1] += ' ' + x.trim(); // goes on with the last point
      continue;
    }
    if (k != kind) end();
    kind = k;
    l.push(li ? li[2] : x);
  }
  end();
  return out.join('');
}

const suggested = (was, text) => {
  const now = text == '' ? [] : text.replace(/\n$/, '').split('\n'),
    row = (c, l) => `<div class="${c}">${E(l) || ' '}</div>`;
  return `<div class="sg"><b>Suggested change</b>${was.map(l => row('rm', l)).join('')}${now.map(l => row('ad', l)).join('')}</div>`;
};

function md(t, was) {
  let out = '',
    at = 0;
  for (const m of t.matchAll(/^(`{3,})([^\n`]*)\n([\s\S]*?)(?:^\1`*[ \t]*$|$(?![\s\S]))/gm)) {
    out += mdText(t.slice(at, m.index)) + (m[2].trim() == 'suggestion' ? suggested(was, m[3]) : `<pre>${E(m[3])}</pre>`);
    at = m.index + m[0].length;
  }
  return out + mdText(t.slice(at));
}

const linesKey = (w, f) => [w.name, f.id, w.prs[f.repo]?.head, f.path, f.startLine, f.line].join(' ');

async function loadLines(w, f) {
  const k = linesKey(w, f);
  if (U.lines[k]) return;
  U.lines[k] = { wait: true, l: [] };
  try {
    U.lines[k] = { l: await get(`/api/lines?review=${encodeURIComponent(w.name)}&id=${f.id}`) };
  } catch (e) {
    U.lines[k] = { l: [], bad: e.message };
  }
  const on = document.activeElement?.dataset.a == 'eye';
  draw();
  if (on) $('[data-a=eye]')?.focus();
}

function onGitHub(w, f) {
  const c = U.lines[linesKey(w, f)];
  if (!c) setTimeout(() => loadLines(w, f));
  const l = c?.l || [],
    was = l.filter(x => x.k != 'd' && x.n >= (f.startLine || f.line) && x.n <= f.line).map(x => x.t),
    me = S.gh.user || 'You';
  return `<div class="gh" role="region" aria-label="How the comment looks on the PR"><div class="hk"><b>${E(f.path)}</b>${l.map(x => `<div class="${{ a: 'ad', d: 'rm' }[x.k] || ''}"><i>${x.n || ''}</i>${E(x.t) || ' '}</div>`).join('')}${c?.bad ? `<p class="mut">The code could not be read: ${E(c.bad)}</p>` : ''}</div><div class="who"><i>${E(me[0].toUpperCase())}</i><b>${E(me)}</b></div><div class="md">${md(f.comment, was)}</div></div>`;
}

const commentBox = (w, f) =>
  `<div class="cmh"><label ${U.eye ? '' : 'for="msg"'}>${U.eye ? 'How it will look on the PR' : 'Comment for the PR (edit before using)'}</label>${U.eye ? Bi('eye', 'Edit', '', '', P.fill) : B('eye', '', '', '', 'title="See how it will look on the PR" aria-label="See how it will look on the PR"')}</div>${U.eye ? onGitHub(w, f) : `<textarea id="msg" rows="8">${E(f.comment)}</textarea>`}`;

Object.assign(A, {
  eye() {
    U.eye = !U.eye;
    draw();
    $('[data-a=eye]').focus();
  },
});
