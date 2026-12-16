<script lang="ts">
  import { onMount } from 'svelte';
  import { collectionApi, message, partsHref } from './api';
  import type { Library, PartsLinks, PrintEstimate } from './api';
  import { currentHost } from './host';
  import ModelDetails from './model-details.svelte';
  import PrintSetup from './print-setup.svelte';
  import PrintablesImport from './printables-import.svelte';

  const host = currentHost();
  const t = host.t;
  const lifetime = new AbortController();
  const signal = AbortSignal.any([lifetime.signal, host.signal]);
  const api = collectionApi(host, signal);

  let library = $state.raw<Library>({ collections: [], models: {} });
  let partLinks = $state.raw<PartsLinks>({});
  let selected = $state('');
  let showProjects = $state(false);
  let thumbnails = $state.raw<Record<string, string>>({});
  const requestedThumbnails = new Set<string>();
  const pendingThumbnails = new Set<string>();
  let thumbnailTimer: ReturnType<typeof setTimeout> | undefined;
  let loadingThumbnails = false;
  let query = $state('');
  let name = $state('');
  let links = $state('');
  let source = $state('');
  let profileOpen = $state(false);
  let readingCollection = $state(false);
  let replace = $state(false);
  let showImport = $state(false);
  let loading = $state(true);
  let working = $state(false);
  let detailModel = $state('');
  let printModel = $state('');
  let printFile = $state('');
  let saving = $state('');
  let savingProject = $state('');
  let saved = $state('');
  let loadError = $state('');
  let partsError = $state('');
  let actionError = $state('');
  let formError = $state('');
  const savedProjects = $derived(library.saved ?? []);
  const active = $derived(showProjects
    ? { name: t('projects.title'), models: savedProjects, source: undefined }
    : library.collections.find((collection) => collection.name === selected));
  const thumbnail = (ids: string[]) => ids.map((id) => thumbnails[id]).find(Boolean);

  const loadThumbnails = async () => {
    if (loadingThumbnails || signal.aborted) return;
    loadingThumbnails = true;
    try {
      while (pendingThumbnails.size && !signal.aborted) {
        const ids = [...pendingThumbnails].slice(0, 24);
        for (const id of ids) pendingThumbnails.delete(id);
        const result = await api.thumbnails(ids);
        thumbnails = { ...thumbnails, ...result };
      }
    } catch {
      pendingThumbnails.clear();
    } finally {
      loadingThumbnails = false;
    }
  };

  const watchThumbnail = (node: HTMLElement, ids: string[]) => {
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry?.isIntersecting) return;
      observer.disconnect();
      for (const id of ids) {
        if (requestedThumbnails.has(id)) continue;
        requestedThumbnails.add(id);
        pendingThumbnails.add(id);
      }
      clearTimeout(thumbnailTimer);
      thumbnailTimer = setTimeout(() => void loadThumbnails(), 35);
    }, { rootMargin: '180px' });
    observer.observe(node);
    return { destroy: () => observer.disconnect() };
  };

  const hideThumbnail = (event: Event) => {
    const image = event.currentTarget as HTMLImageElement;
    image.hidden = true;
  };
  const filtered = $derived((active?.models ?? []).filter((id) => {
    const match = query.trim().toLowerCase();
    return `${library.models[id]?.title ?? ''} ${id}`.toLowerCase().includes(match);
  }));

  const getLinks = async () => {
    try {
      partLinks = await api.links();
      partsError = '';
    } catch (error) {
      if (!signal.aborted) partsError = message(host, error);
    }
  };

  const load = async () => {
    loading = true;
    loadError = '';
    try {
      library = await api.library();
      selected = library.collections[0]?.name ?? '';
      showProjects = library.collections.length === 0 && savedProjects.length > 0;
      showImport = library.collections.length === 0 && !showProjects;
      await getLinks();
    } catch (error) {
      if (!signal.aborted) loadError = message(host, error);
    } finally {
      loading = false;
    }
  };

  const select = (collection: string, projects = false) => {
    selected = collection;
    showProjects = projects;
    query = '';
    detailModel = '';
    printModel = '';
    printFile = '';
    actionError = '';
    saved = '';
  };

  const openImport = (collection = '') => {
    name = collection;
    links = '';
    source = library.collections.find((item) => item.name === collection)?.source ?? '';
    replace = false;
    formError = '';
    showImport = true;
  };

  const loadSource = (collection: { name: string; url: string; models: string[] }) => {
    source = collection.url;
    const sourceID = source.split('/').at(-1);
    name = library.collections.find((item) => item.source?.split('/').at(-1) === sourceID)?.name
      ?? new TextDecoder().decode(new TextEncoder().encode(collection.name).slice(0, 100)).replace(/\uFFFD$/u, '').trim();
    links = collection.models.join('\n');
    formError = '';
  };

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (profileOpen || working || readingCollection || savingProject) return;
    working = true;
    formError = '';
    try {
      const next = await api.import(name, links, replace, source);
      library = next;
      const wanted = name.trim().toLowerCase();
      const sourceID = source.split('/').at(-1);
      const existing = next.collections.find((collection) =>
        sourceID && collection.source?.split('/').at(-1) === sourceID);
      select(existing?.name ?? next.collections.find((collection) => collection.name.toLowerCase() === wanted)?.name ?? next.collections.at(-1)?.name ?? '');
      showImport = false;
      await getLinks();
    } catch (error) {
      if (!signal.aborted) formError = message(host, error);
    } finally {
      working = false;
    }
  };

  const save = async (id: string) => {
    if (saving || working) return;
    saving = id;
    saved = '';
    actionError = '';
    try {
      const result = await api.save(id);
      partLinks = { ...partLinks, [id]: result.part };
      partsError = '';
      saved = result.created ? t('saved') : t('already_saved');
    } catch (error) {
      if (!signal.aborted) actionError = message(host, error);
    } finally {
      saving = '';
    }
  };

  const saveProject = async (id: string) => {
    if (savingProject || working) return;
    savingProject = id;
    actionError = '';
    saved = '';
    try {
      library = await api.saveProject(id);
      saved = t('projects.confirmed');
    } catch (error) {
      if (!signal.aborted) actionError = message(host, error);
    } finally {
      savingProject = '';
    }
  };

  const toggleDetails = (id: string) => {
    detailModel = detailModel === id ? '' : id;
    printModel = '';
    printFile = '';
  };

  const prepareModel = (id: string, file = '') => {
    detailModel = id;
    printModel = id;
    printFile = file;
  };

  const holdEstimate = (id: string, estimate: PrintEstimate) => {
    const item = library.models[id];
    if (item && (!item.estimate || item.estimate.date < estimate.date)) {
      library = { ...library, models: { ...library.models, [id]: { ...item, estimate } } };
    }
  };

  onMount(() => {
    void load();
    return () => { lifetime.abort(); clearTimeout(thumbnailTimer); };
  });
