'use strict';
// Icons, colours and background drawings.

// Icons, colours and background drawings
const E = s => String(s ?? '').replace(/[&<>"']/g, c => '&#' + c.charCodeAt(0) + ';');

const ICONS = [
  [
    'light',
    'Light mode',
    '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  ],
  ['dark', 'Dark mode', '<path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5a8.5 8.5 0 1 0 10.7 10.7z"/>'],
  ['system', 'Same as system', '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M12 16v4M8 20h8"/>'],
];

const COL = [
  ['Teal', '#0b5d63'],
  ['Blue', '#1d4f91'],
  ['Plum', '#714b67'],
  ['Green', '#2b6338'],
  ['Rust', '#9a3f1d'],
  ['Graphite', '#3b4248'],
];

// darken a custom colour until white text on it is readable (4.5:1)
const readable = h => {
  let c = h.match(/\w\w/g).map(x => parseInt(x, 16));
  const L = () => c.map(v => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i], 0);
  while (1.05 / (L() + 0.05) < 4.5) c = c.map(v => v * 0.95);
  return `rgb(${c.map(Math.floor)})`;
};

// backgrounds: one-colour SVG tiles used as masks, so they follow the chosen colour and theme
const svg = (w, h, d) =>
  `url('data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" fill="none" stroke="#000" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`)}')`;

const txt = (a, x, y0, dy) =>
  `<g fill="#000" stroke="none" font-family="monospace" font-size="17">${a.map((t, i) => `<text x="${x}" y="${y0 + i * dy}" xml:space="preserve">${E(t)}</text>`).join('')}</g>`;

const dots = (a, k = 9) => a.map(([x, y]) => `<circle cx="${x}" cy="${y}" r="${k}"/>`).join('');

const BG = [
  ['none', 'None'],
  [
    'code',
    'Code',
    620,
    svg(
      620,
      400,
      txt(
        [
          'class PosOrder(models.Model):',
          '    _inherit = "pos.order"',
          '',
          '    points = fields.Float()',
          '',
          '    @api.depends("lines.qty")',
          '    def _compute_points(self):',
          '        for order in self:',
          '            order.points = sum(',
          '                order.lines.mapped("qty")',
          '            )',
          '',
          '    def action_refund(self):',
          '        self.ensure_one()',
        ],
        24,
        34,
        27,
      ) + txt(['{ }', '</>', '=>'], 520, 70, 130),
    ),
  ],
  [
    'pr',
    'Pull requests',
    560,
    svg(
      560,
      380,
      '<path d="M50 0v380M50 70c0 60 90 40 90 100v60c0 60-90 40-90 100M290 0v380M290 40c0 60 90 40 90 100v150M380 200c0 50 90 30 90 90v90M470 0v60c0 60-90 40-90 80"/><g fill="#000">' +
        dots([
          [50, 70],
          [140, 190],
          [50, 330],
          [290, 40],
          [380, 150],
          [380, 290],
          [290, 250],
          [470, 320],
        ]) +
        '</g><path d="M190 90h60M190 110h36M190 280h64M190 300h40M500 130h40M500 150h26M425 40h30"/>',
    ),
  ],
  [
    'circuit',
    'Circuit',
    520,
    svg(
      520,
      400,
      '<rect x="190" y="130" width="130" height="130" rx="10"/><rect x="220" y="160" width="70" height="70" rx="4"/><path d="M190 155H110L70 115V0M190 195H0M190 235H120L80 275V400M320 155h70l40-40V0M320 195h200M320 235h60l50 50V400M225 130V80l-40-40V0M285 130V70l40-40V0M225 260v60l-40 40v40M285 260v70l30 30v40"/><g fill="#000">' +
        dots(
          [
            [70, 60],
            [60, 195],
            [80, 330],
            [430, 60],
            [450, 195],
            [430, 340],
            [185, 20],
            [315, 380],
          ],
          8,
        ) +
        '</g>',
    ),
  ],
  [
    'blueprint',
    'Blueprint',
    400,
    svg(
      400,
      400,
      '<g stroke-width="1">' +
        [1, 2, 3, 4, 5, 6, 7, 8, 9].map(i => `<path d="M${i * 40} 0v400M0 ${i * 40}h400"/>`).join('') +
        '</g><path stroke-width="3" d="M0 0h400M0 0v400"/><circle cx="200" cy="200" r="90"/><circle cx="200" cy="200" r="50"/><path stroke-dasharray="10 9" d="M80 200h240M200 80v240"/>',
    ),
  ],
  [
    'terminal',
    'Terminal',
    600,
    svg(
      600,
      380,
      '<rect x="20" y="20" width="560" height="340" rx="14"/><path d="M20 64h560"/>' +
        dots(
          [
            [48, 42],
            [74, 42],
            [100, 42],
          ],
          6,
        ) +
        txt(
          [
            '$ git fetch origin',
            '$ git worktree add ../review',
            'Preparing worktree',
            '$ git rebase master',
            'Successfully rebased',
            '$ ./odoo-bin -d review',
            'HTTP service running',
            '$ _',
          ],
          46,
          102,
          33,
        ),
    ),
  ],
];

