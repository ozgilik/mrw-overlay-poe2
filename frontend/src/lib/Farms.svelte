<script lang="ts" module>
  import { newDraft, type FarmDraft } from './farmShare'
  // What the tab was showing, kept by the window that has it.
  export type FarmsState = {
    view: 'list' | 'farm' | 'form'
    open: string
    draft: FarmDraft
    text: string
    tags: string[]
    proof: boolean
    only: '' | 'saved' | 'own'
  }
  export const newFarms = (): FarmsState => ({ view: 'list', open: '', draft: newDraft(), text: '', tags: [], proof: false, only: '' })
</script>

<script lang="ts">
  // Farms players share: found by name, label, tablet and waystone, those of the
  // current patch first.
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { LootSessionView, SharedFarm } from '../../bindings/poe2filter/internal/app/models'
  import type { Listing } from '../../bindings/poe2filter/internal/publicfarm/models'
  import { t } from './i18n.svelte'
  import { money } from './format'
  import Segmented from './Segmented.svelte'
  import Toggle from './Toggle.svelte'
  import FarmForm from './FarmForm.svelte'
  import FarmPage from './FarmPage.svelte'
  import { errorText, itemName, olderPatch, proofFigures } from './farmShare'

  let { farms = $bindable(), sessions, league, sessionLabel, confirmAsk }: {
    farms: FarmsState
    sessions: LootSessionView[]
    league: string
    sessionLabel: (ss: LootSessionView) => string
    confirmAsk: (message: string, confirmLabel: string, warn?: boolean) => Promise<boolean>
  } = $props()

  const PAGE = 24 // the server's page
  let tags = $state<string[]>([])
  let game = $state('')
  let list = $state<Listing[]>([])
  let page = 0
  let more = $state(false)
  let loading = $state(false)
  let error = $state('')
  let message = $state('')

  onMount(() => {
    AppService.FarmTags().then((all) => (tags = all ?? [])).catch(() => {})
    AppService.GameVersion().then((v) => (game = v)).catch(() => {})
    void load(true)
    return () => clearTimeout(timer)
  })

  // A slower answer to an earlier question must not replace a newer one's.
  let asked = 0
  async function load(fresh: boolean) {
    const mine = ++asked
    loading = true
    error = ''
    const next = fresh ? 0 : page + 1
    try {
      const got = (await AppService.SharedFarms({ text: farms.text.trim(), tags: farms.tags, proof: farms.proof, only: farms.only, game: '', page: next })) ?? []
      if (mine !== asked) return
      list = fresh ? got : [...list, ...got.filter((one) => !list.some((have) => have.id === one.id))]
      page = next
      more = got.length === PAGE
    } catch (e) {
      if (mine === asked) error = errorText(e)
    }
    if (mine === asked) loading = false
  }

  let timer: ReturnType<typeof setTimeout> | undefined
  function typed() {
    clearTimeout(timer)
    timer = setTimeout(() => void load(true), 350)
  }
  function pickTag(tag: string) {
    farms.tags = farms.tags.includes(tag) ? farms.tags.filter((x) => x !== tag) : [...farms.tags, tag].slice(-5)
    void load(true)
  }

  function toList() {
    farms.view = 'list'
    message = ''
    void load(true)
  }
  function open(id: string, note = '') {
    message = note
    farms.open = id
    farms.view = 'farm'
  }
  // A draft left unshared is still there; only a farm being changed, or one
  // already shared, makes room for a new one.
  function write() {
    if (farms.draft.id) farms.draft = newDraft()
    farms.view = 'form'
  }
  function edit(farm: SharedFarm) {
    const d = farm.document
    farms.draft = {
      id: farm.listing.id, name: farm.listing.name, description: farm.listing.description, tags: [...(farm.listing.tags ?? [])],
      items: [...(d.tablets ?? []), ...(d.waystones ?? [])].map((one) => ({ ...one, mods: one.mods ?? [] })), texts: { ...(farm.texts as Record<string, string>) },
      searches: d.searches ?? [], filter: d.filter ?? '', league: d.league, session: 0, proof: d.proof ?? null,
    }
    farms.view = 'form'
  }
  function shared(id: string) {
    const note = farms.draft.id ? t('fs.updated') : t('fs.sharedNow')
    farms.draft = newDraft()
    open(id, note)
  }

  const hourly = (one: Listing) => {
    if (!one.proof) return ''
    const f = proofFigures(one.proof)
    const worth = (ex: number) => (ex < 0 ? '-' : '') + money(Math.abs(ex), one.proof?.divine_ex ?? 0)
    if (f.perHour !== null) return t('fs.anHour', worth(f.perHour))
    return f.perMap !== null ? t('fs.aMap', worth(f.perMap)) : ''
  }
</script>

