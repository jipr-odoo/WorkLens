'use strict';
// The Settings page: a menu of groups, and one card for each setting.

const setCard = ([t, , h]) => `<section class="set"><h2>${t}</h2>${h}</section>`;

const setHits = () => {
  const q = U.sq.toLowerCase().split(/\s+/).filter(Boolean);
  return SETS()
    .map(g => [
      g,
      g[4].filter(c => {
        const t = (g[1] + ' ' + c[0] + ' ' + c[1] + ' ' + c[2].replace(/<[^>]*>/g, ' ')).toLowerCase();
        return q.every(x => t.includes(x));
      }),
    ])
    .filter(x => x[1].length);
};

const setMenu = () => {
  const n = {
    connect: { none: 'GitHub not connected', wait: S.gh.error && 'GitHub not reached' }[S.gh.state] || '',
    space: S.leftovers ? 'Leftovers to delete' : '',
  };
  return SETS()
    .map(g =>
      B(
        'set',
        `${icon(g[2])}<span><b>${g[1]}</b><span class="mut">${g[3]}</span>${n[g[0]] ? `<br><span class="tag">${n[g[0]]}</span>` : ''}</span>`,
        g[0],
        '',
        cur(!U.sq.trim() && g[0] == U.set),
      ),
    )
    .join('');
};

function setBody() {
  if (U.sq.trim()) {
    const l = setHits();
    return `<h1>Search results</h1>${l.map(([g, c]) => `<p class="mut from">${g[1]}</p>` + c.map(setCard).join('')).join('') || '<p class="mut" style="margin-top:14px">No setting found. Try another word, such as token, folder or colour.</p>'}`;
  }
  const g = SETS().find(x => x[0] == U.set);
  return `<h1>${g[1]}</h1><p class="mut" style="margin:4px 0 0">${g[3]}</p>${g[4].map(setCard).join('')}`;
}

const WISE = {
  general: 'Your tools, your way.',
  connect: 'Reads everything, changes nothing.',
  reviews: 'Fewer tabs, better reviews.',
  dev: 'Think first, code second, push yourself.',
  looks: 'Good code deserves a good view.',
  space: 'Clean disk, clear mind.',
};

const settingsPage = () =>
  `<aside><input type="text" id="sq" aria-label="Find a setting" placeholder="Find a setting" value="${E(U.sq)}"><div class="list sets" role="navigation" aria-label="Settings">${setMenu()}</div></aside><main><div class="setpage">${setBody()}</div><div class="by"><p><i>${WISE[U.set]}</i><br>Made by <b>Jitendra Prajapat - jipr</b></p>${icon(DEV)}</div></main>`;

Object.assign(A, {
  set(v) {
    U.set = v;
    U.sq = $('#sq').value = '';
    draw();
    $('main').scrollTop = 0;
  },
});
