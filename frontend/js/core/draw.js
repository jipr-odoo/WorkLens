'use strict';
// Draws the page again when something changed, and keeps your place in it.

const logo = () =>
  `<button class="logo" data-a="look" title="Show what needs attention" aria-label="WorkLens, show what needs attention"><svg viewBox="0 0 40 40" width="36" height="36" aria-hidden="true"><path d="M25 25l10 10" stroke="#fff" stroke-width="5" stroke-linecap="round"/><circle cx="16" cy="16" r="12.5" fill="none" stroke="#fff" stroke-width="3"/><g class="eye"><circle cx="16" cy="16" r="9.5" fill="#fff"/><circle id="pupil" cx="16" cy="16" r="4.6" fill="${S.reviews.some(w => news(w).length) ? '#c25a00' : '#14161a'}"/></g></svg>WorkLens</button>`;

document.addEventListener('pointermove', e => {
  const p = $('#pupil');
  if (!p || matchMedia('(prefers-reduced-motion:reduce)').matches) return;
  const b = p.ownerSVGElement.getBoundingClientRect(),
    x = e.clientX - b.left - b.width * 0.4,
    y = e.clientY - b.top - b.height * 0.4,
    d = Math.hypot(x, y) || 1,
    k = Math.min(4.2, d / 12) / d;
  p.setAttribute('cx', 16 + x * k);
  p.setAttribute('cy', 16 + y * k);
});

function draw() {
  if (!S) return;
  if (drag || picking) {
    waitDraw = true;
    return;
  }
  const full = U.full && U.page == 'work' && W(),
    a = document.activeElement,
    keep = a?.id && a.matches('input,textarea,select') && $('#app').contains(a) ? [a.id, a.value, a.selectionStart, a.selectionEnd] : null;
  const held = heldTerm();
  const pos = ['main', '.fl', '.find>section', '.pane', 'aside', '#log', '[data-box=wsk] .skl', '[data-box=skills] .skl', '[data-box=checks] .skl'].map(s => [
      s,
      $('#app ' + s)?.scrollTop,
    ]),
    opened = [...document.querySelectorAll('#app details[open]')].map(d => d.id).filter(Boolean);
  $('#app').className = full ? 'full' : '';
  $('#app').innerHTML =
    `${full ? '' : `<header>${logo()}${navs()}${B('page', 'Settings', 'settings', '', cur(U.page == 'settings'))}<span class="sp"></span>${upBtn()}<div class="th" role="group" aria-label="Appearance">${ICONS.map(([v, t, d]) => B('theme', icon(d), v, '', `title="${t}" aria-label="${t}" aria-pressed="${v == S.settings.theme}"`)).join('')}</div></header>`}${U.page == 'work' ? work() : U.page == 'dev' ? devPage() : U.page == 'settings' ? settingsPage() : skillsPage()}<footer>${footSay() || (S.pollError ? `<span class="bad">${E(UPPER(S.pollError))}.</span>` : S.polled > '2000' ? `Checked GitHub for new code ${dayName(new Date(S.polled)) == 'today' ? '' : new Date(S.polled).toLocaleDateString() + ' '}at ${time(S.polled)}` : 'Not checked for new code yet')}${footSay() || S.settings.pollMin ? '' : S.pollError ? 'Checks only when you ask' : '. Checks only when you ask'}${S.checking ? '' : B('checknow', 'Check now', '', 'q')}</footer>`;
  if (U.page == 'dev' && Task() && tabNow() == 'terminal') showTerm(Task());
  if (U.page == 'work' && W()) {
    if (U.tab == 'terminal') showTerm(W());
    if (U.tab == 'diff') showDiff(W());
  }
  if (['work', 'dev'].includes(U.page) && W() && tabNow() == 'server') showTerm(W(), svTerm(W()));
  giveBack(held);
  seeRun();
  for (const [s, y] of pos) if (y && $('#app ' + s)) $('#app ' + s).scrollTop = y;
  for (const i of opened) if (document.getElementById(i)) document.getElementById(i).open = true;
  if (keep) {
    const e = document.getElementById(keep[0]);
    if (e && !e.disabled) {
      if (e.type != 'color' && e.type != 'file' && e.type != 'checkbox' && e.type != 'radio') e.value = keep[1];
      e.focus({ preventScroll: true });
      try {
        e.setSelectionRange(keep[2], keep[3]);
      } catch {}
    }
  }
}

Object.assign(A, {
  look() {
    const l = $('.logo');
    l.classList.remove('blink');
    void l.offsetWidth;
    l.classList.add('blink');
    const u = S.reviews.filter(w => news(w).length).length,
      f = S.reviews.reduce((n, w) => n + open(w), 0),
      c = S.reviews.reduce((n, w) => n + left(w), 0);
    toast(
      u + f + c
        ? `${plural(u, 'review')} with new code, ${plural(f, 'open finding')}, ${plural(c, 'earlier comment')} to check`
        : 'All clear, nothing needs your attention',
    );
  },
  page(v) {
    const [p, g] = v.split(':');
    U.page = p;
    U.sq = '';
    if (g) U.set = g;
    draw();
    if ($('main')) $('main').scrollTop = 0;
    if (p == 'settings' && U.set == 'space') measure();
  },
  checknow() {
    act('check-now');
  },
});
