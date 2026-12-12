<script lang="ts">
  import { onMount } from 'svelte';
  import { collectionApi, estimateText, type Model, type ModelDetails } from './api';
  import { currentHost } from './host';

  let { item, thumbnail, onPrepare }: {item: Model; thumbnail?: string; onPrepare: (file: string) => void} = $props();
  const host = currentHost();
  const t = host.t;
  const lifetime = new AbortController();
  const signal = AbortSignal.any([lifetime.signal, host.signal]);
  const api = collectionApi(host, signal);
  const maxFileSize = 32 * 1024 * 1024;

  let details = $state<ModelDetails>();
  let file = $state('');
  let unavailable = $state(false);
  let brokenThumbnail = $state(false);
  const selectedFile = $derived(details?.files.find(candidate => candidate.id === file));
  const size = (bytes: number) => bytes >= 1024 * 1024
    ? t('details.mib', { size: (bytes / (1024 * 1024)).toFixed(1) })
    : t('details.kib', { size: Math.max(1, Math.round(bytes / 1024)) });

  onMount(() => {
    void api.details(item.id).then(result => {
      details = result;
      file = result.files.find(entry => entry.id === item.estimate?.file)?.id
        ?? result.files.find(entry => entry.fileSize <= maxFileSize)?.id ?? result.files[0]?.id ?? '';
    }).catch(() => { if (!signal.aborted) unavailable = true; });
    return () => lifetime.abort();
  });
</script>

<section class="details" aria-label={t('details.title')}>
  <div class="about">
    {#if thumbnail && !brokenThumbnail}
      <img src={thumbnail} alt="" referrerpolicy="no-referrer" onerror={() => brokenThumbnail = true} />
    {/if}
    <div class="description">
      <h3>{details?.name || item.title || t('model_number', { id: item.id })}</h3>
      {#if details?.summary}<p>{details.summary}</p>{/if}
      {#if details?.author || details?.license}
        <dl>
          {#if details.author}<dt>{t('details.author')}</dt><dd>{details.author}</dd>{/if}
          {#if details.license}<dt>{t('details.license')}</dt><dd>{details.license}</dd>{/if}
        </dl>
      {:else if unavailable}
        <p role="status">{t('details.unavailable')}</p>
      {:else if !details}
        <p role="status">{t('loading')}</p>
      {/if}
      <a class="button" href={item.url} target="_blank" rel="noopener noreferrer">{t('details.open_printables')}</a>
    </div>
  </div>
  {#if details?.files.length}
    <label>{t('details.files')}
      <select bind:value={file}>
        {#each details.files as entry (entry.id)}
          <option value={entry.id}>{entry.name} · {size(entry.fileSize)}</option>
        {/each}
      </select>
    </label>
    {#if selectedFile && selectedFile.fileSize <= maxFileSize}
      <button class="button" type="button" onclick={() => onPrepare(file)}>{t('details.prepare_file')}</button>
    {/if}
  {:else if details}
    <p>{t('details.no_files')}</p>
  {/if}
  {#if item.estimate}
    <p><strong>{t('details.last_estimate')}</strong> · {item.estimate.name || t('details.local_file')}<br />{estimateText(t, item.estimate)}</p>
    {#if file && item.estimate.file !== file}<p class="meta">{t('details.different_file')}</p>{/if}
  {:else}
    <p class="meta">{t('details.no_estimate')}</p>
  {/if}
</section>

<style>
  .details { display: grid; gap: .75rem; padding-block-end: 1rem; overflow-wrap: anywhere; }
  .about { display: flex; flex-wrap: wrap; gap: .85rem; }
  .about img { inline-size: min(100%, 12rem); aspect-ratio: 4 / 3; object-fit: cover; border-radius: .45rem; }
  .description { display: grid; align-content: start; gap: .55rem; flex: 1 1 14rem; min-inline-size: 0; }
  h3, p, dl, dd { margin: 0; }
  h3 { font-size: 1.05rem; }
  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: .25rem .6rem; }
  dt, .meta { color: var(--muted-foreground); }
  label { display: grid; gap: .3rem; min-inline-size: 0; }
  .button, select { box-sizing: border-box; border: 1px solid var(--border); border-radius: .45rem; background: var(--background); color: inherit; font: inherit; min-block-size: 2.75rem; padding: .45rem .7rem; }
  .button { display: inline-flex; align-items: center; justify-self: start; text-decoration: none; font-weight: 600; cursor: pointer; }
  select { inline-size: 100%; }
</style>
