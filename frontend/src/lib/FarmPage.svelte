<script lang="ts">
  // One shared farm in full.
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { SharedFarm } from '../../bindings/poe2filter/internal/app/models'
  import type { ProfileInfo } from '../../bindings/poe2filter/internal/engine/models'
  import type { Search } from '../../bindings/poe2filter/internal/publicfarm/models'
  import { t, locale } from './i18n.svelte'
  import FarmProof from './FarmProof.svelte'
  import FarmItem from './FarmItem.svelte'
  import { errorText, itemSearch, olderPatch } from './farmShare'

  let { id, game, message = '', confirmAsk, onback, onedit, onremoved }: {
    id: string
    game: string // the version played here
    message?: string
    confirmAsk: (message: string, confirmLabel: string, warn?: boolean) => Promise<boolean>
    onback: () => void
    onedit: (farm: SharedFarm) => void
    onremoved: () => void
  } = $props()

  let farm = $state<SharedFarm | null>(null)
  let error = $state('')
  // Filled by the page's own actions; the caller's message shows before any.
  let note = $state('')
  let busy = $state(false)
  let reporting = $state(false)
  let reasons = $state<string[]>([])
  let profiles = $state<ProfileInfo[]>([])

  const listing = $derived(farm?.listing)
  const doc = $derived(farm?.document)
  const followed = $derived(!!farm?.filter && profiles.some((p) => p.follow?.id === farm?.filter?.id || p.publicId === farm?.filter?.id))

  onMount(() => {
    AppService.OpenSharedFarm(id).then((got) => (farm = got)).catch((e) => (error = errorText(e)))
    AppService.Profiles().then((list) => (profiles = list ?? [])).catch(() => {})
    AppService.PublicProfileReasons().then((list) => (reasons = (list ?? []).filter((r) => r !== 'broken'))).catch(() => {})
  })

  async function act(what: () => Promise<void>) {
    busy = true
    error = note = ''
    try {
      await what()
    } catch (e) {
      error = errorText(e)
    }
    busy = false
  }

  const save = () => act(async () => {
    if (!listing) return
    const on = !listing.saved
    listing.saves = await AppService.SaveSharedFarm(id, on)
    listing.saved = on
  })
  const report = (reason: string) => act(async () => {
    await AppService.ReportSharedFarm(id, reason)
    reporting = false
    note = t('pub.reported')
  })
  const search = (what: Search) => act(() => AppService.OpenFarmSearch(what))
  async function remove() {
    if (!(await confirmAsk(t('fs.removeConfirm', listing?.name ?? ''), t('fs.remove')))) return
    await act(async () => {
      await AppService.RemoveSharedFarm(id)
      onremoved()
    })
  }
  async function follow() {
    const filter = farm?.filter
    if (!filter || !(await confirmAsk(t('fs.followConfirm', filter.name), t('fs.follow'), false))) return
    await act(async () => {
      await AppService.FollowProfile(filter.id)
      profiles = (await AppService.Profiles()) ?? profiles
      note = t('pub.following', filter.name)
    })
  }
  const day = (at: number) => new Date(at * 1000).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })
</script>

