<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError } from '@prusa/connect';
  import { collectionApi, message } from './api';
  import { currentHost } from './host';

  type Source = { name: string; url: string };
  type SourceModels = Source & { models: string[] };
  type Response = { collections?: Source[]; models?: string[]; url?: string; name?: string; error?: string };
  let { source = '', onCollection, onReading }: {
    source?: string;
    onCollection: (collection: SourceModels) => void;
    onReading: (value: boolean) => void;
  } = $props();
  const host = currentHost();
  const t = host.t;
  const lifetime = new AbortController();
  const signal = AbortSignal.any([lifetime.signal, host.signal]);
  const api = collectionApi(host, signal);
  const helperHref = `/api/v1/modules/${encodeURIComponent(host.namespace)}/browser-helper`;
  const page = 'ji-collections-page-v1';
  const helper = 'ji-collections-helper-v1';
  const known = new Set(['invalid_url','sign_in','page','incomplete','too_many','unavailable']);
  let connected = $state(false);
  let fetching = $state(false);
  let directError = $state('');
  let input = $state('');
  let from = $derived(input || source);
  let pending = $state<{ id: string; type: 'account' | 'collection' }>();
  const busy = $derived(fetching || !!pending);
  $effect(() => onReading(busy));
  let timer: ReturnType<typeof setTimeout> | undefined;
  let available = $state.raw<Source[] | undefined>();
  let selected = $state('');
  let error = $state('');
  let count = $state<number | undefined>();

  const send = (payload: Record<string, unknown>) =>
    window.postMessage({ source: page, ...payload }, window.location.origin);

  function receive(event: MessageEvent) {
    if (event.source !== window || event.origin !== window.location.origin || event.data?.source !== helper) return;
    if (event.data.type === 'ready') {
      connected = true;
      return;
    }
    if (event.data.type !== 'result' || !pending || event.data.id !== pending.id) return;
    const { type } = pending;
    clearTimeout(timer);
    pending = undefined;
    const result = event.data.result as Response | undefined;
    if (!result || result.error) {
      error = result?.error && known.has(result.error) ? result.error : 'unavailable';
      return;
    }
    if (Array.isArray(result.collections)) {
      available = result.collections.filter((item) => item && typeof item.name === 'string' && typeof item.url === 'string');
      selected = available[0]?.url ?? '';
    } else if (type === 'collection' && typeof result.name === 'string' && typeof result.url === 'string' &&
      Array.isArray(result.models) && result.models.every((value) => typeof value === 'string')) {
      onCollection({ name:result.name, url:result.url, models:result.models });
      count = result.models.length;
    } else {
      error = 'unavailable';
    }
  }

  function read(type: 'account' | 'collection', url?: string) {
    if (pending || !connected) return;
    error = '';
    directError = '';
    count = undefined;
    pending = { id:crypto.randomUUID(), type };
    send({ ...pending, url });
    timer = setTimeout(() => {
      pending = undefined;
      error = 'unavailable';
    }, 75000);
  }

  async function preview() {
    if (busy || !from.trim()) return;
    const url = from.trim();
    const profile = /^https:\/\/(?:www\.)?printables\.com\/@[^/?#]+(?:\/collections)?\/?(?:[?#].*)?$/iu;
    if (connected && profile.test(url)) {
      read('collection', url);
      return;
    }
    directError = '';
    error = '';
    count = undefined;
    fetching = true;
    try {
      const result = await api.previewCollection(url);
      onCollection(result);
      count = result.models.length;
    } catch (issue) {
      if (signal.aborted) return;
      if (connected && issue instanceof ApiError && issue.code === 'printables-collections/PRINTABLES_UNAVAILABLE') {
        read('collection', url);
      } else {
        directError = message(host, issue);
      }
    } finally {
      fetching = false;
    }
  }

  onMount(() => {
    window.addEventListener('message', receive);
    send({type:'ping'});
    return () => {
      window.removeEventListener('message', receive);
      clearTimeout(timer);
      lifetime.abort();
      onReading(false);
    };
  });
</script>

<section data-ji-printables-import class="printables">
  <h3>{t('printables.title')}</h3>
  <label for="printables-collection-url">{t('printables.url')}</label>
  <div class="row">
    <input id="printables-collection-url" type="url" placeholder="https://www.printables.com/@…/collections/123" value={from} oninput={(event) => (input = event.currentTarget.value)} disabled={busy} />
    <button class="fetch" type="button" onclick={preview} disabled={!from.trim() || busy}>{t('printables.read_url')}</button>
  </div>
  <p>{t('printables.public_help')}</p>
  {#if !connected}
    <p>{t('printables.connect')}</p>
    <a class="download" href={helperHref} download>{t('printables.download')}</a>
  {/if}
  <button class="account" type="button" onclick={() => read('account')} disabled={!connected || busy}>{t('printables.account')}</button>
    {#if available?.length}
      <label for="printables-account-collection">{t('printables.choose')}</label>
      <div class="row">
        <select id="printables-account-collection" bind:value={selected} disabled={busy}>
          {#each available as item (item.url)}<option value={item.url}>{item.name}</option>{/each}
        </select>
        <button type="button" onclick={() => read('collection', selected)} disabled={!selected || busy}>{t('printables.read_url')}</button>
      </div>
    {:else if available}
      <p>{t('printables.no_collections')}</p>
    {/if}
    {#if busy}<p role="status">{t('printables.loading')}</p>{/if}
    {#if count !== undefined}<p role="status">{t('printables.loaded', { count })}</p>{/if}
    {#if directError || error}<p class="error" role="alert">{directError || t(`printables.error.${error}`)}</p>{/if}
</section>

<style>
  .printables { display:grid; gap:.55rem; background:var(--background); border:1px solid var(--border); border-radius:.55rem; padding:.75rem; }
  h3, p { margin:0; }
  h3 { font-weight:650; }
  p { color:var(--muted-foreground); font-size:.875rem; }
  .row { display:flex; flex-wrap:wrap; gap:.55rem; }
  input, select { flex:1 1 16rem; min-inline-size:0; border:1px solid var(--border); border-radius:.45rem; color:var(--foreground); background:var(--card); padding:.5rem .65rem; }
  button { border:1px solid var(--border); border-radius:.45rem; color:var(--foreground); background:var(--card); padding:.45rem .7rem; font-weight:600; }
  button:enabled { cursor:pointer; }
  button:disabled { opacity:.55; }
  .download { justify-self:start; text-decoration:underline; text-underline-offset:.15em; }
  .fetch { border-color:var(--primary); }
  .account { justify-self:start; }
  .error { border-inline-start:.2rem solid var(--primary); padding-inline-start:.55rem; }
  :is(input, select, button):focus-visible { outline:2px solid var(--ring); outline-offset:3px; }
</style>