const icon = d =>
  `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;

const I = {
  task: '<path d="M8.500 4.500H5.500v16h13v-16h-3"/><rect x="8.500" y="2.500" width="7" height="4" rx="1"/><path d="M8.500 13l2.500 2.500 4.500-5"/>',
  pr: '<circle cx="6" cy="5" r="2.5"/><circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="19" r="2.5"/><path d="M6 7.5v9M18 16.5V9a4 4 0 0 0-4-4h-3M13.5 2.5L11 5l2.5 2.5"/>',
  bot: '<rect x="4" y="8" width="16" height="11" rx="3"/><path d="M12 8V4M9 13v1.5M15 13v1.5M1.5 12v4M22.5 12v4"/><circle cx="12" cy="3" r="1"/>',
  fetch: '<path d="M12 3v12M7 10.5l5 5 5-5M4 20.5h16"/>',
  rebase: '<path d="M20 11a8 8 0 0 0-14.3-4L3 9.5M3 4v5.5h5.5M4 13a8 8 0 0 0 14.3 4l2.7-2.5M21 20v-5.5h-5.5"/>',
};

const hl = t =>
  t
    .split(/("[^"]*"|'[^']*'|\b(?:def|class|return|for|in|if|not|async|await|from|import|self|this)\b)/)
    .map((x, i) => (i % 2 ? `<span class="${/^["']/.test(x) ? 'sg' : 'kw'}">${E(x)}</span>` : E(x)))
    .join('');

// Icons for buttons, by what the button does
const P = {
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  check: '<path d="M4.5 12.5l5 5 10-11"/>',
  undo: '<path d="M8 5L3.5 9.5 8 14M4 9.5h10a6 6 0 0 1 0 12h-3"/>',
  play: '<path d="M7 4.5v15l12-7.5z"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  bin: '<path d="M4 6.5h16M9 6.5V4h6v2.5M6.5 6.5l1 13.5h9l1-13.5M10 10.5v6M14 10.5v6"/>',
  term: '<rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="M7 9.5l3 2.5-3 2.5M12.5 15H17"/>',
  out: '<path d="M14 4h6v6M20 4l-9 9M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.500V7.500A1.5 1.5 0 0 1 5.500 6H10"/>',
  copy: '<rect x="8.500" y="8.500" width="12" height="12" rx="2"/><path d="M15.500 8.500V5.500a2 2 0 0 0-2-2h-8a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h3"/>',
  fill: '<path d="M4 20h4L19 9l-4-4L4 16zM12.500 7.500l4 4"/>',
  send: '<path d="M21 3L10.500 13.500M21 3l-6.500 18-4-7.500L3 9.500z"/>',
  chat: '<path d="M4 5h16v11.500h-9L6.500 20.500v-4H4z"/>',
  diff: '<path d="M6 3h8l4 4v14H6zM12 9v5M9.500 11.500h5M9.500 17h5"/>',
  list: '<path d="M9 6h11M9 12h11M9 18h11M4.500 6h.01M4.500 12h.01M4.500 18h.01"/>',
  look: '<circle cx="10.500" cy="10.500" r="6.500"/><path d="M15.500 15.500L21 21"/>',
  spark: '<path d="M12 3l2.200 6.800L21 12l-6.800 2.200L12 21l-2.200-6.800L3 12l6.800-2.200z"/>',
  gear: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
  save: '<path d="M5 4h11l3.500 3.500V20H5zM8.500 4v5h6V4M8.500 20v-6h7v6"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.700 0l3-3A4 4 0 0 0 13 5.300l-1 1M14 10a4 4 0 0 0-5.700 0l-3 3A4 4 0 0 0 11 18.700l1-1"/>',
  cols: '<rect x="3.500" y="4.500" width="17" height="15" rx="2"/><path d="M12 4.500v15"/>',
  rows: '<rect x="3.500" y="4.500" width="17" height="15" rx="2"/><path d="M7 9h10M7 12h10M7 15h6"/>',
  folder: '<path d="M3.500 6h6l2 2.500h9V19h-17z"/>',
  cam: '<rect x="3" y="7" width="18" height="13" rx="2.500"/><path d="M8.500 7L10 4h4l1.500 3"/><circle cx="12" cy="13.500" r="3.500"/>',
  key: '<circle cx="8" cy="15" r="4.500"/><path d="M11.500 11.500L20 3M16 7l3 3"/>',
  unplug: '<path d="M12 3v8M6.500 6.500a8 8 0 1 0 11 0"/>',
  next: '<path d="M5 12h14M13 6l6 6-6 6"/>',
};

