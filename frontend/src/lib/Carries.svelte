<script lang="ts">
  // The carriers' board: find one, whisper to them in the game, and give stars
  // when it is done. The player's own card is made here too.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { CarryBoard, OwnCarry } from '../../bindings/poe2filter/internal/app/models'
  import type { Listing } from '../../bindings/poe2filter/internal/publiccarry/models'
  import { currentLang, t } from './i18n.svelte'
  import ServicePick from './ServicePick.svelte'
  import Segmented from './Segmented.svelte'
  import Toggle from './Toggle.svelte'
  import CarryCard from './CarryCard.svelte'
  import CarryForm from './CarryForm.svelte'
  import { draftOf, levelOf, newCarry, offerNames, servicesWanted, type CarryDraft } from './carryBoard'
  import { errorText } from './farmShare'

  let { confirmAsk }: { confirmAsk: (message: string, confirmLabel: string, warn?: boolean) => Promise<boolean> } = $props()

  const PAGE = 30 // the server's page
  let board = $state<CarryBoard | null>(null)
  let mine = $state<OwnCarry | null>(null)
  let draft = $state<CarryDraft | null>(null) // the form is open while there is one
  let kind = $state('')
  let service = $state('')
  let which = $state<'now' | 'all' | 'contacted'>('now')
  let list = $state<Listing[]>([])
  let page = 0
  let more = $state(false)
  let loading = $state(true)
  let error = $state('')
  let ownError = $state('')
  let busy = $state('') // the card something is being done with
  let notes = $state<Record<string, string>>({})
  let reasons = $state<string[]>([])

  const kinds = $derived(board?.kinds ?? [])
  const names = $derived(offerNames(kinds, currentLang()))
  const wanted = $derived(servicesWanted(kinds, kind, service))
  const levels = $derived(board?.levels ?? [])
  const next = $derived(levelOf(mine?.card?.vouches ?? 0, levels).next)

  onMount(() => {
    AppService.CarryOptions().then((v) => (board = v)).catch(() => {})
    AppService.PublicProfileReasons().then((all) => (reasons = (all ?? []).filter((r) => r !== 'broken'))).catch(() => {})
    const readMine = () => AppService.MyCarry().then((v) => { mine = v; ownError = '' }).catch((e) => (ownError = errorText(e)))
    readMine()
    void load(true)
    // Back from Settings, where the account is connected.
    window.addEventListener('focus', readMine)
    const off = Events.On('carrying', (event) => { if (mine) mine.on = event.data as boolean })
    // Who is carrying changes by the minute.
    const timer = setInterval(() => { if (!document.hidden && !draft && page === 0) void load(true) }, 60_000)
    return () => {
      window.removeEventListener('focus', readMine)
      off()
      clearInterval(timer)
    }
  })

  // A slower answer to an earlier question must not replace a newer one's.
  let asked = 0
  async function load(fresh: boolean) {
    const turn = ++asked
    loading = true
    const at = fresh ? 0 : page + 1
    try {
      const got = (await AppService.Carriers({ league: '', services: wanted, online: which === 'now', only: which === 'contacted' ? 'contacted' : '', page: at })) ?? []
      if (turn !== asked) return
      list = fresh ? got : [...list, ...got.filter((one) => !list.some((have) => have.id === one.id))]
      page = at
      more = got.length === PAGE
      error = ''
    } catch (e) {
      if (turn === asked) error = errorText(e)
    }
    if (turn === asked) loading = false
  }

  async function act(card: Listing, what: () => Promise<string>) {
    busy = card.id
    try {
      notes[card.id] = await what()
    } catch (e) {
      notes[card.id] = errorText(e)
    }
    busy = ''
  }
  const whisper = (card: Listing, id: string) => act(card, async () => {
    const how = await AppService.WhisperCarrier($state.snapshot(card), id)
    card.contacted = true
    return how === 'sent' ? t('cb.sent') : t('cb.copied')
  })
  const stars = (card: Listing, n: number) => act(card, async () => {
    Object.assign(card, await AppService.StarCarrier(card.id, n))
    return t('cb.thanks')
  })
  const report = (card: Listing, reason: string) => act(card, async () => {
    await AppService.ReportCarrier(card.id, reason)
    return t('pub.reported')
  })

  async function setOn(on: boolean) {
    ownError = ''
    try {
      await AppService.SetCarrying(on)
      void load(true)
    } catch (e) {
      ownError = errorText(e)
      if (mine) mine.on = !on // the switch has moved already
    }
  }
  function saved(card: Listing) {
    if (mine) mine.card = card
    draft = null
    void load(true)
  }
  function removed() {
    if (mine) mine = { ...mine, card: null, on: false }
    draft = null
    void load(true)
  }
