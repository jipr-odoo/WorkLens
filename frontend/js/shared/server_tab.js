'use strict';
// The Odoo server and its database, for reviews and tasks.

const ownDbs = w => [...new Set([w.dbCreated && w.db, w.baseCreated && w.db + '_base', ...(w.oldDbs || [])].filter(Boolean))];

const dbs = async () => {
  try {
    U.dbs = await get('/api/databases');
    if (tabNow() == 'server') draw();
  } catch {}
};

// the log of a task's tests, while they run
setInterval(async () => {
  if (!S || U.page != 'dev' || !Task() || tabNow() != 'tests') return;
  try {
    const { log } = await get(`/api/log?review=${encodeURIComponent(Task().name)}`),
      e = $('#log');
    if (e && log && log != U.log && !e.contains(getSelection().anchorNode)) {
      const end = e.scrollHeight - e.scrollTop - e.clientHeight < 60;
      U.log = log;
      e.textContent = log;
      if (end) e.scrollTop = e.scrollHeight;
    }
  } catch {}
}, 1500);

// the server's terminal, or the one of the base branch
const svBase = w => w.hasBase && (U.sv ? U.sv == 'server-base' : w.server == 'stopped' && w.baseServer != 'stopped');

const svTerm = w => (svBase(w) ? 'server-base' : 'server');

function serverTab(w) {
  const on = isOn(w.server),
    any = on || isOn(w.baseServer),
    base = svBase(w),
    dis = on ? 'disabled' : '';
  return `<div class="row"><h2>${{ running: `Running at localhost:${base ? w.port + 500 : w.serverPort}`, starting: 'Starting. The first start installs the modules and takes a few minutes', failed: 'The server stopped with an error', stopped: 'Server is stopped' }[base ? w.baseServer : w.server]}</h2><span class="sp"></span>${ownDbs(w).length ? B('dbdel', 'Delete database', '', '', (w.job ? 'disabled ' : '') + 'title="Delete the database and filestore that WorkLens created for this"') : ''}${any ? B('sstop', 'Stop server') : ''}${on ? '' : B('sstart', 'Start server', '', 'p')}${w.server == 'running' ? B('chrome', 'Open in Chrome', '', 'p') : ''}</div>
<div class="g"><label class="f" for="port">Port<input id="port" type="text" inputmode="numeric" data-w="port" value="${E(w.port)}" ${dis}></label><label class="f" for="db">Database<input id="db" type="text" data-w="db" value="${E(w.db)}" ${dis}></label><label class="f" for="mod">Modules to install<input id="mod" type="text" ${w.dev ? 'placeholder="The modules you changed"' : ''} data-w="modules" value="${E(w.modules)}" ${dis}></label><label class="f" for="src">Database starts from<select id="src" data-w="dbSource" ${dis}>${[
    ['demo', 'New database with demo data'],
    ['empty', 'New empty database'],
    ['copy', 'Copy of an existing database'],
  ]
    .map(o => `<option value="${o[0]}" ${o[0] == w.dbSource ? 'selected' : ''}>${o[1]}</option>`)
    .join(
      '',
    )}</select></label>${w.dbSource == 'copy' ? `<label class="f" for="dbc">Copy this database<select id="dbc" data-w="dbCopy" ${dis}><option value="">Choose</option>${(U.dbs || []).map(d => `<option ${d == w.dbCopy ? 'selected' : ''}>${E(d)}</option>`).join('')}</select></label>` : ''}</div>
<p class="mut">Sign in with admin / admin on a new database. ${w.dev ? 'Changes you have not committed run too. The code runs' : "The PR's code runs"} as a normal program on your computer. In the terminal, <b>Ctrl+C</b> stops the server and the up arrow brings the command back, to change it or run it again.</p>${
    w.hasBase
      ? `<div class="row" style="margin-top:10px">${[
          ['server', 'With the PR'],
          ['server-base', 'Base branch'],
        ]
          .map(([k, t]) => B('sv', t, k, (k == 'server-base') == !!base ? 'sel' : '', cur((k == 'server-base') == !!base)))
          .join('')}</div>`
      : ''
  }<div class="xt" data-keep="term"></div>`;
}

Object.assign(A, {
  sv(v) {
    U.sv = v;
    draw();
  },
  sstart() {
    onW('server-start');
  },
  sstop() {
    onW('server-stop');
  },
  chrome() {
    onW('open-server');
  },
  dbdel() {
    const w = W(),
      l = ownDbs(w);
    dlg(
      `<h2>Delete ${l.length > 1 ? 'these databases' : 'this database'}?</h2>${l.map(d => `<p style="margin:6px 0"><code>${E(d)}</code></p>`).join('')}<p style="margin:10px 0">The data and the filestore (attachments and images) are deleted for good. ${w.server == 'stopped' || w.server == 'failed' ? '' : 'The server is stopped first. '}The code and your findings stay, and the next start makes a new database.</p>${buttons('dbdelok', 'Delete database')}`,
    );
  },
  dbdelok() {
    A.close();
    onW('db-drop');
  },
});
