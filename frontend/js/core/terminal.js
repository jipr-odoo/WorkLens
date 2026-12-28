'use strict';
// Terminals: each keeps its element and connection while you look elsewhere.

const T = {};

const termKind = w => (U.term == 'claude' || w.trees.includes(U.term) ? U.term : w.trees[0]);

const termTabs = w => ['claude', ...w.trees].map(x => B('tr', x == 'claude' ? 'Claude' : x, x, x == termKind(w) ? 'sel' : '', cur(x == termKind(w)))).join('');

// ---- copy and paste ----

let picking = false; // you are selecting text in a terminal, so the page waits with drawing

async function termCopy(x) {
  const text = x.getSelection();
  if (text && (await act('copy', { text }, 'Copied'))) x.clearSelection();
}

async function termPaste(x) {
  try {
    const text = await post('paste');
    if (text) x.paste(text);
    else toast(U.page == 'dev' ? 'There is no text on the clipboard. Paste pictures in the Task tab.' : 'There is no text on the clipboard');
  } catch (e) {
    toast(UPPER(e.message), true);
  }
  x.focus();
}

// Copy: Ctrl+Shift+C, Ctrl+Insert, or Ctrl+C while text is selected.
// Paste: Ctrl+V, Ctrl+Shift+V or Shift+Insert. Without a selection Ctrl+C still stops the program.
function termKey(x, e) {
  if (e.type != 'keydown' || e.altKey || e.metaKey) return true;
  const key = (c, l) => e.code == c || e.key.toLowerCase() == l,
    copy = e.ctrlKey && ((e.key == 'Insert' && !e.shiftKey) || (key('KeyC', 'c') && (e.shiftKey || x.hasSelection()))),
    paste = (e.ctrlKey && key('KeyV', 'v')) || (e.shiftKey && !e.ctrlKey && e.key == 'Insert');
  if (!copy && !paste) return true;
  e.preventDefault();
  if (copy) termCopy(x);
  else termPaste(x);
  return false;
}

// Programs such as Claude can copy by themselves. That is allowed only right
// after you did something in this terminal, and nothing can read the clipboard.
function termCopies(t) {
  t.x.parser.registerOscHandler(52, d => {
    const b = d.slice(d.indexOf(';') + 1);
    if (b == '?' || Date.now() - t.used > 3000) return true;
    try {
      const text = new TextDecoder().decode(Uint8Array.from(atob(b), c => c.charCodeAt(0)));
      if (text) act('copy', { text }, 'Copied');
    } catch {}
    return true;
  });
}

const closeTermMenu = () => $('#tmenu')?.remove();

function termMenu(t, e) {
  e.preventDefault();
  closeTermMenu();
  const m = document.createElement('div');
  m.id = 'tmenu';
  m.className = 'menu';
  m.innerHTML =
    Bi('tcopy', 'Copy', '', '', P.copy, t.x.hasSelection() ? '' : 'disabled') +
    Bi('tpaste', 'Paste', '', '', P.save) +
    Bi('tall', 'Select all', '', '', P.rows);
  document.body.append(m);
  m.style.left = Math.min(e.clientX, innerWidth - m.offsetWidth - 8) + 'px';
  m.style.top = Math.min(e.clientY, innerHeight - m.offsetHeight - 8) + 'px';
  menuTerm = t;
}

let menuTerm;

document.addEventListener('pointerdown', e => e.target.closest?.('#tmenu') || closeTermMenu(), true);
addEventListener('blur', closeTermMenu);
document.addEventListener(
  'keydown',
  e => {
    if (!$('#tmenu')) return;
    closeTermMenu();
    if (e.key == 'Escape') e.stopPropagation();
  },
  true,
);
document.addEventListener('pointerup', () => {
  if (!picking) return;
  picking = false;
  if (waitDraw && !drag) {
    waitDraw = false;
    draw();
  }
});

// the terminal you type in now, with the place you scrolled to
function heldTerm() {
  const t = Object.values(T).find(t => t.el.isConnected);
  return t && { t, focus: t.el.contains(document.activeElement), top: $('.xterm-viewport')?.scrollTop };
}

function giveBack(h) {
  if (!h?.t.el.isConnected) return;
  const v = h.t.el.querySelector('.xterm-viewport');
  if (v && h.top != null) v.scrollTop = h.top;
  if (h.focus) h.t.x.focus();
}

function showTerm(w, kind = termKind(w)) {
  const host = $('[data-keep=term]');
  if (!host) return;
  const key = w.name + '/' + kind;
  let t = T[key];
  if (!t) {
    const el = document.createElement('div');
    el.style.height = '100%';
    const x = new Terminal({
      fontFamily: "'JetBrains Mono',monospace",
      fontSize: 13,
      scrollback: 8000,
      cursorBlink: true,
      theme: { background: '#10181a', foreground: '#dce8e8' },
    });
    const fit = new FitAddon.FitAddon();
    x.loadAddon(fit);
    t = T[key] = { el, x, fit, used: 0 };
    termCopies(t);
    for (const n of ['pointerdown', 'pointerup', 'keydown']) el.addEventListener(n, () => (t.used = Date.now()), true);
    el.addEventListener('pointerdown', e => (picking = !e.button));
    el.addEventListener('contextmenu', e => termMenu(t, e));
    x.onData(d => t.ws?.readyState == 1 && t.ws.send(new TextEncoder().encode(d)));
    x.onResize(s => t.ws?.readyState == 1 && t.ws.send(JSON.stringify({ Cols: s.cols, Rows: s.rows })));
    x.attachCustomKeyEventHandler(e => termKey(x, e));
  }
  if (t.el.parentNode != host) host.replaceChildren(t.el);
  if (!t.opened) {
    t.opened = true;
    t.x.open(t.el);
  }
  if (!t.ws || (t.ws.readyState > 1 && (kind != 'claude' || claudeOpen(w)))) connect(t, w.name, kind);
  sizeTerm();
}

function connect(t, review, kind) {
  t.x.reset();
  const ws = (t.ws = new WebSocket(`ws://${location.host}/ws/term?review=${encodeURIComponent(review)}&kind=${kind}`));
  ws.binaryType = 'arraybuffer';
  ws.onopen = () => {
    t.fit.fit();
    ws.send(JSON.stringify({ Cols: t.x.cols, Rows: t.x.rows }));
    if (!document.activeElement?.matches('input,textarea,select')) t.x.focus();
  };
  ws.onmessage = m => t.x.write(new Uint8Array(m.data));
}

function sizeTerm() {
  requestAnimationFrame(() => {
    const h = $('[data-keep=term]');
    if (h?.firstChild && h.clientHeight > 40)
      Object.values(T)
        .find(t => t.el == h.firstChild)
        ?.fit.fit();
  });
}

addEventListener('resize', sizeTerm);

const dropTerms = name => {
  for (const k in T) if (k.startsWith(name + '/')) delete T[k];
};

// after Claude is opened again its terminal is a new one
const reopen = n => {
  const k = n + '/claude';
  if (T[k]?.ws) {
    T[k].ws.close();
    delete T[k];
  }
};

Object.assign(A, {
  tcopy() {
    closeTermMenu();
    termCopy(menuTerm.x);
  },
  tpaste() {
    closeTermMenu();
    termPaste(menuTerm.x);
  },
  tall() {
    closeTermMenu();
    menuTerm.x.selectAll();
    menuTerm.x.focus();
  },
  tr(v) {
    U.term = v;
    draw();
  },
  ext() {
    onW('terminal', { repo: termKind(W()) });
  },
});
