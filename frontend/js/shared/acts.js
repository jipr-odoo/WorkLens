'use strict';
// The buttons of a review and of a task. All of them are in the list under More;
// the pinned ones are also next to the title.

const PINS = { work: ['pr', 'task', 'runbot'], dev: ['task', 'runbot', 'drebase'] };

const PIN = '<path d="M9 3.500h6l-.7 6 3.700 3.500v2H6v-2l3.700-3.500zM12 15v6"/>';

const pinsOf = w => S.settings.pins?.[w.dev ? 'dev' : 'work'] || PINS[w.dev ? 'dev' : 'work'];

// [action, name, icon, what it does, value, off, the pinned button when it is not a plain one, small buttons below it in the list]
const ACTS = w => {
  const ed = ['dedit', 'Open editor', CODE, `Opens the code in ${edName()}`],
    bot = ['runbot', 'Open Runbot', I.bot, 'Opens its builds in Chrome'],
    tk = taskLink(w),
    task = [
      'task',
      'Open task',
      I.task,
      tk || 'Opens the task in Chrome',
      '',
      '',
      small => taskBtn(w, small),
      tk ? Bi('taskset', 'Change', '', 'q', P.fill) + (w.task ? Bi('taskdel', 'Delete', '', 'q', P.bin) : '') : '',
    ];
  if (w.dev) {
    const n = behind(w),
      cnt = n ? ` <span class="cnt">${n} new</span>` : '';
    return [
      task,
      bot,
      [
        'drebase',
        'Fetch and rebase' + cnt,
        I.rebase,
        `Gets the latest ${w.base} and puts your work on top of it. Changes you have not committed are kept.`,
        '',
        working2(w) || w.job,
      ],
      ed,
      [
        'ddel',
        'Delete this task',
        P.bin,
        'Deletes this task, keeps its branch',
        w.name,
        '',
        () => Bi('ddel', '', w.name, 'ic', P.bin, 'title="Delete this task, keep its branch" aria-label="Delete this task, keep its branch"'),
      ],
    ];
  }
  const k = prs(w);
  return [
    [
      'pr',
      'Open PR',
      I.pr,
      k.length > 1 ? `Opens all ${k.length} in Chrome` : 'Opens it in Chrome',
      k.length > 1 ? '' : k[0],
      '',
      small => openPr(w, small),
      k.length > 1 ? k.map(r => B('pr', `${r} #${w.prs[r].num}`, r, 'q')).join('') : '',
    ],
    task,
    bot,
    ['fetch', 'Fetch all', I.fetch, 'Gets the newest code of every PR'],
    ['rebase', 'Rebase all', I.rebase, 'Puts every PR on top of its target'],
    ed,
    [
      'del',
      'Remove this review',
      P.bin,
      'Removes this review and all that was made for it',
      '',
      '',
      () => B('del', icon(P.bin), '', 'ic', 'title="Remove this review" aria-label="Remove this review"'),
    ],
  ];
};

const actBtn = ([a, t, d, why, v = '', off, own], small) =>
  own ? own(small) : Bi(a, small ? '' : t, v, small ? 'ic' : '', d, `title="${E(why)}" ${small ? `aria-label="${t}"` : ''} ${off ? 'disabled' : ''}`);

// full page has room only for icons, and only for what opens something
const actBar = (w, small) => {
  const on = pinsOf(w),
    l = ACTS(w);
  return `<div class="acts">${l
    .filter(x => on.includes(x[0]) && (!small || ['pr', 'task', 'runbot', 'dedit'].includes(x[0])))
    .map(x => actBtn(x, small))
    .join(
      '',
    )}<details name="rm" id="d-more" class="pill btn more"><summary title="All buttons" ${small ? 'aria-label="More"' : ''}>${icon(P.list)}${small ? '' : 'More'}${icon(CHEV)}</summary><div class="menu"><p class="mut">Pin what you want to keep next to the title.</p>${l
    .map(([a, t, d, why, v = '', off, , sub]) => {
      const p = on.includes(a),
        name = t.replace(/ <.*/, '');
      return `<div class="ar">${Bi(a, t, v, '', d, `title="${E(why)}" ${off ? 'disabled' : ''}`)}<button class="pin" data-a="pin" data-v="${a}" aria-pressed="${p}" title="${p ? 'Unpin' : 'Pin next to the title'}" aria-label="Pin ${name}">${icon(PIN)}</button>${sub ? `<div class="sub">${sub}</div>` : ''}</div>`;
    })
    .join('')}</div></details></div>`;
};

Object.assign(A, {
  pin(v) {
    const w = W(),
      k = w.dev ? 'dev' : 'work',
      old = pinsOf(w),
      l = old.includes(v) ? old.filter(x => x != v) : [...old, v];
    S.settings.pins = { ...S.settings.pins, [k]: l };
    draw();
    $(`.pin[data-v=${v}]`)?.focus();
    act('settings', { settings: { pins: { [k]: l } } });
  },
});
