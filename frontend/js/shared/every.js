'use strict';
// How often WorkLens checks by itself, in minutes: for new PR code (pollMin) and for Runbot (runbotMin). 0: only when you ask.

const EVERY = [
  [0, 'only when I ask (default)'],
  [10, 'every 10 minutes'],
  [60, 'every hour'],
  [1440, 'every day'],
];

const UNITS = { m: ['minute', 1], h: ['hour', 60], d: ['day', 1440] };

// what you chose for your own time, as 60 minutes and 1 hour are saved the same
const OWN = {};

const unitOf = n => (n % 1440 == 0 ? 'd' : n % 60 == 0 ? 'h' : 'm');

const everyText = min => {
  const [u, k] = UNITS[unitOf(min)];
  return min == k ? 'every ' + u : `every ${min / k} ${u}s`;
};

const dayName = d => {
  const n = Math.round((new Date(d).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / 864e5);
  return n == 0 ? 'today' : n == 1 ? 'tomorrow' : d.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
};

// last: when it checked. off: what you miss when it only checks when you ask. closed: what happens when WorkLens was not open
const everyBox = (id, last, off, closed, button) => {
  const min = S.settings[id],
    own = OWN[id] || !EVERY.some(x => x[0] == min),
    u = OWN[id] || unitOf(min),
    n = min / UNITS[u][1],
    next = new Date(new Date(last).getTime() + min * 6e4);
  return `<div class="row evr"><label for="${id}-kind">Check</label><select id="${id}-kind" data-ev="${id}">${EVERY.map(([v, t]) => `<option value="${v}" ${!own && v == min ? 'selected' : ''}>${t}</option>`).join('')}<option value="own" ${own ? 'selected' : ''}>set my own time</option></select>${
    own
      ? `<span class="evo"><label for="${id}-n">Every</label><input type="number" id="${id}-n" data-ev="${id}" min="1" max="999" value="${n}"><select id="${id}-unit" data-ev="${id}" aria-label="Minutes, hours or days">${Object.entries(
          UNITS,
        )
          .map(([k, x]) => `<option value="${k}" ${k == u ? 'selected' : ''}>${x[0]}${n == 1 ? '' : 's'}</option>`)
          .join('')}</select></span>`
      : ''
  }<span class="sp"></span>${button}</div><p class="evn ${min ? '' : 'mut'}">${min ? `${icon('<circle cx="12" cy="12" r="9"/><path d="M12 7v5.500l3.500 2"/>')}Next check: <b>${next > Date.now() ? `${dayName(next)} at ${time(next)}` : 'in a moment'}</b>. ${closed}` : off}</p>`;
};

const readEvery = id => {
  const n = Math.min(999, Math.max(1, Math.round(+$(`#${id}-n`).value) || 1));
  return n * UNITS[$(`#${id}-unit`).value][1];
};

document.addEventListener('change', e => {
  const id = e.target.dataset.ev;
  if (!id) return;
  const k = e.target.id.slice(id.length + 1),
    v = e.target.value;
  let min = +v;
  if (k == 'kind') {
    delete OWN[id];
    if (v == 'own') {
      min = S.settings[id] || 120;
      OWN[id] = unitOf(min);
    }
  } else {
    min = readEvery(id);
    OWN[id] = $(`#${id}-unit`).value;
  }
  waiting.delete('ev' + id);
  if (k == 'n') e.target.value = min / UNITS[OWN[id]][1];
  setting({ [id]: min });
  draw();
});

// also while you type, because a new drawing takes the change event away
document.addEventListener('input', e => {
  const id = e.target.dataset.ev;
  if (id && e.target.type == 'number' && e.target.value)
    later('ev' + id, () => {
      if (!$(`#${id}-n`)) return;
      OWN[id] = $(`#${id}-unit`).value;
      return setting({ [id]: readEvery(id) });
    });
});
