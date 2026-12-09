// Installed in the current JI-Collections tab when the user clicks the toolbar button.
(() => {
  const page = 'ji-collections-page-v1';
  const helper = 'ji-collections-helper-v1';
  const ready = () => window.postMessage({ source: helper, type: 'ready' }, window.location.origin);
  if (globalThis.jiCollectionsPrintablesBridge) {
    ready();
    return;
  }
  globalThis.jiCollectionsPrintablesBridge = true;
  let pending = false;
  window.addEventListener('message', async (event) => {
    if (event.source !== window || event.origin !== window.location.origin || event.data?.source !== page) return;
    if (event.data.type === 'ping') {
      ready();
      return;
    }
    const { type, id, url } = event.data;
    if (pending || typeof id !== 'string' || (type !== 'account' && type !== 'collection')) return;
    if (!document.querySelector('[data-ji-printables-import]')) return;
    pending = true;
    let result;
    try {
      result = await chrome.runtime.sendMessage({ type, url });
    } catch {
      result = { error: 'unavailable' };
    } finally {
      pending = false;
    }
    window.postMessage({ source: helper, type: 'result', id, result }, window.location.origin);
  });
  ready();
})();
