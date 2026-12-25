'use strict';
// Opens the code in your editor.

const edName = () =>
  S.settings.editor == 'other'
    ? S.settings.editorCmd.split(/\s+/)[0] || 'your editor'
    : S.editors.find(e => e.cmd == S.settings.editor)?.name || S.settings.editor;

const openIn = what => act('dev-editor', what, 'Opening ' + edName());

Object.assign(A, {
  dedit() {
    openIn({ review: W().name });
  },
  dedfind() {
    const w = W(),
      f = F(w);
    openIn({ review: w.name, repo: f.repo, text: f.path, num: f.startLine || f.line });
  },
  deddiff(v) {
    const w = W(),
      f = U.diff[w.name].files[v];
    openIn({ review: w.name, repo: f.repo, text: f.path });
  },
  dedfile(v) {
    const [repo, text] = splitKey(v),
      l = mem(Task().name).line;
    openIn({ review: Task().name, repo, text, num: l?.[0] || 0 });
  },
  dedat(v) {
    const f = Task().findings.find(f => f.id == v);
    openIn({ review: Task().name, repo: f.repo, text: f.path, num: f.line });
  },
  dedtest() {
    openIn({});
  },
});
