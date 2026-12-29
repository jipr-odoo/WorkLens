'use strict';
// The pages in the top bar. Drag them to change their order. Settings is not in
// this group, so it stays last.

let drag = null;

let waitDraw = false;

let moved = 0;

const NAV = { work: ['Reviews', P.look], dev: ['Development', CODE], skills: ['Skills', P.spark] };

const navs = () =>
  `<span class="navs">${S.settings.nav.map(n => Bi('page', NAV[n][0] + (n == 'work' && S.reviews.some(newDone) ? `<span class="cntb" title="Reviews with a closed PR">${S.reviews.filter(newDone).length}</span>` : ''), n, '', NAV[n][1], `title="Drag to change the order" aria-keyshortcuts="Alt+ArrowLeft Alt+ArrowRight" ${cur(U.page == n)}`)).join('')}</span>`;

addEventListener('pointerdown', e => {
  const b = e.target.closest?.('.navs button');
  if (b && !e.button) drag = { b, x: e.clientX, y: e.clientY, on: false };
});

addEventListener('pointermove', e => {
  if (!drag) return;
  const { b } = drag;
  if (!drag.on) {
    if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return;
    drag.on = true;
    b.classList.add('dr');
    document.body.classList.add('drg');
  }
  const o = [...b.parentNode.children].find(c => {
    const q = c.getBoundingClientRect();
    return c != b && e.clientX > q.left && e.clientX < q.right && e.clientY > q.top - 20 && e.clientY < q.bottom + 20;
  });
  if (!o) return;
  const q = o.getBoundingClientRect(),
    w = b.getBoundingClientRect().width,
    fwd = b.compareDocumentPosition(o) & 4;
  // only swap when the pointer is where the dragged button will be, so it does not jump back and forth
  if (fwd ? e.clientX > q.right - w : e.clientX < q.left + w) fwd ? o.after(b) : o.before(b);
});

const dropNav = ok => {
  if (!drag) return;
  const d = drag;
  drag = null;
  if (d.on) {
    moved = Date.now();
    const n = [...d.b.parentNode.children].map(b => b.dataset.v);
    d.b.classList.remove('dr');
    document.body.classList.remove('drg');
    if (ok && n.join() != S.settings.nav.join()) {
      setting({ nav: n });
      toast('Order saved');
    }
    waitDraw = true;
  }
  if (waitDraw) {
    waitDraw = false;
    draw();
  }
};

addEventListener('pointerup', () => dropNav(true));

addEventListener('pointercancel', () => dropNav(false));

addEventListener(
  'click',
  e => {
    if (Date.now() - moved < 250) {
      e.stopPropagation();
      e.preventDefault();
    }
  },
  true,
);

addEventListener('keydown', e => {
  if (e.key == 'Escape' && drag) return dropNav(false);
  const b = e.target.closest?.('.navs button'),
    d = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
  if (!b || !e.altKey || !d) return;
  e.preventDefault();
  const n = b.dataset.v,
    l = [...S.settings.nav],
    i = l.indexOf(n),
    j = i + d;
  if (j < 0 || j >= l.length) return;
  l.splice(i, 1);
  l.splice(j, 0, n);
  setting({ nav: l });
  draw();
  $(`.navs [data-v=${n}]`).focus();
  toast(`${NAV[n][0]} is now number ${j + 1}`);
});
