'use strict';
// Clicks, typing and keys. Loaded last: listen() starts the app.

document.addEventListener('input', e => {
  const x = e.target,
    v = x.value;
  if (!S) return;
  if (x.id == 'dq') {
    U.dq = v;
    $('.list').innerHTML = devList();
    return;
  }
  if (x.id == 'nname' || x.id == 'nbase') {
    const b = $('#nbranch');
    if (!fromMine() && !b.dataset.typed) b.value = suggest();
    return;
  }
  if (x.id == 'nbranch') {
    x.dataset.typed = v ? '1' : '';
    return;
  }
  const t = U.page == 'dev' && Task();
  if (!t) return;
  const m = mem(t.name);
  if (x.id == 'dspec' || x.id == 'dextra') {
    const k = x.id.slice(1);
    if (k == 'spec') t.dev.spec = v;
    else t.extra = v;
    later(x.id, () => post('dev-text', { review: t.name, key: k, text: v }));
  } else if (x.dataset.own) {
    t.dev.questions[x.dataset.own].answer = v;
    later('own' + x.dataset.own, () => post('dev-answer', { review: t.name, num: +x.dataset.own, text: v.trim() }));
    const b = $('[data-a=dsend]');
    if (b) b.disabled = unanswered(t) > 0 || working2(t);
  } else if (x.id == 'planask') m.note = v;
  else if (x.id == 'dask') m.asks[x.dataset.k] = v;
  else if (x.dataset.msg) {
    m.msgs[x.dataset.msg] = v;
    $('#hint-' + x.dataset.msg).textContent = hint(t, m, x.dataset.msg);
  }
});

document.addEventListener('change', async e => {
  const x = e.target;
  if (!S) return;
  const id = x.id;
  if (x.name == 'ed') {
    await setting({ editor: x.value });
    draw();
    $('#' + id)?.focus();
  } else if (id == 'sf') {
    A.skfrom();
  } else if (x.name == 'venv') {
    U.venv = x.value == 'other';
    if (!U.venv) await setting({ venv: x.value });
    draw();
    $(U.venv ? '#venvdir' : '#' + CSS.escape(id))?.focus();
  } else if (x.dataset.bot) {
    const w = W(),
      n = x.dataset.branch;
    await act(
      'bot-opt',
      { review: w.name, name: n, key: x.dataset.bot, value: !x.checked },
      x.dataset.bot == 'off'
        ? x.checked
          ? 'WorkLens checks this branch again'
          : 'Checks paused for this branch'
        : x.checked
          ? 'Notifications are on for this branch'
          : 'This branch is muted',
    );
  } else if (x.dataset.dsk) {
    const t = Task(),
      k = x.dataset.dsk,
      l = t.dev[k];
    t.dev[k] = x.checked ? [...l, x.value] : l.filter(n => n != x.value);
    draw();
    await onT('dev-skills', { key: k, skills: t.dev[k] });
  } else if (x.dataset.to) {
    const m = mem(Task().name);
    m.to[x.dataset.to] = x.value;
    delete m.msgs[x.dataset.to];
    draw();
  }
});

document.addEventListener('keydown', e => {
  if (e.key == 'Enter' && e.target.id == 'dask') $('[data-a=dsay]').click();
  else if ((e.key == 'Enter' || e.key == ' ') && e.target.matches?.('.ln')) {
    e.preventDefault();
    e.target.click();
  }
});

document.addEventListener('click', e => {
  const b = e.target.closest('[data-a]'),
    d = $('.pill[open]');
  if (d && (!d.contains(e.target) || e.target.closest('.menu button'))) d.open = false;
  if (b) A[b.dataset.a](b.dataset.v);
});

document.addEventListener('input', e => {
  const t = e.target,
    w = S && W();
  if (t.id == 'q') {
    U.q = t.value;
    $('.list').innerHTML = list();
  } else if (t.id == 'sq') {
    U.sq = t.value;
    $('.sets').innerHTML = setMenu();
    $('.setpage').innerHTML = setBody();
    $('main').scrollTop = 0;
  } else if (t.id == 'msg') {
    const f = F(w),
      v = (f.comment = t.value);
    later('f' + f.id, () => post('finding-text', { review: w.name, id: f.id, text: v }));
  } else if (t.id == 'extra') {
    const v = (w.extra = t.value);
    later('extra', () => post('set-extra', { review: w.name, text: v }));
  } else if (t.id == 'bgstr') {
    S.settings.bgStr = +t.value;
    $('#strv').textContent = t.value;
    look();
    later('str', () => post('settings', { settings: { bgStr: +t.value } }));
  } else if (t.id == 'accent') {
    S.settings.accent = t.value;
    look();
    later('acc', () => post('settings', { settings: { accent: S.settings.accent } }));
  } else if (t.dataset.w && t.tagName == 'INPUT') {
    const k = t.dataset.w,
      v = t.value;
    w[k] = k == 'port' ? +v || 0 : v;
    later(k, () => post('server-set', { review: w.name, key: k, text: v, num: +v || 0 }));
  }
});

document.addEventListener('change', async e => {
  const t = e.target,
    w = S && W();
  if (t.dataset.c == 'pone') A.pcount();
  else if (t.dataset.c == 'pall') {
    document.querySelectorAll('[data-c=pone]:not(:disabled)').forEach(x => {
      x.checked = t.checked;
    });
    A.pcount();
  } else if (t.dataset.c == 'wsk') {
    w.skills = t.checked ? [...w.skills, t.value] : w.skills.filter(x => x != t.value);
    draw();
    await onW('set-skills', { skills: w.skills });
  } else if (t.dataset.c == 'seen') {
    const f = U.diff[w.name].files[t.value],
      k = f.repo + '/' + f.path;
    if (t.checked) w.seen[k] = w.prs[f.repo].head;
    else delete w.seen[k];
    draw();
    await onW('seen', { key: k, value: t.checked });
  } else if (t.tagName == 'SELECT' && t.dataset.w) {
    w[t.dataset.w] = t.value;
    draw();
    await onW('server-set', { key: t.dataset.w, text: t.value });
  } else if (t.id == 'osk') {
    U.osk = t.value;
    U.osv = null;
    draw();
  } else if (t.id == 'osv') U.osv = t.checked;
  else if (t.id == 'poll') setting({ pollMin: +t.value });
  else if (t.id == 'bgfile' && t.files[0]) photo(t.files[0]);
});

document.addEventListener(
  'toggle',
  e => {
    const d = e.target;
    if (!d.matches?.('.pill[open]')) return;
    const m = d.querySelector('.menu'),
      o = m.getBoundingClientRect().right - innerWidth + 12;
    if (o > 0) m.style.left = -o + 'px';
  },
  true,
);

document.addEventListener('keydown', e => {
  if (e.key != 'Escape' || $('#dlg').open || $('#quit').open || e.target.closest?.('.xterm')) return; // Esc belongs to Claude inside the terminal
  const d = $('.pill[open]');
  if (d) {
    d.open = false;
    d.querySelector('summary').focus();
  } else if (U.full && U.page == 'work') {
    U.full = false;
    draw();
  }
});

addEventListener('focus', () => S && refresh());

listen();
