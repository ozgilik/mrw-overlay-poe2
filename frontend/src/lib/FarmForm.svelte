<script lang="ts">
  // Writing a farm down: what it is called and about, the tablets and
  // waystones with the modifiers looked for (only what each can roll), and what
  // may go with it: market searches, a filter profile and a session as proof.
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { FarmItem, LootSessionView } from '../../bindings/poe2filter/internal/app/models'
  import type { ProfileInfo } from '../../bindings/poe2filter/internal/engine/models'
  import type { SavedSearch } from '../../bindings/poe2filter/internal/overlay/models'
  import { t } from './i18n.svelte'
  import SearchSelect from './SearchSelect.svelte'
  import FarmProof from './FarmProof.svelte'
  import { LIMITS, affixOffer, cleanText, draftReason, errorText, isTotal, isWaystone, rollOf, withRoll, type FarmDraft } from './farmShare'

  let { draft = $bindable(), tags, sessions, league, sessionLabel, oncancel, onshared }: {
    draft: FarmDraft
    tags: string[]
    sessions: LootSessionView[]
    league: string
    sessionLabel: (ss: LootSessionView) => string
    oncancel: () => void
    onshared: (id: string) => void
  } = $props()

  let account = $state<string | null>(null)
  let game = $state<FarmItem[]>([]) // the game's tablets and waystones
  let saved = $state<SavedSearch[]>([])
  let profiles = $state<ProfileInfo[]>([])
  let error = $state('')
  let itemError = $state('')
  let busy = $state(false)

  onMount(() => {
    const readAccount = () => AppService.CraftAccount().then((name) => (account = name)).catch(() => (account = ''))
    readAccount()
    // Back from Settings, where the account is connected.
    window.addEventListener('focus', readAccount)
    AppService.FarmItems().then((list) => (game = list ?? [])).catch((e) => (itemError = errorText(e)))
    AppService.GetSavedOverlaySearches().then((lib) => (saved = lib?.searches ?? [])).catch(() => {})
    AppService.Profiles().then((list) => (profiles = list ?? [])).catch(() => {})
    if (draft.session && !draft.proof) void pickSession(draft.session)
    return () => window.removeEventListener('focus', readAccount)
  })

  const reason = $derived(draftReason(draft))
  const left = $derived(LIMITS.description - [...draft.description].length)

  function toggleTag(tag: string) {
    if (draft.tags.includes(tag)) draft.tags = draft.tags.filter((x) => x !== tag)
    else if (draft.tags.length < LIMITS.tags) draft.tags = [...draft.tags, tag]
  }

  // ---- Tablets and waystones ---------------------------------------------------

  const count = (waystones: boolean) => draft.items.filter((one) => isWaystone(one.base) === waystones).length
  const room = (base: string) => (isWaystone(base) ? count(true) < LIMITS.waystones : count(false) < LIMITS.tablets)
  // The game's tablets, the unique ones by their own names, and waystones.
  const kinds = $derived(game.filter((one) => room(one.base)).flatMap((one) => [
    { id: one.base, text: one.base },
    ...(one.uniques ?? []).map((name) => ({ id: `${one.base}|${name}`, text: `${name} (${one.base})` })),
  ]))
  function addItem(kind: string) {
    const [base, name] = kind.split('|')
    if (base && room(base)) draft.items = [...draft.items, { base, name, mods: [] }]
  }

  const affixesOf = (base: string) => game.find((one) => one.base === base)?.affixes ?? []
  function affixFor(base: string, stat: string) {
    const known = affixesOf(base).find((a) => a.stat === stat)
    return affixOffer(known ?? { text: draft.texts[stat] || t('fs.unknownMod'), min: 0, max: 0 })
  }
  // By name, a waystone's totals first; what the item has is left out.
  function offers(index: number) {
    const item = draft.items[index]
    const has = new Set((item.mods ?? []).map((m) => m.stat))
    const name = (text: string) => text.replace(/[^a-z]/gi, '')
    return affixesOf(item.base)
      .filter((a) => !has.has(a.stat))
      .map((a) => ({ id: a.stat, text: affixOffer(a).text }))
      .sort((a, b) => Number(isTotal(b.id)) - Number(isTotal(a.id)) || (isTotal(a.id) ? 0 : name(a.text).localeCompare(name(b.text), 'en')))
  }
  function addMod(index: number, stat: string) {
    const item = draft.items[index]
    if (!stat || (item.mods?.length ?? 0) >= LIMITS.mods) return
    item.mods = [...(item.mods ?? []), { stat }]
  }
  function range(low: number, high: number) {
    return low || high ? (low === high ? String(low) : `${low}–${high}`) : ''
  }

  // An item copied in the game: by its button (the clipboard, once) or pasted
  // anywhere in the form.
  async function readItem(raw: string) {
    itemError = ''
    try {
      const got = await AppService.ReadFarmItem(raw)
      if (!room(got.item.base)) {
        itemError = t('fs.noRoom')
        return
      }
      draft.items = [...draft.items, { ...got.item, mods: got.item.mods ?? [] }]
      draft.texts = { ...draft.texts, ...(got.texts as Record<string, string>) }
    } catch (e) {
      itemError = errorText(e)
    }
  }
  function paste(event: ClipboardEvent) {
    const text = event.clipboardData?.getData('text/plain') ?? ''
    // The game rules an item's text off with dashes, in every language.
    if (!/^-{8}\s*$/m.test(text)) return
    event.preventDefault()
    void readItem(text)
  }

  // ---- What goes with it -------------------------------------------------------

  const searchOptions = $derived(saved.filter((one) => !draft.searches.some((s) => s.name === one.name)).map((one) => ({ id: one.id, text: one.name })))
  async function addSearch(id: string) {
    if (!id || draft.searches.length >= LIMITS.searches) return
    try {
      draft.searches = [...draft.searches, await AppService.FarmSearch(id)]
    } catch (e) {
      error = errorText(e)
    }
  }

  // The player's own public profiles and the ones followed: others can follow
  // those, not a profile that is on this computer only.
  const filters = $derived(profiles.flatMap((p) => {
    const id = p.publicId || p.follow?.id
    return id ? [{ id, text: p.name }] : []
  }))

  const usable = $derived(sessions.filter((ss) => (ss.total.read ?? 0) > 0))
  const sessionOptions = $derived([
    { id: '', text: t('fs.noSession') },
    // A farm being changed keeps the session it was shared with.
    ...(draft.proof && !usable.some((ss) => ss.id === draft.session) ? [{ id: 'kept', text: t('fs.keptSession') }] : []),
    ...usable.map((ss) => ({ id: String(ss.id), text: `${sessionLabel(ss)} · ${t('loot.maps', ss.total.maps)}` })),
  ])
  const sessionValue = $derived(!draft.proof ? '' : usable.some((ss) => ss.id === draft.session) ? String(draft.session) : 'kept')
  async function pickSession(id: number) {
    error = ''
    try {
      draft.proof = await AppService.FarmProof(id)
      draft.session = id
      draft.league = league
    } catch (e) {
      draft.proof = null
      draft.session = 0
      error = errorText(e)
    }
  }
  function chooseSession(value: string) {
    if (value === 'kept') return
    if (value) void pickSession(Number(value))
    else {
      draft.proof = null
      draft.session = 0
    }
  }

  async function share() {
    busy = true
    error = ''
    try {
      const listing = await AppService.ShareFarm(
        draft.id,
        { name: cleanText(draft.name), description: cleanText(draft.description), tags: draft.tags },
        {
          format: 1,
          game: '',
          league: draft.league || league,
          tablets: $state.snapshot(draft.items.filter((one) => !isWaystone(one.base))),
          waystones: $state.snapshot(draft.items.filter((one) => isWaystone(one.base))),
          searches: $state.snapshot(draft.searches),
          filter: draft.filter || undefined,
          proof: $state.snapshot(draft.proof),
        },
      )
      onshared(listing.id)
    } catch (e) {
      error = errorText(e)
    }
    busy = false
  }
