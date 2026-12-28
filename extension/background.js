importScripts('config.js');
const app = path => fetch(`http://127.0.0.1:${WORKLENS.port}${path}`, {headers: {'X-WorkLens': WORKLENS.key}}).then(r => r.ok ? r.json() : {}, () => ({}));
const version = chrome.runtime.getManifest().version;
// WorkLens writes the extension's files when it starts. When those are newer
// than what Chrome is running, load them, at most once in 10 seconds so that a
// failed update cannot repeat without end.
let reloading = false;
async function current() {
  const {version: want} = await app('/ext/hello?v=' + version);
  if (!want || want === version) return true;
  if (reloading) return false; // another PR tab asked at the same moment
  reloading = true;
  const {tried = 0} = await chrome.storage.local.get('tried');
  if (Date.now() - tried < 10000) { reloading = false; return true }
  await chrome.storage.local.set({tried: Date.now()});
  chrome.runtime.reload();
  return false;
}
current();
// PR tabs that were open before get the new script without a page reload.
chrome.runtime.onInstalled.addListener(async () => {
  for (const t of await chrome.tabs.query({url: chrome.runtime.getManifest().content_scripts[0].matches}))
    chrome.scripting.executeScript({target: {tabId: t.id}, files: ['fill.js']}).catch(() => {});
});

// WorkLens opens the line in a new tab. When this PR's files are already open
// in another tab, the comment goes there and the new tab is closed again. The
// other tab is not reloaded, so comments you are still writing stay.
async function handOver(fill, tab) {
  const reply = !!fill.items[0]?.reply;
  const pr = tab.url?.match(/^https:\/\/github\.com\/[\w.-]+\/[\w.-]+\/pull\/\d+\//)?.[0] || fill.url.replace(/files$/, '');
  const tabs = (await chrome.tabs.query({url: reply ? pr.replace(/\/$/, '') + '*' : pr + '*'})).filter(t => t.id !== tab.id && (reply || /\/pull\/\d+\/(files|changes)/.test(t.url)));
  for (const t of tabs.sort((a, b) => (b.lastAccessed || 0) - (a.lastAccessed || 0))) {
    const ok = await chrome.tabs.sendMessage(t.id, {fill}, {frameId: 0}).catch(() => null);
    if (ok !== 'taken') continue; // a tab from before the extension was loaded cannot answer, and one without the comment does not take a reply
    await chrome.tabs.update(t.id, {active: true});
    await chrome.windows.update(t.windowId, {focused: true});
    await chrome.tabs.remove(tab.id);
    return true;
  }
  return false;
}
chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  if (msg !== 'fill' || !sender.tab || sender.frameId !== 0) return;
  (async () => {
    if (!await current()) return; // the new version asks again when it is loaded
    const {fill} = await app(`/ext/fill?v=${version}&url=` + encodeURIComponent(sender.url));
    if (!fill || await handOver(fill, {...sender.tab, url: sender.url})) return reply({});
    reply({fill});
  })();
  return true;
});
