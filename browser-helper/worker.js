import { collectModels, inspectProfile, collectionURL } from './printables.js';

const origin = 'https://www.printables.com';
const tabPath = /^\/m\/com\.github\.aux\.jrx-code\.printables-collections-connect\/collections\/?$/u;

function isCollectionsPage(url) {
  try {
    const page = new URL(url);
    const local = page.hostname === '127.0.0.1' || page.hostname === 'localhost';
    return (page.protocol === 'https:' || (local && page.protocol === 'http:')) && tabPath.test(page.pathname);
  } catch {
    return false;
  }
}

chrome.action.onClicked.addListener(async (tab) => {
  if (tab.id === undefined || !isCollectionsPage(tab.url)) return;
  await chrome.scripting.executeScript({ target:{ tabId:tab.id }, files:['bridge.js'] }).catch(() => undefined);
});

const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function run(tabId, func, ...args) {
  const result = await chrome.scripting.executeScript({ target:{ tabId }, func, args });
  return result[0]?.result;
}

async function ready(tabId, read, ...args) {
  for (let attempt = 0; attempt < 56; attempt += 1) {
    const tab = await chrome.tabs.get(tabId);
    if (tab.status === 'complete' && tab.url?.startsWith(`${origin}/`)) {
      const page = await run(tabId, read, ...args);
      if (page) return page;
    }
    await delay(350);
  }
  throw new Error('page');
}

async function readAccount(tabId) {
  const profile = await ready(tabId, inspectProfile, 'profile');
  if (!profile.url) throw new Error(profile.error ?? 'sign_in');
  await chrome.tabs.update(tabId, { url:profile.url });
  const list = await ready(tabId, inspectProfile, 'collections');
  if (list.error) throw new Error(list.error);
  return list;
}

async function sequence(request, sender) {
  const account = request.type === 'account';
  const source = account ? `${origin}/` : collectionURL(request.url, true);
  if (!source) return { error:'invalid_url' };
  const tab = await chrome.tabs.create({ url:source, active:true, windowId:sender.tab.windowId });
  let interactive = false;
  try {
    if (account) return await readAccount(tab.id);
    if (source.endsWith('/collections')) return await ready(tab.id, inspectProfile, 'collections');
    return await ready(tab.id, collectModels, source);
  } catch (error) {
    if (error.message === 'page' || error.message === 'sign_in') {
      // Leave the ordinary browser page visible when it needs the user's input.
      interactive = true;
      await chrome.tabs.update(tab.id, { active:true }).catch(() => undefined);
    }
    throw error;
  } finally {
    if (!interactive) {
      await chrome.tabs.update(sender.tab.id, { active:true }).catch(() => undefined);
      await chrome.tabs.remove(tab.id).catch(() => undefined);
    }
  }
}

chrome.runtime.onMessage.addListener((request, sender, respond) => {
  if (sender.id !== chrome.runtime.id || sender.frameId !== 0 || !isCollectionsPage(sender.url)) return;
  if (request?.type !== 'account' && request?.type !== 'collection') return;
  sequence(request, sender).then(respond, (error) => {
    const known = ['sign_in', 'page', 'incomplete', 'too_many'];
    respond({ error:known.includes(error.message) ? error.message : 'unavailable' });
  });
  return true;
});