</script>

<svelte:window onpaste={paste} />

<div class="top">
  <button type="button" class="link" onclick={oncancel}>‹ {t('fs.back')}</button>
  <h2>{draft.id ? t('fs.editTitle') : t('fs.newTitle')}</h2>
</div>

<section>
  <label class="field">
    <span>{t('fs.name')}</span>
    <input bind:value={draft.name} maxlength={LIMITS.name} placeholder={t('fs.namePlaceholder')} spellcheck="false" />
  </label>
  <div class="field">
    <span>{t('fs.tags', LIMITS.tags)}</span>
    <div class="chips">
      {#each tags as tag (tag)}
        <button type="button" class="chip" class:on={draft.tags.includes(tag)} aria-pressed={draft.tags.includes(tag)}
          disabled={!draft.tags.includes(tag) && draft.tags.length >= LIMITS.tags} onclick={() => toggleTag(tag)}>{t('fs.tag.' + tag)}</button>
      {/each}
    </div>
  </div>
  <label class="field">
    <span>{t('fs.description')} <small class="num" class:over={left < 0}>{left}</small></span>
    <textarea bind:value={draft.description} rows="7" placeholder={t('fs.descriptionPlaceholder')} spellcheck="false"></textarea>
  </label>
</section>

<section>
  <h3>{t('fs.items')} <small>{t('fs.optional')}</small></h3>
  <p class="hint">{t('fs.itemsHint')}</p>
  {#each draft.items as item, index (index)}
    <div class="item">
      <div class="item-head" lang="en">
        <strong>{item.name || item.base}</strong>
        {#if item.name}<span class="muted">{item.base}</span>{/if}
        <span class="grow"></span>
        <button type="button" class="x" title={t('fs.removeItem')} aria-label={t('fs.removeItem')} onclick={() => (draft.items = draft.items.filter((_, i) => i !== index))}>✕</button>
      </div>
      {#each item.mods ?? [] as mod, at (mod.stat)}
        {@const offer = affixFor(item.base, mod.stat)}
        <div class="mod" lang="en">
          <span class="mod-text">{offer.text}</span>
          {#if offer.low || offer.high || isTotal(mod.stat) || rollOf(mod)}
            <input class="num" inputmode="decimal" value={rollOf(mod)} placeholder={range(offer.low, offer.high)} aria-label={t('fs.minRoll')} title={t('fs.minRoll')}
              onchange={(e) => item.mods && (item.mods[at] = withRoll(mod.stat, e.currentTarget.value, offer.reduced))} />
          {/if}
          <button type="button" class="x" title={t('fs.removeMod')} aria-label={t('fs.removeMod')} onclick={() => (item.mods = (item.mods ?? []).filter((_, i) => i !== at))}>✕</button>
        </div>
      {/each}
      {#if !item.name && (item.mods?.length ?? 0) < LIMITS.mods}
        <div class="pick" lang="en"><SearchSelect roomy options={offers(index)} value="" placeholder={t('fs.addMod')} label={t('fs.addMod')} onchange={(stat) => addMod(index, stat)} /></div>
      {/if}
    </div>
  {/each}
  {#if kinds.length || !game.length}
    <div class="add">
      <div class="pick" lang="en"><SearchSelect roomy options={kinds} value="" placeholder={t('fs.addItem')} label={t('fs.addItem')} onchange={addItem} /></div>
      <button type="button" onclick={() => readItem('')}>{t('fs.addCopied')}</button>
    </div>
  {/if}
  {#if itemError}<p class="bad" role="alert">{itemError}</p>{/if}
</section>

<section>
  <h3>{t('fs.proof')} <small>{t('fs.optional')}</small></h3>
  <p class="hint">{t('fs.proofHint')}</p>
  {#if usable.length || draft.proof}
    <SearchSelect roomy options={sessionOptions} value={sessionValue} label={t('fs.proof')} onchange={chooseSession} />
  {:else}
    <p class="muted">{t('fs.noSessions')}</p>
  {/if}
  {#if draft.proof}<FarmProof proof={draft.proof} league={draft.league} />{/if}
</section>

<section>
  <h3>{t('fs.searches')} <small>{t('fs.optional')}</small></h3>
  <p class="hint">{t('fs.searchesHint')}</p>
  {#each draft.searches as one, index (index)}
    <div class="mod">
      <span class="mod-text">{one.name}</span>
      <button type="button" class="x" title={t('fs.removeSearch')} aria-label={t('fs.removeSearch')} onclick={() => (draft.searches = draft.searches.filter((_, i) => i !== index))}>✕</button>
    </div>
  {/each}
  {#if searchOptions.length && draft.searches.length < LIMITS.searches}
    <SearchSelect roomy options={searchOptions} value="" placeholder={t('fs.addSearch')} label={t('fs.addSearch')} onchange={addSearch} />
  {:else if !saved.length}
    <p class="muted">{t('fs.noSearches')}</p>
  {/if}
</section>

{#if filters.length || draft.filter}
  <section>
    <h3>{t('fs.filter')} <small>{t('fs.optional')}</small></h3>
    <p class="hint">{t('fs.filterHint')}</p>
    <SearchSelect roomy options={[{ id: '', text: t('fs.noFilter') }, ...filters]} value={draft.filter} label={t('fs.filter')} onchange={(id) => (draft.filter = id)} />
  </section>
{/if}

<div class="send">
  {#if account === ''}
    <p class="muted">{t('fs.needAccount')}</p>
    <button type="button" class="primary" onclick={() => AppService.ShowSettings('account')}>{t('tracker.connect')}</button>
  {:else}
    <p class="muted">{reason ? t(reason) : t('fs.shareNote', (account ?? '').split('#')[0])}</p>
    <button type="button" class="primary" disabled={busy || !account || !!reason} onclick={share}>{draft.id ? t('fs.update') : t('fs.share')}</button>
  {/if}
</div>
{#if error}<p class="bad" role="alert">{error}</p>{/if}

<style>
  .top,
  .add,
  .item-head,
  .mod,
  .send {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  h2 {
    margin: 0;
    font-family: var(--serif);
    font-size: 16px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  section {
    display: flex;
    flex-direction: column;
    gap: 9px;
    padding: 14px 16px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  h3 {
    margin: 0;
    font-family: var(--serif);
    font-size: 13.5px;
    font-weight: 600;
    color: var(--gold);
  }
  small {
    font-family: var(--sans, inherit);
    font-size: 11.5px;
    font-weight: 400;
    color: var(--muted);
  }
  small.over {
    color: var(--warn);
  }
  .hint,
  .muted {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--muted);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .field > span {
    display: flex;
    justify-content: space-between;
    font-size: 12.5px;
    color: var(--text-2);
  }
  input,
  textarea {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
    color: var(--text);
    padding: 8px 10px;
    font: inherit;
    font-size: 13px;
  }
  textarea {
    line-height: 1.55;
    resize: vertical;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  button {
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
  button:disabled {
    opacity: 0.5;
  }
  button.link {
    border-color: transparent;
    background: transparent;
    color: var(--text-2);
  }
  button.primary {
    flex: none;
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  .chip {
    padding: 4px 11px;
    border-radius: 999px;
    font-size: 12px;
    color: var(--text-2);
  }
  .chip.on {
    border-color: var(--gold-dim);
    background: var(--surface-3);
    color: var(--gold-bright);
  }
  .item {
    display: flex;
    flex-direction: column;
    gap: 7px;
    padding: 10px 12px 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
  }
  .item-head strong {
    font-family: var(--serif);
    font-size: 14px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .grow {
    flex: 1;
  }
  .mod-text {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    line-height: 1.4;
    overflow-wrap: anywhere;
    color: var(--text-2);
  }
  .mod input {
    flex: none;
    width: 86px;
    padding: 5px 8px;
    text-align: right;
  }
  .x {
    flex: none;
    padding: 3px 8px;
    border-color: transparent;
    background: transparent;
    color: var(--muted);
  }
  .pick {
    flex: 1;
    min-width: 0;
  }
  .add > button {
    flex: none;
  }
  .send {
    justify-content: space-between;
  }
  .bad {
    margin: 0;
    font-size: 12.5px;
    color: var(--warn);
  }
</style>
