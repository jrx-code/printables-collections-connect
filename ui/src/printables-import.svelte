<script lang="ts">
  import { onMount } from 'svelte';
  import { collectionApi, message } from './api';
  import { currentHost } from './host';

  type SourceModels = { name: string; url: string; models: string[] };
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
  let input = $state<string>();
  const from = $derived(input ?? source);
  let loading = $state(false);
  let error = $state('');
  let count = $state<number | undefined>();

  async function preview() {
    if (loading || !from.trim()) return;
    error = '';
    count = undefined;
    loading = true;
    onReading(true);
    try {
      const result = await api.previewCollection(from.trim());
      onCollection(result);
      count = result.models.length;
    } catch (issue) {
      if (!signal.aborted) error = message(host, issue);
    } finally {
      loading = false;
      onReading(false);
    }
  }

  onMount(() => () => lifetime.abort());
</script>

<section class="printables">
  <h3>{t('printables.title')}</h3>
  <label for="printables-collection-url">{t('printables.url')}</label>
  <div class="row">
    <input id="printables-collection-url" type="text" inputmode="url" placeholder="https://www.printables.com/@…/collections/123" value={from} oninput={(event) => (input = event.currentTarget.value)} disabled={loading} />
    <button class="fetch" type="button" onclick={preview} disabled={!from.trim() || loading}>{t('printables.read_url')}</button>
  </div>
  {#if loading}<p role="status">{t('printables.loading')}</p>{/if}
  {#if count !== undefined}<p role="status">{t('printables.loaded', { count })}</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .printables { display:grid; gap:.55rem; background:var(--background); border:1px solid var(--border); border-radius:.55rem; padding:.75rem; }
  h3, p { margin:0; }
  h3 { font-weight:650; }
  p { color:var(--muted-foreground); font-size:.875rem; }
  .row { display:flex; flex-wrap:wrap; gap:.55rem; }
  input { flex:1 1 16rem; min-inline-size:0; border:1px solid var(--border); border-radius:.45rem; color:var(--foreground); background:var(--card); padding:.5rem .65rem; }
  button { border:1px solid var(--primary); border-radius:.45rem; color:var(--foreground); background:var(--card); padding:.45rem .7rem; font-weight:600; }
  button:enabled { cursor:pointer; }
  button:disabled { opacity:.55; }
  .error { border-inline-start:.2rem solid var(--primary); padding-inline-start:.55rem; }
  :is(input, button):focus-visible { outline:2px solid var(--ring); outline-offset:3px; }
</style>
