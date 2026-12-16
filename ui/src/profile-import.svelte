<script lang="ts">
  import { collectionApi, message, type Profile, type ProfileRow, type Library } from './api';
  import { currentHost } from './host';
  let { profile, library, onLibrary, signal, busy, close }: {
    profile: Profile;
    library: Library;
    signal: AbortSignal;
    onLibrary: (library: Library) => void;
    busy: (value: boolean) => void;
    close: () => void;
  } = $props();

  const host = currentHost();
  const t = host.t;
  const api = $derived(collectionApi(host, signal));
  const held = $derived(new Set(library.collections.map(c => c.source?.split('/').at(-1))));
  const rows = $derived(profile.collections);
  const fresh = $derived(rows.filter(r => !held.has(r.id)));
  let choice = $state<string[]>();
  const chosen = $derived(choice ?? fresh.map(r => r.id));
  const selected = $derived(rows.filter(r => chosen.includes(r.id)));
  const free = $derived(2000 - library.collections.reduce((s,c) => s+c.models.length,0));
  const extra = $derived(fresh.filter(r => chosen.includes(r.id)));
  const slots = $derived(100 - library.collections.length);
  const over = $derived(extra.length > slots || extra.reduce((s,r) => s+r.count,0) > free);

  let queue = $state.raw<ProfileRow[]>([]);
  let done = $state(0);
  let added = $state(0);
  let unchanged = $state(0);
  let error = $state('');
  let running = $state(false);
  let stop = $state(false);
  const size = (lib: Library, id: string) => lib.collections.find(c => c.source?.split('/').at(-1) === id)?.models.length;

  async function run() {
    if (running) return;
    if (!queue.length) {
      if (over || !selected.length) return;
      queue = selected;
      done = added = unchanged = 0;
    }
    error = '';
    running = true;
    stop = false;
    busy(true);
    try {
      // Read back committed work after a lost response. Replaying a merge is idempotent.
      let current = await api.library();
      onLibrary(current);
      while (!signal.aborted && !stop && done < queue.length) {
        const row = queue[done];
        const before = size(current,row.id);
        current = await api.merge(profile.handle,row.id);
        const after = size(current,row.id);
        if (after === undefined) throw new Error('Missing source after merge');
        if (after === before) unchanged++;
        added += Math.max(0,after-(before ?? 0));
        done++;
        onLibrary(current);
      }
    } catch (issue) {
      if (!signal.aborted) error = message(host,issue);
    } finally {
      running = false;
      busy(false);
    }
  }
</script>

<div class="inline">
  {#if profile.avatar}<img class="avatar" alt="" referrerpolicy="no-referrer" src={profile.avatar} />{/if}
  <div><strong>{profile.name} (@{profile.handle})</strong>
    <p>{t('bulk.total',{ count: rows.length, entries: rows.reduce((s,r)=>s+r.count,0) })}</p>
  </div>
</div>
{#if queue.length}
  <div role="status">
    <strong>{done === queue.length ? t('bulk.complete') : !running ? t('bulk.paused') : stop ? t('bulk.stopping') : queue[done]?.name}</strong>
    <progress value={done} max={queue.length}></progress>
    <p>{t('bulk.progress',{done,total:queue.length,added,unchanged})}</p>
  </div>
  {#if error}<p role="alert">{error}</p>{/if}
  <div class="inline">
    {#if running}
      <button type="button" disabled={stop} onclick={() => stop=true}>{t('bulk.stop')}</button>
    {:else}
      {#if done < queue.length}<button class="primary" type="button" onclick={run}>{t('bulk.resume')}</button>{/if}
      <button type="button" onclick={() => {queue=[];choice=undefined;}}>{t('bulk.back')}</button>
    {/if}
  </div>
{:else if !rows.length}
  <p>{t('bulk.empty')}</p>
{:else}
  <div class="inline">
    <button type="button" onclick={() => choice=rows.map(r=>r.id)}>{t('bulk.all')}</button>
    <button type="button" onclick={() => choice=undefined}>{t('bulk.new')}</button>
    <button type="button" onclick={() => choice=[]}>{t('bulk.none')}</button>
  </div>
  <div class="rows">
    {#each rows as row (row.id)}
      <label>
        <input type="checkbox" checked={chosen.includes(row.id)}
          onchange={e => choice=e.currentTarget.checked ? [...chosen,row.id] : chosen.filter(id=>id!==row.id)} />
        {#if row.image}<img referrerpolicy="no-referrer" loading="lazy" alt="" src={row.image} />{/if}
        <div><strong>{row.name}</strong>
          <p>{t('bulk.count',{count:row.count})} {#if held.has(row.id)} · ✓ {t('bulk.held')}{/if}</p>
        </div>
      </label>
    {/each}
  </div>
  <p>{t('bulk.space',{slots,free})}</p>
  {#if over}<p role="alert">{t('bulk.limit')}</p>{/if}
  <button type="button" class="primary" disabled={!selected.length || over} onclick={run}>
    {t('bulk.import',{count:selected.length})}
  </button>
{/if}
{#if !running}<button type="button" onclick={close}>{t('bulk.manual')}</button>{/if}

<style>
  .inline,label{display:flex;align-items:center;gap:.55rem;overflow-wrap:anywhere}
  .inline{flex-wrap:wrap}
  .rows{max-height:42vh;overflow:auto;overscroll-behavior:contain}
  label{padding:.55rem 0;border-top:1px solid var(--border);cursor:pointer}
  input{accent-color:var(--primary);width:1.15rem;height:1.15rem;flex:none}
  img{width:3rem;height:3rem;object-fit:cover;border-radius:.4rem;flex:none}
  .avatar{border-radius:50%}
  button{font:inherit;font-weight:600;background:var(--card);color:var(--foreground);border:1px solid var(--border);border-radius:.45rem;padding:.5rem .65rem;cursor:pointer}
  button.primary{background:var(--primary);color:var(--primary-foreground)}
  button:disabled{opacity:.55;cursor:default}
  p{color:var(--muted-foreground);font-size:.875rem;margin:0}
  [role=alert]{padding-inline-start:.6rem;border-inline-start:3px solid var(--primary);color:var(--foreground)}
  progress{width:100%;accent-color:var(--primary)}
  div{min-inline-size:0;overflow-wrap:anywhere}
</style>