<div class="top">
  <button type="button" class="link" onclick={onback}>‹ {t('fs.back')}</button>
  {#if listing}
    <span class="grow"></span>
    {#if listing.own}
      <button type="button" disabled={busy} onclick={() => farm && onedit(farm)}>{t('fs.edit')}</button>
      <button type="button" class="danger" disabled={busy} onclick={remove}>{t('fs.remove')}</button>
    {:else}
      <button type="button" class="link" disabled={busy} aria-expanded={reporting} onclick={() => (reporting = !reporting)}>{t('pub.report')}</button>
    {/if}
    <button type="button" class="save" class:on={listing.saved} aria-pressed={!!listing.saved} disabled={busy} onclick={save}>
      {listing.saved ? '★' : '☆'} {listing.saved ? t('fs.saved') : t('fs.save')} <span class="num">{listing.saves}</span>
    </button>
  {/if}
</div>
{#if reporting}
  <div class="report">
    <span>{t('fs.reportWhy')}</span>
    {#each reasons as reason (reason)}<button type="button" disabled={busy} onclick={() => report(reason)}>{t('pub.reason.' + reason)}</button>{/each}
  </div>
{/if}
{#if note || message}<p class="ok" role="status">{note || message}</p>{/if}
{#if error}<p class="bad" role="alert">{error}</p>{/if}

{#if farm && listing && doc}
  <article>
    <h2>{listing.name}</h2>
    <p class="by">
      {listing.author.split('#')[0]} · {day(listing.updated_at)}
      {#if listing.game}· <span class:old={olderPatch(listing.game, game)} title={olderPatch(listing.game, game) ? t('fs.oldPatch', game) : ''}>{t('fs.game', listing.game)}</span>{/if}
    </p>
    {#if listing.hidden}<p class="bad">{t('fs.hidden')}</p>{/if}
    <div class="tags">{#each listing.tags ?? [] as tag (tag)}{#if t('fs.tag.' + tag) !== 'fs.tag.' + tag}<span>{t('fs.tag.' + tag)}</span>{/if}{/each}</div>
    {#if listing.description}<p class="text">{listing.description}</p>{/if}

    {#each [{ title: t('fs.tablets'), items: doc.tablets }, { title: t('fs.waystones'), items: doc.waystones }] as part (part.title)}
      {#if part.items?.length}
        <h3>{part.title}</h3>
        <div class="items">
          {#each part.items as item, i (i)}<FarmItem {item} texts={farm.texts ?? {}} onsearch={() => search(itemSearch(item))} />{/each}
        </div>
      {/if}
    {/each}

    {#if doc.searches?.length}
      <h3>{t('fs.searches')}</h3>
      <ul class="rows">
        {#each doc.searches as one, i (i)}
          <li><span>{one.name}</span><button type="button" onclick={() => search(one)}>{t('fs.openMarket')}</button></li>
        {/each}
      </ul>
    {/if}

    {#if farm.filter}
      <h3>{t('fs.filter')}</h3>
      <ul class="rows">
        <li>
          <span>{farm.filter.name} <span class="muted">· {farm.filter.author.split('#')[0]} · {t('pub.followers', farm.filter.followers)}</span></span>
          {#if followed}<span class="muted">{t('fs.followed')}</span>{:else}<button type="button" disabled={busy} onclick={follow}>{t('fs.follow')}</button>{/if}
        </li>
      </ul>
    {/if}

    {#if doc.proof}
      <h3>{t('fs.proof')}</h3>
      <FarmProof proof={doc.proof} league={doc.league} />
    {/if}
  </article>
{:else if !error}
  <p class="muted">…</p>
{/if}

<style>
  .top,
  .report {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .grow {
    flex: 1;
  }
  .report {
    padding: 8px 12px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    font-size: 12.5px;
    color: var(--text-2);
  }
  button {
    padding: 6px 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    font-size: 12.5px;
  }
  button:hover:not(:disabled) {
    background: var(--surface-3);
  }
  button:disabled {
    opacity: 0.55;
  }
  button.link {
    border-color: transparent;
    background: transparent;
    color: var(--text-2);
  }
  button.danger {
    color: var(--bad);
  }
  button.save.on {
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  article {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 18px 18px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  h2 {
    margin: 0;
    font-family: var(--serif);
    font-size: 20px;
    font-weight: 600;
    overflow-wrap: anywhere;
    color: var(--gold-bright);
  }
  h3 {
    margin: 10px 0 0;
    padding-bottom: 5px;
    border-bottom: 1px solid var(--line);
    font-family: var(--serif);
    font-size: 13.5px;
    font-weight: 600;
    color: var(--gold);
  }
  .by,
  .muted {
    margin: 0;
    font-size: 12.5px;
    color: var(--muted);
  }
  .old {
    color: var(--warn);
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .tags span {
    padding: 2px 9px;
    border: 1px solid var(--line-strong);
    border-radius: 999px;
    font-size: 11.5px;
    color: var(--text-2);
  }
  .text {
    margin: 4px 0;
    max-width: 78ch;
    font-size: 13.5px;
    line-height: 1.6;
    white-space: pre-line;
    user-select: text;
    overflow-wrap: anywhere;
    color: var(--text);
  }
  .items {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 10px;
  }
  .rows {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .rows li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 7px 0;
    border-bottom: 1px solid var(--line);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .rows li:last-child {
    border-bottom: 0;
  }
  .rows button {
    flex: none;
  }
  .ok,
  .bad {
    margin: 0;
    font-size: 12.5px;
    color: var(--ok);
  }
  .bad {
    color: var(--warn);
  }
</style>
