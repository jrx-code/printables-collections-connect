const origin = 'https://www.printables.com';

export function collectionURL(value, allowProfile = false) {
  try {
    const url = new URL(value);
    if (url.protocol !== 'https:' || !['printables.com','www.printables.com'].includes(url.host) || url.username || url.password) return null;
    const match = url.pathname.match(/^\/@([A-Za-z0-9._-]{1,120})(?:\/collections(?:\/([1-9][0-9]{0,15}))?)?\/?$/u);
    if (allowProfile && match && !match[2]) return `${origin}/@${match[1]}/collections`;
    return match?.[2] ? `${origin}/@${match[1]}/collections/${match[2]}` : null;
  } catch {
    return null;
  }
}

// Executed inside a normal Printables tab. Keep it independent of the worker.
export function inspectProfile(mode) {
  const route = document.location.pathname;
  const visible = (el) => el.getClientRects().length > 0;
  if (mode === 'profile') {
    const avatar = document.querySelector('header button.user-avatar');
    if (!avatar) {
      const login = document.querySelector('header a[href*="auth"], header button[class*="login"], header button[aria-label*="Sign in" i]');
      return login ? { error:'sign_in' } : null;
    }
    const find = () => [...document.querySelectorAll('header a.user-dropdown-item[href]')].find((item) =>
      visible(item) && item.origin === location.origin && /^\/@[A-Za-z0-9._-]+\/collections\/?$/u.test(item.pathname));
    let active = find();
    if (!active && avatar.dataset.jiReadMenu !== 'true') {
      avatar.dataset.jiReadMenu = 'true';
      avatar.click();
      active = find();
    }
    return active ? { url:active.href } : null;
  }
  if (!/^\/@[A-Za-z0-9._-]+\/collections\/?$/u.test(route)) return null;
  const list = document.querySelector('.collections-list');
  if (!list) return null;
  const profile = route.replace(/\/$/u, '');
  const found = new Map();
  for (const link of list.querySelectorAll('a.name[href]')) {
    if (link.origin !== location.origin || !link.pathname.startsWith(`${profile}/`)) continue;
    const id = link.pathname.slice(profile.length + 1).replace(/\/$/u, '');
    if (!/^[1-9][0-9]{0,15}$/u.test(id)) continue;
    const name = link.textContent.trim();
    if (name) found.set(id, { name, url:`${location.origin}${profile}/${id}` });
  }
  // The profile rail shows the number of custom collections. Likes and
  // Downloads have their own routes and are outside this list.
  const countLink = [...document.querySelectorAll('a[href]')].find((a) =>
    a.pathname.replace(/\/$/u, '') === profile && /\d+\s*$/u.test(a.innerText) && !a.closest('header'));
  const count = Number(countLink?.innerText.match(/(\d+)\s*$/u)?.[1]);
  if (found.size > 0 && (!Number.isFinite(count) || count === found.size)) return { collections:[...found.values()] };
  if (count === 0) return { collections:[] };
  return null;
}

// Read model cards as the site's virtual list brings them into view.
export async function collectModels(expectedURL) {
  const expected = new URL(expectedURL);
  const path = location.pathname.replace(/\/$/u, '');
  if (location.origin !== expected.origin || path !== expected.pathname) return null;
  const layout = document.querySelector('.layout:has(.profile-sidebar)');
  const heading = layout?.querySelector('h1:not(.profile-sidebar h1), h2:not(.profile-sidebar h2)');
  const firstModel = layout?.querySelector('a.h[href^="/model/"]');
  if (!heading) return null;
  const name = heading.textContent.trim();
  if (!firstModel) {
    const empty = /(collection is empty|no models (in|have)|prázdná kolekce|kolekce je prázdná|keine modelle|sammlung ist leer|kolekcja jest pusta|brak modeli)/iu;
    return empty.test(layout.innerText) ? {name, url:expectedURL, models:[]} : null;
  }
  const found = new Map();
  const root = document.scrollingElement;
  if (!name || !root) return { error:'page' };
  const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
  window.scrollTo(0, 0);
  await pause(250);
  let atEnd = 0;
  for (let step = 0; step < 140; step += 1) {
    for (const link of layout.querySelectorAll('a.h[href^="/model/"]')) {
      if (link.origin !== location.origin) continue;
      const match = link.pathname.match(/^\/model\/([1-9][0-9]{0,15})(?:-[A-Za-z0-9-]+)?\/?$/u);
      if (match) found.set(match[1], `${location.origin}${link.pathname.replace(/\/$/u, '')}`);
    }
    if (found.size > 250) return { error:'too_many' };
    const end = root.scrollHeight - window.innerHeight;
    if (root.scrollTop >= end - 3) {
      if (++atEnd >= 4) return { name, url:expectedURL, models:[...found.values()] };
      await pause(440);
    } else {
      atEnd = 0;
      window.scrollTo(0, Math.min(end, root.scrollTop + Math.max(140, window.innerHeight * 0.55)));
      await pause(235);
    }
  }
  return { error:'incomplete' };
}