const CODE = '<path d="M8.500 7L3.500 12l5 5M15.500 7l5 5-5 5"/>';

const CHEV = '<path d="M5 9l7 7 7-7"/>';

// a developer behind a laptop
const DEV =
  '<circle cx="12" cy="4.200" r="3.200"/><path d="M5.500 11.500c.6-1.600 2.700-2.200 6.500-2.200s5.900.6 6.500 2.200"/><rect x="4" y="11.500" width="16" height="9" rx="1.500"/><path d="M1.500 22.500h21M9.500 14l-2 2 2 2M14.500 14l2 2-2 2M12.700 13.700l-1.400 4.600"/>';

const DO = {
  dcreate: P.plus,
  dundook: P.bin,
  ddelok: P.bin,
  dbranchok: P.check,
  dmsgok: P.check,
  dmergeok: P.check,
  quitok: P.unplug,
  quitno: P.x,
  closedok: P.check,
  outdel: P.bin,
  outdelok: P.bin,
  leftdel: P.bin,
  addpr: I.pr,
  addprok: P.plus,
  repoadd: P.plus,
  repook: P.plus,
  repodel: P.bin,
  repodelok: P.bin,
  close: P.x,
  abort: P.x,
  settled: P.check,
  addsk: P.plus,
  addok: P.plus,
  new: P.plus,
  create: P.plus,
  checknow: I.rebase,
  skcheck: I.rebase,
  recheck: I.rebase,
  recheck2: I.rebase,
  restart: I.rebase,
  lookreset: P.undo,
  chrome: P.out,
  claude: P.term,
  term: P.term,
  ext: P.term,
  tr: P.term,
  stopclaude: P.stop,
  sstop: P.stop,
  sstart: P.play,
  review: P.spark,
  outrun: P.play,
  outfolder: P.folder,
  comcheck: P.spark,
  comload: I.fetch,
  skup: I.fetch,
  fetch: I.fetch,
  rebase: I.rebase,
  commits: P.list,
  copy: P.copy,
  copynote: P.copy,
  source: P.out,
  ntopen: P.next,
  spopen: P.next,
  spdev: P.next,
  extcopy: P.copy,
  exturl: P.copy,
  extension: P.folder,
  folders: P.save,
  rbsave: P.save,
  skok: P.save,
  edit: P.fill,
  eye: '<path d="M2.5 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12z"/><circle cx="12" cy="12" r="3"/>',
  fshow: P.play,
  fshowok: P.play,
  fstop: P.stop,
  fsend: P.spark,
  fask: P.spark,
  fdrop: P.x,
  fundo: P.undo,
  skdel: P.bin,
  skdel2: P.bin,
  skdelok: P.bin,
  skdrop: P.bin,
  skdropok: P.bin,
  skdraft: P.look,
  sksave: P.save,
  skask: P.spark,
  skstop: P.stop,
  dbdel: P.bin,
  dbdelok: P.bin,
  del: P.bin,
  delok: P.bin,
  line: P.fill,
  fillall: P.fill,
  indiff: P.diff,
  gofind: P.next,
  gocom: P.next,
  whole: P.rows,
  thread: P.chat,
  match: P.look,
  pr: I.pr,
  runbot: I.bot,
  rblink: P.link,
  ghlogin: P.key,
  ghsave: P.key,
  ghtest: P.check,
  ghcancel: P.unplug,
};

const doIcon = (a, v, t) =>
  a == 'chosen'
    ? P.fill
    : a == 'st' || a == 'mark'
      ? /^Reopen|still/.test(t)
        ? P.undo
        : t == 'Dismiss'
          ? P.x
          : P.check
      : a == 'two'
        ? /one/.test(t)
          ? P.rows
          : P.cols
        : a == 'page'
          ? /GitHub/.test(t)
            ? P.key
            : { work: P.look, skills: P.spark, settings: P.gear }[v]
          : DO[a];

const ic = d => icon(d).replace('<svg ', '<svg class="bi" ');

const bi = (a, v, t) => {
  const d = doIcon(a, v, t);
  return d ? ic(d) : '';
};