</script>

<section class="collections-page" aria-labelledby="collections-heading">
  <header class="top">
    <div>
      <h1 id="collections-heading">{t('title')}</h1>
      <p>{t('summary')}</p>
    </div>
    {#if !loading && !loadError && !showImport}
      <button class="primary" type="button" onclick={() => openImport()}>{t('import_links')}</button>
    {/if}
  </header>

  {#if loading}
    <p role="status">{t('loading')}</p>
  {:else if loadError}
    <div class="notice" role="alert">{loadError}</div>
    <button class="secondary" type="button" onclick={load}>{t('retry')}</button>
  {:else}
    {#if showImport}
      <form class="panel import" onsubmit={submit}>
        <div class="section-heading">
          <h2>{t('import_links')}</h2>
          {#if library.collections.length}
            <button type="button" class="quiet" disabled={working || readingCollection} onclick={() => (showImport = false)}>{t('cancel')}</button>
          {/if}
        </div>
        <PrintablesImport {source} {library} bind:profileOpen onLibrary={(next) => {
          library = next;
          if (!selected) select(next.collections[0]?.name ?? '');
        }} onCollection={loadSource} onReading={(value) => (readingCollection = value)} />
        {#if !profileOpen}
        <label for="collection-name">{t('collection_name')}</label>
        <input id="collection-name" bind:value={name} maxlength="100" required disabled={working} />
        <label for="model-links">{t('model_links')}</label>
        <textarea id="model-links" bind:value={links} rows="5" maxlength="100000" aria-describedby="link-help" disabled={working}></textarea>
        <p id="link-help" class="meta">{t('link_help')}</p>
        <label class="check">
          <input type="checkbox" bind:checked={replace} disabled={working} />
          {t('replace')}
        </label>
        {#if replace}
          <p class="meta">{t('replace_help')}</p>
        {/if}
        {#if formError}<div class="notice" role="alert">{formError}</div>{/if}
        <button type="submit" class="primary" disabled={working || readingCollection || !!saving}>
          {working ? t('importing') : source ? t('printables.save') : t('import_links')}
        </button>
        {/if}
      </form>
    {/if}

    {#if library.collections.length || savedProjects.length}
      <div class="workspace">
        <nav class="panel shelves" aria-label={t('collections')}>
          <h2>{t('collections')}</h2>
          <ul>
            <li>
              <button class="collection" type="button" aria-pressed={showProjects} onclick={() => select('', true)}>
                <span>{t('projects.title')}</span><span class="count">{savedProjects.length}</span>
              </button>
            </li>
            {#each library.collections as collection (collection.name)}
              <li>
                <button class="collection" type="button" aria-pressed={!showProjects && selected === collection.name} onclick={() => select(collection.name)}>
                  <span class="collection-label">
                    {#key collection.models.slice(0, 3).join(',')}
                      <span class="preview cover" use:watchThumbnail={collection.models.slice(0, 3)}>
                        {#if thumbnail(collection.models.slice(0, 3))}
                          {#key thumbnail(collection.models.slice(0, 3))}
                            <img src={thumbnail(collection.models.slice(0, 3))} alt="" loading="lazy"
                              referrerpolicy="no-referrer" onerror={hideThumbnail} />
                          {/key}
                        {/if}
                      </span>
                    {/key}
                    <span>{collection.name}</span>
                  </span>
                  <span class="count">{collection.models.length}</span>
                </button>
              </li>
            {/each}
          </ul>
        </nav>

        {#if active}
          <div class="panel listing">
            <header class="section-heading">
              <h2>{active.name}</h2>
              {#if !showProjects}
                <button type="button" class="quiet" disabled={working} onclick={() => openImport(active.name)}>{t('update_collection')}</button>
              {/if}
            </header>
            {#if active.source}
              <a class="model-title meta" href={active.source} target="_blank" rel="noopener noreferrer">{t('printables.open_source')}</a>
            {/if}
            {#if active.models.length}
              <input type="search" aria-label={t('search_models')} placeholder={t('search_models')} bind:value={query} />
            {/if}
            {#if partsError}
              <div class="notice" role="status">{partsError}</div>
            {/if}
            {#if actionError}<div class="notice" role="alert">{actionError}</div>{/if}
            {#if saved}<p role="status" class="meta">{saved}</p>{/if}
            {#if !active.models.length}
              <p class="meta">{t(showProjects ? 'projects.empty' : 'empty_collection')}</p>
            {:else if !filtered.length}
              <p class="meta">{t('no_results')}</p>
            {:else}
              <ul class="models">
                {#each filtered as id (id)}
                  {@const item = library.models[id]}
                  {@const linked = partLinks[id]}
                  {#if item}
                    <li>
                      <button class="model-identity" type="button" aria-expanded={detailModel === id} onclick={() => toggleDetails(id)}>
                        <span class="preview model-cover" use:watchThumbnail={[id]}>
                          {#if thumbnails[id]}
                            <img src={thumbnails[id]} alt="" loading="lazy" referrerpolicy="no-referrer" onerror={hideThumbnail} />
                          {/if}
                        </span>
                        <span class="model-text">
                          <span class="model-title">{item.title || t('model_number', { id })}</span>
                          {#if item.title}<span class="meta">{t('model_number', { id })}</span>{/if}
                        </span>
                      </button>
                      <div class="model-actions">
                        <button class="secondary print-action" type="button" aria-expanded={printModel === id}
                          onclick={() => printModel === id ? (printModel = '') : prepareModel(id)}>{t('printing.open')}</button>
                        <button class="secondary" type="button" disabled={!!savingProject || working || savedProjects.includes(id)}
                          onclick={() => saveProject(id)}>{t(savedProjects.includes(id) ? 'projects.saved' : 'projects.save')}</button>
                        {#if linked}
                          <a class="secondary" href={partsHref(linked)}>{t('open_parts')}</a>
                        {:else}
                          <button class="secondary" type="button" disabled={!!saving || working} onclick={() => save(id)}>
                            {saving === id ? t('saving') : t('save_parts')}
                          </button>
                        {/if}
                      </div>
                    </li>
                    {#if detailModel === id}
                      <li class="print-panel">
                        <ModelDetails {item} thumbnail={thumbnails[id]} onPrepare={(file) => prepareModel(id, file)} />
                        {#if printModel === id}
                          {#key printFile}
                            <PrintSetup {item} initialFile={printFile} onEstimate={(estimate) => holdEstimate(id, estimate)} />
                          {/key}
                        {/if}
                      </li>
                    {/if}
                  {/if}
                {/each}
              </ul>
            {/if}
          </div>
        {/if}
      </div>
    {/if}
  {/if}
</section>

<style>
  .collections-page { display: grid; gap: 1.25rem; max-inline-size: 73rem; margin-inline: auto; padding: 1.5rem; color: var(--foreground); }
  .top, .section-heading { display: flex; justify-content: space-between; align-items: center; gap: 1rem; }
  .top { align-items: end; flex-wrap: wrap; }
  h1, h2, p { margin: 0; }
  h1 { font-size: clamp(1.6rem, 3vw, 2.2rem); font-weight: 650; letter-spacing: -.025em; }
  h2 { font-size: 1.05rem; font-weight: 650; overflow-wrap: anywhere; }
  .top p, .meta { color: var(--muted-foreground); font-size: .875rem; }
  .top p { margin-block-start: .25rem; }
  .workspace { display: grid; grid-template-columns: minmax(12rem, 1fr) minmax(0, 3fr); gap: 1rem; align-items: start; }
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: .75rem; min-inline-size: 0; padding: 1rem; }
  .import, .listing, .shelves { display: grid; gap: .75rem; }
  .listing { container-type: inline-size; }
  .import { max-inline-size: 45rem; grid-template-columns: minmax(0, 1fr); }
  .import > * { min-inline-size: 0; overflow-wrap: anywhere; }
  .import button[type='submit'] { justify-self: start; }
  ul { margin: 0; padding: 0; list-style: none; }
  button, .secondary { cursor: pointer; font: inherit; font-size: .875rem; }
  button:disabled { cursor: default; opacity: .55; }
  .primary, .secondary, .quiet { border: 1px solid transparent; border-radius: .45rem; min-block-size: 2.2rem; padding: .4rem .8rem; font-weight: 600; }
  .primary { background: var(--primary-fill, var(--primary)); color: var(--primary-foreground); }
  .secondary { background: var(--background); color: var(--foreground); border-color: var(--border); text-decoration: none; white-space: nowrap; }
  .quiet { color: var(--foreground); white-space: nowrap; }
  .collection { display: flex; justify-content: space-between; align-items: center; gap: .5rem; inline-size: 100%; text-align: start; border-radius: .45rem; padding: .5rem; overflow-wrap: anywhere; }
  .collection[aria-pressed='true'], .quiet:hover, .secondary:hover, .collection:hover { background: var(--accent); color: var(--accent-foreground); }
  .count { color: var(--muted-foreground); font-variant-numeric: tabular-nums; }
  .check { display: flex; align-items: center; gap: .5rem; }
  input:not([type='checkbox']), textarea { inline-size: 100%; border: 1px solid var(--border); background: var(--background); color: var(--foreground); border-radius: .45rem; padding: .5rem .65rem; font: inherit; }
  textarea { resize: vertical; }
  .models li { border-block-start: 1px solid var(--border); padding-block: .75rem; }
  .models li:not(.print-panel) {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 26rem);
    align-items: center;
    gap: .75rem;
  }
  .model-actions {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: .5rem;
  }
  .model-actions .secondary {
    box-sizing: border-box;
    display: grid;
    place-items: center;
    min-inline-size: 0;
    min-block-size: 2.75rem;
    padding-inline: .5rem;
    line-height: 1.25;
    text-align: center;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .models li:last-child { padding-block-end: 0; }
  .collection-label, .model-identity { display: flex; align-items: center; gap: .65rem; min-inline-size: 0; }
  .model-identity { text-align: start; color: inherit; background: transparent; padding: 0; border: 0; }
  .preview { flex-shrink: 0; display: block; overflow: hidden; border-radius: .35rem; background: var(--muted); aspect-ratio: 4 / 3; }
  .cover { inline-size: 2.5rem; }
  .model-cover { inline-size: 4rem; }
  .preview img { inline-size: 100%; block-size: 100%; object-fit: cover; }
  .model-text { display: grid; min-inline-size: 0; gap: .15rem; overflow-wrap: anywhere; }
  .model-title { color: var(--foreground); font-weight: 600; text-decoration: underline; text-underline-offset: .15em; }
  .notice { border-inline-start: .2rem solid var(--primary); background: var(--muted); padding: .55rem .75rem; font-size: .875rem; }
  :is(a, button, input, textarea):focus-visible { outline: 2px solid var(--ring); outline-offset: 3px; }
  @container (max-width: 43rem) {
    .models li:not(.print-panel) { grid-template-columns: minmax(0, 1fr); }
    .model-actions { inline-size: min(100%, 26rem); }
  }
  @container (max-width: 27rem) {
    .model-actions { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .print-action { grid-column: 1 / -1; }
  }
  @media (max-width: 46rem) {
    .workspace { grid-template-columns: minmax(0, 1fr); }
    .collections-page { padding: .85rem; }
    .section-heading { flex-wrap: wrap; }
  }
</style>