{#if farms.view === 'form'}
  <FarmForm bind:draft={farms.draft} {tags} {sessions} {league} {sessionLabel} oncancel={toList} onshared={shared} />
{:else if farms.view === 'farm'}
  {#key farms.open}
    <FarmPage id={farms.open} {game} {message} {confirmAsk} onback={toList} onedit={edit} onremoved={toList} />
  {/key}
{:else}
  <div class="head">
    <p>{t('fs.intro')}</p>
    <button type="button" class="primary" onclick={write}>{t('fs.new')}</button>
  </div>
  <div class="tools">
    <input type="search" bind:value={farms.text} oninput={typed} maxlength="60" placeholder={t('fs.search')} aria-label={t('fs.search')} spellcheck="false" />
    <Segmented small options={[{ value: '', label: t('fs.all') }, { value: 'saved', label: t('fs.onlySaved') }, { value: 'own', label: t('fs.onlyOwn') }]} bind:value={farms.only} onchange={() => load(true)} />
    <div class="with"><Toggle bind:checked={farms.proof} label={t('fs.withProof')} onchange={() => load(true)} /></div>
  </div>
  <div class="chips">
    {#each tags as tag (tag)}
      <button type="button" class="chip" class:on={farms.tags.includes(tag)} aria-pressed={farms.tags.includes(tag)} onclick={() => pickTag(tag)}>{t('fs.tag.' + tag)}</button>
    {/each}
  </div>
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="list" aria-busy={loading}>
    {#each list as one (one.id)}
      <button type="button" class="farm" onclick={() => open(one.id)}>
        <span class="main">
          <strong>{one.name}</strong>
          <span class="by">
            {one.author.split('#')[0]}{#if one.game}&nbsp;· <span class:old={olderPatch(one.game, game)}>{one.game}</span>{/if}
            {#each (one.tags ?? []).filter((tag) => tags.includes(tag)) as tag (tag)}<i>{t('fs.tag.' + tag)}</i>{/each}
          </span>
          {#if one.description}<span class="text">{one.description}</span>{/if}
          {#if one.tablets?.length || one.waystones?.length}<span class="items" lang="en">{[...(one.tablets ?? []), ...(one.waystones ?? [])].map(itemName).join(' · ')}</span>{/if}
        </span>
        <span class="side">
          {#if one.proof}
            {#if hourly(one)}<b class="num">{hourly(one)}</b>{/if}
            <span>{t('loot.maps', one.proof.maps)}</span>
          {/if}
          <span class:saved={one.saved}>{one.saved ? '★' : '☆'} <span class="num">{one.saves}</span></span>
          {#if one.hidden}<span class="old">{t('fs.hiddenShort')}</span>{/if}
        </span>
      </button>
    {:else}
      {#if !loading && !error}
        <p class="none">{farms.text || farms.tags.length || farms.proof || farms.only ? t('fs.noneFound') : t('fs.none')}</p>
      {/if}
    {/each}
  </div>
  {#if more}<button type="button" class="more" disabled={loading} onclick={() => load(false)}>{t('fs.more')}</button>{/if}
{/if}

<style>
  .head,
  .tools {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .head {
    justify-content: space-between;
  }
  .head p {
    margin: 0;
    max-width: 78ch;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--muted);
  }
  .tools {
    flex-wrap: wrap;
  }
  .tools input {
    flex: 1;
    min-width: 200px;
    padding: 8px 10px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
    color: var(--text);
    font: inherit;
    font-size: 13px;
  }
  .with {
    flex: none;
    width: 150px;
  }
  button {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    padding: 7px 13px;
    font-size: 12.5px;
  }
  button:hover:not(:disabled) {
    background: var(--surface-3);
  }
  button.primary {
    flex: none;
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    padding: 3px 10px;
    border-radius: 999px;
    font-size: 11.5px;
    color: var(--text-2);
  }
  .chip.on {
    border-color: var(--gold-dim);
    background: var(--surface-3);
    color: var(--gold-bright);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .list[aria-busy='true'] {
    opacity: 0.6;
  }
  .farm {
    display: flex;
    gap: 16px;
    width: 100%;
    padding: 12px 14px;
    border-color: var(--line);
    background: var(--surface);
    text-align: left;
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  strong {
    font-family: var(--serif);
    font-size: 15px;
    font-weight: 600;
    overflow-wrap: anywhere;
    color: var(--gold-bright);
  }
  .by {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .by i {
    padding: 0 7px;
    border: 1px solid var(--line-strong);
    border-radius: 999px;
    font-size: 11px;
    font-style: normal;
    color: var(--text-2);
  }
  .text {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: 12.5px;
    line-height: 1.5;
    overflow-wrap: anywhere;
    color: var(--text-2);
  }
  .items {
    font-size: 12px;
    color: var(--muted);
  }
  .side {
    flex: none;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
    font-size: 12px;
    color: var(--muted);
  }
  .side b {
    font-size: 15px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .saved {
    color: var(--gold-bright);
  }
  .old,
  .bad {
    color: var(--warn);
  }
  .bad {
    margin: 0;
    font-size: 12.5px;
  }
  .none {
    margin: 24px 0;
    text-align: center;
    font-size: 13px;
    color: var(--muted);
  }
  .more {
    align-self: center;
  }
</style>