</script>

{#if draft && board && mine}
  <CarryForm bind:draft card={mine.card} account={mine.account} {board} {confirmAsk} oncancel={() => (draft = null)} onsaved={saved} onremoved={removed} />
{:else}
  <div class="own">
    {#if mine?.card}
      <div class="about">
        <strong>{mine.card.character}</strong>
        <span>{t('cb.vouches', mine.card.vouches)}{#if next}&nbsp;· {t('cb.toNext', next - mine.card.vouches)}{/if}</span>
        {#if mine.card.hidden}<span class="bad">{t('cb.hidden')}</span>{/if}
      </div>
      <div class="switch"><Toggle bind:checked={mine.on} label={t('cb.carrying')} hint={t('cb.carryingHint')} onchange={setOn} /></div>
      <button type="button" onclick={() => mine?.card && (draft = draftOf(mine.card))}>{t('cb.editCard')}</button>
    {:else}
      <p>{mine && !mine.account ? t('cb.needAccount') : t('cb.intro')}</p>
      {#if mine && !mine.account}
        <button type="button" onclick={() => AppService.ShowSettings('account')}>{t('tracker.connect')}</button>
      {:else}
        <button type="button" class="primary" disabled={!mine || !board} onclick={() => (draft = newCarry(mine?.character))}>{t('cb.become')}</button>
      {/if}
    {/if}
  </div>
  {#if ownError}<p class="bad" role="alert">{ownError}</p>{/if}

  <div class="tools">
    <div class="pick"><ServicePick any {kinds} bind:kind chosen={service ? [service] : []} onkind={() => { service = ''; void load(true) }} onpick={(id) => { service = id; void load(true) }} /></div>
    <Segmented small options={[{ value: 'now', label: t('cb.now') }, { value: 'all', label: t('fs.all') }, { value: 'contacted', label: t('cb.contacted') }]} bind:value={which} onchange={() => load(true)} />
  </div>
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  {#if list.length}
    <div class="cards" aria-busy={loading}>
      {#each list as card (card.id)}
        <CarryCard {card} {names} {levels} {wanted} note={notes[card.id] ?? ''} busy={busy === card.id} {reasons}
          onwhisper={(id) => whisper(card, id)} onstars={(n) => stars(card, n)} onreport={(r) => report(card, r)} />
      {/each}
    </div>
  {:else if !loading && !error}
    <p class="none">{which === 'contacted' ? t('cb.noneContacted') : which === 'now' ? t('cb.noneNow') : t('cb.none')}</p>
  {/if}
  {#if more}<button type="button" class="more" disabled={loading} onclick={() => load(false)}>{t('fs.more')}</button>{/if}
  <p class="small">{t('cb.rules')}</p>
{/if}

<style>
  .own {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 12px 14px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .own p,
  .about {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--text-2);
  }
  .about {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .about strong {
    font-family: var(--serif);
    font-size: 15px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .switch {
    flex: 0 1 270px;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 12px;
  }
  .pick {
    flex: 1 1 420px;
    min-width: 0;
  }
  button {
    flex: none;
    padding: 7px 13px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    font-size: 12.5px;
  }
  button:hover:not(:disabled) {
    background: var(--surface-3);
  }
  button.primary {
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(330px, 1fr));
    gap: 10px;
    align-items: start;
  }
  .none {
    margin: 24px 0;
    text-align: center;
    font-size: 13px;
    color: var(--muted);
  }
  .bad {
    margin: 0;
    font-size: 12.5px;
    color: var(--warn);
  }
  .more {
    align-self: center;
  }
  .small {
    margin: 0;
    font-size: 11.5px;
    line-height: 1.5;
    color: var(--muted);
  }
</style>
