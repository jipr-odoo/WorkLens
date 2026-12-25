'use strict';
// Theme, colour and background.

function look() {
  const s = S.settings,
    root = document.documentElement;
  root.dataset.app = s.theme == 'system' ? (S.systemDark ? 'dark' : 'light') : s.theme;
  root.style.setProperty('--teal', readable(s.accent));
  const e = $('#bg'),
    [c, st] = bgAttr(s.bg);
  e.className = c == 'off' ? '' : c;
  e.hidden = c == 'off';
  e.style.cssText = st + `;--str:${s.bgStr / 100}`;
  document.body.classList.toggle('hasbg', c != 'off');
}

let photoV = Date.now();

const bgAttr = k => {
  if (k == 'photo') return S.settings.hasPhoto ? ['photo', `--m:url('/photo?${photoV}')`] : ['off', ''];
  const b = BG.find(b => b[0] == k);
  return b?.[3] ? ['pat', `--m:${b[3]};--z:${b[2]}px`] : ['off', ''];
};

const thumb = (k, n) => {
  const [c, st] = bgAttr(k);
  return B('bg', `<span class="${c}" style="${st.replace(/--z:[^;]*/, '')}"></span>${n}`, k, '', `aria-pressed="${k == S.settings.bg}"`);
};

const setting = o => {
  Object.assign(S.settings, o);
  look();
  return act('settings', { settings: o });
};

async function photo(f) {
  try {
    const i = await createImageBitmap(f),
      k = Math.min(1, 1920 / Math.max(i.width, i.height)),
      c = document.createElement('canvas');
    c.width = i.width * k;
    c.height = i.height * k;
    const x = c.getContext('2d');
    x.fillStyle = '#fff';
    x.fillRect(0, 0, c.width, c.height);
    x.drawImage(i, 0, 0, c.width, c.height);
    const b = await new Promise(r => c.toBlob(r, 'image/jpeg', 0.85)),
      r = await fetch('/photo', { method: 'PUT', body: b });
    if (!r.ok) throw Error((await r.json()).error);
    photoV = Date.now();
    last = '';
    await refresh();
    toast('Your picture is the background');
  } catch {
    toast('That file could not be opened as a picture', true);
  }
}

Object.assign(A, {
  theme(v) {
    setting({ theme: v });
    draw();
  },
  accent(v) {
    setting({ accent: v });
    draw();
  },
  bg(v) {
    setting({ bg: v });
    draw();
  },
  lookreset() {
    setting({ accent: COL[0][1], bg: 'code', bgStr: 12 });
    draw();
  },
});
