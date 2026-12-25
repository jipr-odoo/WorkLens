'use strict';
// Terminals: each keeps its element and connection while you look elsewhere.

const T = {};

const termKind = w => (U.term == 'claude' || w.trees.includes(U.term) ? U.term : w.trees[0]);

const termTabs = w => ['claude', ...w.trees].map(x => B('tr', x == 'claude' ? 'Claude' : x, x, x == termKind(w) ? 'sel' : '', cur(x == termKind(w)))).join('');

function showTerm(w) {
  const host = $('[data-keep=term]');
  if (!host) return;
  const kind = termKind(w),
    key = w.name + '/' + kind;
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
    t = T[key] = { el, x, fit };
    x.onData(d => t.ws?.readyState == 1 && t.ws.send(new TextEncoder().encode(d)));
    x.onResize(s => t.ws?.readyState == 1 && t.ws.send(JSON.stringify({ Cols: s.cols, Rows: s.rows })));
    x.attachCustomKeyEventHandler(e => {
      // Ctrl+Shift+C / V, as in GNOME Terminal
      if (e.type != 'keydown' || !e.ctrlKey || !e.shiftKey) return true;
      if (e.code == 'KeyC') {
        e.preventDefault();
        if (x.hasSelection()) act('copy', { text: x.getSelection() });
        return false;
      }
      return e.code != 'KeyV';
    });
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
    t.x.focus();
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
  tr(v) {
    U.term = v;
    draw();
  },
  ext() {
    onW('terminal', { repo: termKind(W()) });
  },
});
