// Finds the line on "Files changed", opens the comment box and types the
// prepared comment, for one finding or several. It never presses a submit button.
(() => {
  if (window.worklensAlive?.()) return; // already here; after an update the old copy is no longer alive
  window.worklensAlive = () => { try { return !!chrome.runtime?.id } catch { return false } };
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const until = async (f, ms, go = () => true) => { for (const end = Date.now() + ms; Date.now() < end && go(); await sleep(200)) { const v = f(); if (v) return v } return null };
  const ready = new Promise(r => document.readyState === 'loading' ? document.addEventListener('DOMContentLoaded', r, {once: true}) : r());
  let job = 0; // a newer finding stops the one before it

  function note(text, next) {
    let n = document.getElementById('worklens-note');
    if (!n) {
      n = document.createElement('div'); n.id = 'worklens-note'; n.setAttribute('role', 'status');
      n.style.cssText = 'position:fixed;right:20px;bottom:20px;z-index:9999;max-width:340px;background:#0b5d63;color:#fff;padding:12px 16px;border-radius:12px;font:14px/1.45 system-ui;box-shadow:0 8px 28px #0006;cursor:pointer';
      n.title = 'Click to hide'; n.onclick = () => n.remove(); document.body.append(n);
    }
    n.textContent = text;
    if (next) {
      const b = document.createElement('button'); b.type = 'button'; b.textContent = next.label;
      b.style.cssText = 'display:block;margin-top:10px;padding:7px 14px;border:0;border-radius:8px;background:#fff;color:#0b5d63;font:600 14px system-ui;cursor:pointer';
      b.onclick = e => { e.stopPropagation(); next.go() }; n.append(b);
    }
  }
  // GitHub has had several page layouts, so try each known way to find the line.
  function findLine(f) {
    const id = `${f.anchor}R${f.line}`;
    const hit = document.getElementById(id) || document.querySelector(`[data-line-anchor="${id}"]`);
    const box = document.getElementById(f.anchor);
    const cell = hit || box?.querySelector(`td[data-line-number="${f.line}"][data-diff-side="right"], td.blob-num-addition[data-line-number="${f.line}"], td.blob-num-context[data-line-number="${f.line}"]:nth-child(2)`);
    return cell?.closest('tr') || null;
  }
  const boxes = () => [...document.querySelectorAll('textarea')].filter(t => t.offsetParent && !t.readOnly && !t.disabled);
  // The + button may only exist while the mouse is over the line.
  function plus(row) {
    for (const t of ['pointerover', 'mouseover', 'mousemove']) row.querySelectorAll('td').forEach(c => c.dispatchEvent(new MouseEvent(t, {bubbles: true})));
    const all = [...row.querySelectorAll('button.add-line-comment, button.js-add-line-comment, button[aria-label*="comment" i], button[data-testid*="comment" i]')].filter(b => !b.form && !b.closest('form'));
    return all.find(b => b.dataset.side === 'right') || all.findLast(b => b.dataset.side !== 'left'); // side by side has one for each side
  }
  function type(box, text) {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(box, text);
    box.dispatchEvent(new Event('input', {bubbles: true})); box.dispatchEvent(new Event('change', {bubbles: true}));
    box.scrollIntoView({block: 'center'}); box.focus({preventScroll: true});
  }
  const several = f => f.start > 0 && f.start < f.line, where = f => several(f) ? `lines ${f.start} to ${f.line}` : `line ${f.line}`;
  const rangeTip = 'Where a comment is meant for several lines, check that GitHub shows those lines above the box.';

  // Opens the box for one finding and types its comment. Returns the box.
  // With wait, you get time to open the box yourself when that did not work.
  async function place(f, go, wait, next) {
    const same = boxes().find(t => t.value.trim() === f.comment.trim());
    if (same) { same.scrollIntoView({block: 'center'}); same.focus({preventScroll: true}); return same }
    if (location.hash !== '#' + f.hash) location.hash = f.hash; // marks the lines, as GitHub does for a link
    const before = new Set(boxes());
    const row = await until(() => { const r = findLine(f); if (!r) document.getElementById(f.anchor)?.scrollIntoView({block: 'start'}); return r }, wait ? 20000 : 8000, go);
    if (!go()) return null;
    const fresh = () => boxes().find(t => !before.has(t) && !t.value);
    let box = null;
    if (row) {
      row.scrollIntoView({block: 'center'}); row.style.outline = '2px solid #0b5d63'; setTimeout(() => { row.style.outline = '' }, 6000);
      await sleep(400);
      (await until(() => plus(row), 2500, go))?.click();
      box = await until(fresh, 4000, go);
    }
    if (!box && wait && go()) {
      note(`${several(f) ? `Drag the + from line ${f.start} to line ${f.line}` : `Click the + next to line ${f.line}`} in ${f.path}. WorkLens fills the comment when the box opens.`, next);
      box = await until(fresh, 180000, go);
    }
    if (!box || !go()) return null;
    type(box, f.comment);
    return box;
  }
  async function one(f) {
    const me = ++job, go = () => me === job;
    await ready;
    note(`WorkLens is looking for ${where(f)}`);
    const box = await place(f, go, true);
    if (!go()) return;
    note(!box ? 'The comment was not filled in. It is on your clipboard: paste it with Ctrl+V.' : several(f) ? `Comment filled in. It is meant for ${where(f)}: check that GitHub shows those lines above the box, then submit it yourself.` : 'Comment filled in. Check it, then submit it yourself.');
  }
  async function all(items) {
    const me = ++job, go = () => me === job, done = [], missed = [];
    // GitHub may close or rebuild a box when another one opens
    const lost = d => !d.box.isConnected && !boxes().some(t => t.value.trim() === d.f.comment.trim());
    await ready;
    for (const [i, f] of items.entries()) {
      note(`WorkLens is filling comment ${i + 1} of ${items.length}`);
      const box = await place(f, go, false);
      if (!go()) return;
      if (box) done.push({f, box}); else missed.push(f);
      await sleep(300);
      if (done.length > 1 && lost(done.at(-2))) // only one box at a time on this page
        return steps([...done.slice(0, -1).filter(lost).map(d => d.f), ...items.slice(i + 1), ...missed], `GitHub keeps only one comment box open here. The one for ${where(f)} is filled in: submit it, then continue.`);
    }
    const rest = [...done.filter(lost).map(d => d.f), ...missed];
    if (rest.length) return steps(rest, `${items.length - rest.length} of ${items.length} comments are filled in. Nothing is posted. Submit those first, then continue with the others.`);
    done[0].box.scrollIntoView({block: 'center'});
    note(`${items.length} comments are filled in. Nothing is posted: check each one and submit it yourself.${items.some(several) ? ' ' + rangeTip : ''}`);
  }
  // One comment at a time, each after your click.
  function steps(list, text) {
    if (!list.length) return note(text);
    note(text, {label: `Fill next (${list.length} left)`, go: async () => {
      const me = ++job, go = () => me === job, [f, ...rest] = list, after = rest.length && {label: `Skip to next (${rest.length} left)`, go: () => { job++; steps(rest, 'Skipped.') }};
      note(`WorkLens is looking for ${where(f)}`);
      const box = await place(f, go, true, after || undefined);
      if (!go()) return;
      steps(rest, box ? `Filled in for ${where(f)}. Check it and submit it yourself${rest.length ? ', then continue.' : '. That was the last one.'}${several(f) ? ' ' + rangeTip : ''}` : `The comment for ${where(f)} was not filled in.`);
    }});
  }
  // ---- a reply to a comment ----
  const talk = f => document.getElementById(f.reply);
  const shown = b => b.offsetParent && !b.disabled;
  // The conversation that a comment on the code belongs to.
  function thread(el) {
    for (let e = el; e && e !== document.body; e = e.parentElement)
      if ([...e.querySelectorAll('button, textarea')].some(b => b.matches('textarea') ? !b.closest('.js-previewable-comment-form.is-hidden, form.js-comment-update') : isReply(b))) return e;
    return null;
  }
  const isReply = b => b.matches('.review-thread-reply-button, .js-toggle-inline-comment-form') || /^(reply|write a reply)\b/i.test((b.textContent.trim() || b.placeholder || b.getAttribute('aria-label') || ''));
  const mainBox = () => { const b = document.getElementById('new_comment_field') || boxes().filter(t => !t.closest('.js-resolvable-timeline-thread-container, .review-thread-component')).at(-1); return b && shown(b) ? b : null };
  async function answer(f) {
    const me = ++job, go = () => me === job;
    await ready;
    note('WorkLens is looking for the comment');
    const el = await until(() => talk(f), 20000, go);
    if (!go()) return;
    const inCode = f.reply.startsWith('discussion_r'); let box = null;
    if (el) {
      for (let d = el.closest('details'); d; d = d.parentElement?.closest('details')) d.open = true; // resolved and outdated ones are folded
      el.scrollIntoView({block: 'center'}); el.style.outline = '2px solid #0b5d63'; setTimeout(() => { el.style.outline = '' }, 6000);
      await sleep(400);
      if (inCode) {
        const t = thread(el), old = t && [...t.querySelectorAll('textarea')].find(shown), had = new Set(boxes());
        if (old) box = old;
        else if (t) { [...t.querySelectorAll('button')].find(b => isReply(b) && shown(b))?.click(); box = await until(() => [...t.querySelectorAll('textarea')].find(shown) || boxes().find(b => !had.has(b)), 4000, go) }
      } else box = mainBox();
    }
    if (!go()) return;
    if (box && box.value.trim() && box.value.trim() !== f.comment.trim()) { box.scrollIntoView({block: 'center'}); return note('This box already has text from you, so nothing was changed. Your reply is on the clipboard.') }
    if (!box) {
      const had = new Set(boxes());
      note(inCode ? 'Press Reply under the comment. WorkLens fills in your reply when the box opens.' : 'Click in the comment box. Your reply is on the clipboard: paste it with Ctrl+V.');
      if (!inCode) return;
      box = await until(() => boxes().find(b => !had.has(b) && !b.value), 180000, go);
    }
    if (!go()) return;
    if (!box) return note('The reply was not filled in. It is on your clipboard: paste it with Ctrl+V.');
    type(box, f.comment);
    note('Reply filled in. Check it, then post it yourself.');
  }
  const start = fill => fill.items[0].reply ? answer(fill.items[0]) :  fill.items.length === 1 ? one(fill.items[0]) : all(fill.items);
  chrome.runtime.onMessage.addListener((m, _, reply) => {
    if (!m?.fill) return;
    if (m.fill.items[0].reply && !talk(m.fill.items[0])) return reply('not here');
    reply('taken');
    start(m.fill);
  });
  if (/^#(diff-[0-9a-f]{64}R\d+|discussion_r\d+|issuecomment-\d+|pullrequestreview-\d+)/.test(location.hash)) chrome.runtime.sendMessage('fill', r => { if (!chrome.runtime.lastError && r?.fill) start(r.fill) });
})();
