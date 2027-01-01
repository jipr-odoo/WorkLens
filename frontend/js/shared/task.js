'use strict';
// The work task that a review or task belongs to, on the site where your team keeps them.

const isLink = t => /^https?:\/\//.test(t || '');

// saved for this one, or the number in the commit message after the address from Settings
const taskLink = w => {
  const n = w.task || w.taskId;
  return isLink(n) ? n : n && S.settings.taskUrl ? S.settings.taskUrl + n : '';
};

const taskBtn = (w, small) => {
  const t = taskLink(w),
    b = B('task', icon(I.task) + (small ? '' : 'Open task'), '', small ? 'ic' : '', `title="${E(t || 'Open the task in Chrome')}" aria-label="Open task"`);
  if (small || !t) return b;
  const n = w.task || w.taskId;
  return `<span class="split">${b}<details name="rm" id="d-task" class="pill btn"><summary title="Change the task" aria-label="Change the task">${icon(CHEV)}</summary><div class="menu"><p><b>${isLink(n) ? 'Your own link' : 'Task ' + E(n)}</b><br><span class="mut">${w.task ? `Saved for this ${w.dev ? 'task' : 'review'}` : 'Found in the commit message'}</span></p>${Bi('taskset', 'Change', '', '', P.fill)}${w.task ? Bi('taskdel', isLink(n) ? 'Delete this link' : 'Delete this number', '', '', P.bin) : ''}</div></details></span>`;
};

// asks for what is missing: only the number, or the whole link when Settings has no address
const taskDlg = () => {
  const w = W(),
    base = S.settings.taskUrl,
    here = `Saved for this ${w.dev ? 'task' : 'review'} only.`;
  dlg(
    base
      ? `<h2>Which task?</h2>${taskLink(w) ? '' : '<p class="mut" style="margin-bottom:12px">There is no task number in the commit message.</p>'}<label class="f" for="tkin">Task number<span class="tkin"><code>${E(base)}</code><input type="text" id="tkin" value="${E(w.task || w.taskId)}" placeholder="1234567" spellcheck="false" autocomplete="off"></span></label><p class="mut" style="margin-top:8px">${here}</p>${ERR}${buttons('tasksave', 'Save and open')}`
      : `<h2>Link of the task</h2><label class="f" for="tkin">Paste the address of the task<input type="text" id="tkin" value="${E(isLink(w.task) ? w.task : '')}" placeholder="https://www.example.com/project/tasks/1234567" spellcheck="false" autocomplete="off"></label><p class="mut" style="margin:8px 0 14px">${here}</p><div class="note">${w.taskId ? `The commit message says task <b>${E(w.taskId)}</b>. ` : ''}Set the address once in Settings, and this button finds the task by itself.<div class="row" style="margin-top:8px">${Bi('taskwhere', 'Open Settings', '', '', P.gear)}</div></div>${ERR}${buttons('tasksave', 'Save and open')}`,
  );
};

const setTask = () => {
  const b = S.settings.taskUrl;
  return `<p class="mut">The Open task button adds the task number from the commit message to this address, and opens it in Chrome. Without an address, it asks for the link of each task.</p><label class="f" for="taskurl" style="margin:12px 0">Address before the task number<input type="text" id="taskurl" value="${E(b)}" placeholder="https://www.example.com/project/tasks/" spellcheck="false"></label><div class="row">${Bi('taskurl', 'Save', '', '', P.save)}${b ? Bi('taskurldel', 'Remove', '', '', P.bin) : ''}</div>`;
};

Object.assign(A, {
  task() {
    taskLink(W()) ? onW('open-task') : taskDlg();
  },
  taskset: taskDlg,
  async tasksave() {
    try {
      if (!$('#tkin').value.trim()) throw Error(S.settings.taskUrl ? 'type the task number' : 'paste the address of the task');
      await post('set-task', { review: W().name, text: $('#tkin').value });
      A.close();
      await refresh();
      onW('open-task');
    } catch (e) {
      formErr(e);
    }
  },
  async taskdel() {
    await onW('set-task', { text: '' }, 'Deleted');
    refresh();
  },
  taskwhere() {
    A.close();
    U.page = 'settings';
    U.set = 'general';
    U.sq = '';
    draw();
    $('#taskurl').closest('.set').scrollIntoView({ block: 'center' });
    $('#taskurl').focus();
  },
  async taskurl() {
    await act('settings', { settings: { taskUrl: $('#taskurl').value } }, 'Saved');
    refresh();
  },
  async taskurldel() {
    await act('settings', { settings: { taskUrl: '' } }, 'Removed');
    refresh();
  },
});
