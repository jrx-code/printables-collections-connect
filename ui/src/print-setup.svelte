<script lang="ts">
  import { ApiError } from '@prusa/connect';
  import { onMount } from 'svelte';
  import { collectionApi, estimateText, message, type PrintEstimate, type Model, type PrintOptions, type SliceJob } from './api';
  import { currentHost } from './host';

  let { item, initialFile = '', onEstimate }: {item: Model; initialFile?: string; onEstimate?: (estimate: PrintEstimate) => void} = $props();
  const host = currentHost();
  const t = host.t;
  const lifetime = new AbortController();
  const signal = AbortSignal.any([lifetime.signal, host.signal]);
  const api = collectionApi(host, signal);

  let options = $state<PrintOptions>();
  let device = $state('');
  let file = $state('');
  let upload = $state<File>();
  let showUpload = $state(false);
  let tool = $state(0);
  let preset = $state('draft');
  let plate = $state('standard');
  let brand = $state('generic');
  let job = $state<SliceJob>();
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let sentMessage = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  const target = $derived(options?.printers.find(p => p.id === device));
  const selected = $derived(target?.tools.find(t => t.number === tool));
  const matchingEstimate = $derived(item.estimate && !upload && item.estimate.file === file &&
    item.estimate.tool === tool && item.estimate.nozzle === selected?.nozzle &&
    item.estimate.material === selected?.material.toUpperCase() && item.estimate.brand === brand &&
    item.estimate.plate === plate && item.estimate.preset === preset ? item.estimate : undefined);
  const complete = $derived(job?.state === 'done');
  const swatch = $derived(/^#[0-9a-f]{6}([0-9a-f]{2})?$/iu.test(selected?.color ?? '') ? selected?.color : undefined);
  const working = $derived(busy || job?.state === 'queued' || job?.state === 'running');
  const compatible = (entry: NonNullable<typeof selected>) =>
    entry.nozzle === 0.4 && ['PLA', 'PETG'].includes(entry.material.toUpperCase());

  const load = async () => {
    loading = true;
    error = '';
    try {
      options = await api.printOptions(item.id);
      device = options.printers[0]?.id ?? '';
      tool = options.printers[0]?.tools.find(compatible)?.number ?? 0;
      file = options.files.find(candidate => candidate.id === initialFile)?.id ?? options.files[0]?.id ?? '';
      showUpload = options.files.length === 0;
    } catch (issue) {
      if (!signal.aborted) error = message(host, issue);
    } finally { loading = false; }
  };

  const poll = () => {
    if (!job || job.sent || signal.aborted || job.state === 'failed' || job.state === 'canceled') return;
    timer = setTimeout(async () => {
      if (!job || signal.aborted || busy) { poll(); return; }
      try {
        const result = await api.printJob(job.id);
        if (job.state !== 'done' && result.estimate) onEstimate?.(result.estimate);
        job = result;
        poll();
      } catch (issue) {
        if (!signal.aborted) error = message(host, issue);
      }
    }, job.state === 'done' ? 3500 : 1000);
  };

  const prepare = async (event: SubmitEvent) => {
    event.preventDefault();
    if (working || !selected || !options || !(upload || file)) return;
    busy = true;
    error = '';
    sentMessage = '';
    clearTimeout(timer);
    job = undefined;
    let stored = '';
    const storage = options.storage;
    try {
      if (upload) {
        const ext = upload.name.match(/\.(stl|3mf)$/iu)?.[0].toLowerCase();
        if (!ext || upload.size < 1 || upload.size > 32 * 1024 * 1024) {
          error = t('error.invalid_model_file');
          return;
        }
        stored = crypto.randomUUID().replaceAll('-', '') + ext;
        await host.client.uploadStorageObject({ path: { storage }, query: { path: 'JI-Collections/incoming/' + stored }, body: upload }, signal);
      }
      job = await api.preparePrint(item.id, {
        device, file, tool, plate, preset, brand, material: selected.material.toUpperCase(),
        ...(stored ? { upload: stored, upload_name: upload?.name } : {}),
      });
      poll();
    } catch (issue) {
      if (!signal.aborted) {
        error = message(host, issue);
        if (issue instanceof ApiError && issue.code === 'printables-collections/DOWNLOAD_IN_BROWSER') showUpload = true;
      }
    } finally {
      if (stored) {
        await host.client.deleteStorageEntry({
          path: { storage }, query: { path: 'JI-Collections/incoming/' + stored },
        }, AbortSignal.timeout(4000)).catch(() => undefined);
      }
      busy = false;
    }
  };

  const dispatch = async (action: 'print' | 'queue') => {
    if (!job || busy || job.sent) return;
    busy = true;
    error = '';
    try {
      job = await api.dispatchPrint(job.id, action);
      sentMessage = t(action === 'queue' ? 'printing.queued' : 'printing.sent');
    } catch (issue) {
      if (!signal.aborted) error = message(host, issue);
    } finally { busy = false; }
  };

  const reset = () => {
    clearTimeout(timer);
    job = undefined;
    error = '';
    sentMessage = '';
  };

  onMount(() => {
    void load();
    return () => { lifetime.abort(); clearTimeout(timer); };
  });
</script>

{#if loading}<p role="status">{t('loading')}</p>{/if}
{#if error}<p class="feedback" role="alert">{error}</p>{/if}
{#if !loading && !options}
  <button type="button" onclick={load}>{t('retry')}</button>
{:else if options && !options.printers.length}
  <p>{t('printing.no_printer')}</p>
{:else if options}
  <form onsubmit={prepare} hidden={complete}>
    <fieldset disabled={working}>
      {#if options.files.length}
        <label class="full-width">{t('printing.file')}
          <select bind:value={file} disabled={!!upload}>
            {#each options.files as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
          </select>
        </label>
      {/if}
      {#if options.printers.length > 1}
        <label>{t('printing.printer')}
          <select bind:value={device} onchange={() => tool = 0}>
            {#each options.printers as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
          </select>
        </label>
      {/if}
      <label><span>{t('printing.tool')}{#if swatch}<span class="swatch" style:background={swatch} title={swatch}></span>{/if}</span>
        <select bind:value={tool} required>
          <option value={0} disabled>{t('printing.pick_tool')}</option>
          {#each target?.tools ?? [] as entry (entry.number)}
            <option value={entry.number} disabled={!compatible(entry)}>
              T{entry.number} · {entry.material || t('printing.no_material')} · {entry.nozzle || '–'} mm{entry.color ? ' · ' + entry.color.slice(0, 7) : ''}
            </option>
          {/each}
        </select>
      </label>
      <label>{t('printing.filament')}
        <select bind:value={brand}>
          <option value="generic">{t('printing.generic')}</option>
          <option value="prusament">Prusament</option>
        </select>
      </label>
      <label>{t('printing.plate')}
        <select bind:value={plate}>
          <option value="standard">{t('printing.standard')}</option>
          <option value="cryogrip">CryoGrip</option>
        </select>
      </label>
      <label>{t('printing.preset')}
        <select bind:value={preset}>
          <option value="draft">0.25 mm Draft · 5%</option>
          <option value="hq">0.10 mm Super HQ · 15%</option>
        </select>
      </label>
    </fieldset>
    {#if showUpload}
      <div class="upload"><a href={item.url + '/files'} target="_blank" rel="noopener noreferrer">{t('printing.printables_files')}</a>
        <label>{t('printing.local_file')}
          <input type="file" accept=".stl,.3mf" disabled={working} onchange={(e) => upload = e.currentTarget.files?.[0]} />
        </label>
      </div>
    {/if}
    {#if matchingEstimate}
      <p>{t('details.last_estimate')} · {estimateText(t, matchingEstimate)}</p>
    {/if}
    <div class="actions">
      <button class="primary" type="submit" disabled={working || !selected || !compatible(selected) || !(file || upload)}>{t('details.calculate')}</button>
      {#if !showUpload}<button type="button" disabled={working} onclick={() => showUpload = true}>{t('printing.local_file')}</button>{/if}
    </div>
  </form>
  {#if working}<p role="status">{t('printing.working')}{job && job.progress > 0 ? ' ' + job.progress + '%' : ''}</p>{/if}
  {#if job?.state === 'failed' || job?.state === 'canceled'}<p role="alert">{t('error.slicing_failed')}</p>{/if}
  {#if job?.state === 'done' && job.result}
    <div class="result">
      <p>{t('printing.result', {
        minutes: Math.ceil((job.result.estimated_seconds ?? 0) / 60) || '–',
        grams: job.result.filament_g?.toFixed(1) ?? '–',
      })}</p>
      <div class="actions">
        {#if !job.sent}
          <button class="primary" type="button" disabled={busy || !job.ready} onclick={() => dispatch('print')}>{t('printing.print')}</button>
          <button type="button" disabled={busy} onclick={() => dispatch('queue')}>{t('printing.queue')}</button>
        {/if}
        <button type="button" disabled={busy} onclick={reset}>{t('printing.reset')}</button>
      </div>
      {#if job.sent}
        <p role="status">{sentMessage}</p>
      {:else if !job.ready}
        <p>{t('error.printer_not_ready')}</p>
      {/if}
    </div>
  {/if}
{/if}

<style>
  fieldset {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
    align-items: end;
    gap: .75rem;
    border: 0;
    padding: 0;
    margin: 0 0 .75rem;
    min-inline-size: 0;
  }
  .full-width { grid-column: 1 / -1; }
  label { display: grid; gap: .3rem; min-width: 0; }
  button, select, input { color: inherit; font: inherit; }
  button, select {
    box-sizing: border-box;
    background: var(--background);
    border: 1px solid var(--border);
    border-radius: .45rem;
    padding: .4rem .65rem;
    min-block-size: 2.75rem;
    max-inline-size: 100%;
  }
  select, input[type='file'] { inline-size: 100%; min-inline-size: 0; }
  button { cursor: pointer; font-weight: 600; line-height: 1.25; overflow-wrap: anywhere; }
  button.primary { background: var(--primary-fill, var(--primary)); color: var(--primary-foreground); }
  .actions { display: flex; flex-wrap: wrap; gap: .5rem; }
  .result { display: grid; gap: .5rem; }
  button:disabled { opacity: .6; cursor: default; }
  .upload, .result { margin-block: .7rem; }
  .upload label { margin-block: .55rem; }
  .swatch { display: inline-block; border: 1px solid var(--border); border-radius: 50%; width: .75rem; height: .75rem; margin-inline-start: .4rem; }
  .feedback { font-weight: 600; }
</style>
