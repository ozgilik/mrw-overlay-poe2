<script lang="ts">
  // Labels laid over the game: prices in a frame beside Expedition's
  // Runeshape Combinations panel, tiers beside the Well of Souls' options,
  // prices on a stash tab's slots. The window covers the game's client area
  // and lets clicks through; positions come in the game's physical pixels.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { ExpeditionPrice, ExpeditionView, StashLabel, WellLabel } from '../bindings/poe2filter/internal/app/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { money } from './lib/format'
  import { boardLayout, type Board } from './lib/labelBoard'
  import RitualBoard from './lib/RitualBoard.svelte'

  let view = $state<ExpeditionView | null>(null)
  let dpr = $state(window.devicePixelRatio || 1)
  // Reads up to this one were hidden. Their labels are dropped before the
  // window goes, and must not come back: a hidden window keeps its last frame
  // and would flash them under the next read.
  let cleared = -1

  function accept(next: ExpeditionView) {
    if (next.seq <= cleared || (view && next.seq < view.seq)) return
    view = next
    dpr = window.devicePixelRatio || 1
  }

  function clear(seq: number) {
    cleared = Math.max(cleared, seq)
    if (view && view.seq <= cleared) view = null
  }

  onMount(() => {
    // Only this window is see-through and lets clicks through; the styles
    // are set here, not in global CSS, which every window's page shares.
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.pointerEvents = 'none'
    }
    AppService.GetExpeditionView().then(accept).catch(() => {})
    const off = Events.On('expedition-view', (event) => accept(event.data as ExpeditionView))
    const offClear = Events.On('expedition-clear', (event) => clear(Number(event.data)))
    const offLang = followAppLanguage()
    return () => {
      off()
      offClear()
      offLang()
    }
  })

  // What a reward is worth; with its count unread, the price of one.
  function amount(row: ExpeditionPrice) {
    if (!row.valueEx || !view) return row.pending ? '…' : '?'
    const value = money(row.valueEx, view.divineEx)
    return row.countKnown ? value : t('expedition.each', value)
  }
  // The label also names what was read (the matched item, or the raw text
  // when none matched), so a misread shows and players can report it.
  function named(row: ExpeditionPrice) { return row.display || row.name || row.text }
  function counted(row: ExpeditionPrice) { return row.name && row.countKnown && row.count > 1 ? `${row.count}×` : '' }

  // The game's client area: the label window covers it, so before a read
  // says its size the window's own stands in.
  const gameW = $derived(view?.gameW || window.innerWidth * dpr)
  const gameH = $derived(view?.gameH || window.innerHeight * dpr)

  // The rewards' labels: a column right of the panel, each level with its
  // reward's text. The panel's own frame ends 0.044 of the game's height past
  // where the rewards' text ends (95 px at 2160, in both of the panel's
  // layouts), so 0.047 puts the labels clear of it.
  const runes = $derived(view?.rows ?? [])
  const runeBoard = $derived(boardLayout({
    centres: runes.map((r) => r.y + r.h / 2),
    panelRight: view?.panelRight ?? 0, gameW, gameH, dpr, gap: 0.047,
  }))
  // The reward worth the most, marked when there is a choice to make.
  const best = $derived.by(() => {
    let top = -1
    runes.forEach((r, i) => { if (r.valueEx > 0 && (top < 0 || r.valueEx > runes[top].valueEx)) top = i })
    return runes.filter((r) => r.valueEx > 0).length > 1 ? top : -1
  })

  // A stash slot's label: what one of the item is worth, and beside it the
  // stack's worth when the stack was read for sure.
  function worth(ex: number) {
    return ex < 0.05 ? '<0.1 ex' : money(ex, view?.divineEx ?? 0)
  }
  function each(slot: StashLabel) { return slot.known && slot.eachEx > 0 ? worth(slot.eachEx) : '?' }
  function stack(slot: StashLabel) {
    return slot.known && slot.eachEx > 0 && slot.countSure && slot.count > 1 ? worth(slot.totalEx) : ''
  }

  const messages: Record<string, string> = {
    notFound: 'expedition.notFound',
    stashLoading: 'expedition.stashLoading',
    wellReveal: 'expedition.wellReveal',
    wellEmpty: 'expedition.wellEmpty',
  }

  // A Well of Souls option's tier as the craft window numbers it ("T3", a
  // span when the item's kind is not known, "T2–T6", or the Abyss lord of a
  // lord modifier), and beside it the tier's range ("41–53"; none for a fixed
  // value).
  function tier(o: WellLabel) {
    if (!o.found || !o.tierHi) return '?'
    if (o.lord) return o.lord
    return o.tierLo === o.tierHi ? `T${o.tierLo}` : `T${o.tierLo}–T${o.tierHi}`
  }
  function range(o: WellLabel) {
    if (!o.found) return ''
    if (!o.tierHi) return t('expedition.wellNoTier')
    return o.max && o.max !== o.min ? `${o.min}–${o.max}` : ''
  }
  // Colour by how good the tier is: the best, the top third of the group's
  // tiers, the rest (ofLo is the number of the group's lowest tier).
  function grade(o: WellLabel) {
    if (o.lord) return 'lord'
    if (!o.tierHi) return 'unknown'
    if (o.tierHi === 1) return 'best'
    return o.tierHi <= Math.ceil(o.ofLo / 3) ? 'good' : 'low'
  }

  // The tiers' labels, just right of the options' panel.
  const well = $derived(view?.well ?? [])
  const wellBoard = $derived(boardLayout({
    centres: well.map((o) => o.y + o.h / 2),
    panelRight: view?.panelRight ?? 0, gameW, gameH, dpr, gap: 0.006,
  }))
  const rowsOf = (board: Board) => board.heights.map((h) => `${h}px`).join(' ')
  const bottomOf = (board: Board) => board.top + board.heights.reduce((sum, h) => sum + h, 0)
</script>

{#if view}
  {#if runeBoard}
    <div
      class="board"
      style:left="{runeBoard.left}px"
      style:top="{runeBoard.top}px"
      style:font-size="{runeBoard.font}px"
      style:grid-template-rows={rowsOf(runeBoard)}
    >
      {#each runes as row, i}
        <div class="row" class:below={row.below} class:unknown={!row.valueEx} class:best={i === best}>
          <span class="worth">
            <span
              class="chip"
              class:styled={!!(row.bg || row.border)}
              style:background={row.bg || undefined}
              style:color={row.color || undefined}
              style:border-color={row.border || undefined}
            >{amount(row)}</span>
          </span>
          <span class="what">{#if counted(row)}<span class="count">{counted(row)}</span>{/if}{named(row)}</span>
        </div>
      {/each}
    </div>
  {/if}
  {#if wellBoard}
    <div
      class="board"
      style:left="{wellBoard.left}px"
      style:top="{wellBoard.top}px"
      style:font-size="{wellBoard.font}px"
      style:grid-template-rows={rowsOf(wellBoard)}
    >
      {#each well as option}
        <div class="row g-{grade(option)}">
          <span class="worth"><span class="chip tier">{tier(option)}</span></span>
          <span class="what">{range(option)}</span>
        </div>
      {/each}
    </div>
    {#if view.wellSpan}
      <div
        class="note hint"
        style:left="{wellBoard.left}px"
        style:top="{bottomOf(wellBoard) + wellBoard.font * 0.5}px"
        style:font-size="{Math.max(12, wellBoard.font * 0.72)}px"
      >{t('expedition.wellSpan')}</div>
    {/if}
  {/if}
  <!-- A stash slot: the price of one along its bottom, where the game writes
       nothing but a tier in the right corner; the stack's worth top right,
       across from the stack's count. -->
  {#each view.stash ?? [] as slot}
    <div
      class="slot"
      class:below={slot.below}
      style:left="{slot.x / dpr}px"
      style:top="{slot.y / dpr}px"
      style:width="{slot.w / dpr}px"
      style:height="{slot.h / dpr}px"
      style:font-size="{Math.max(9, (slot.h / dpr) * 0.2)}px"
    >
      {#if stack(slot)}<span class="sum">{stack(slot)}</span>{/if}
      <span
        class="each"
        class:unknown={each(slot) === '?'}
        style:background={slot.bg || undefined}
        style:color={slot.color || undefined}
        style:border-color={slot.border || undefined}
      >{each(slot)}</span>
    </div>
  {/each}
  {#if view.ritual}
    <RitualBoard ritual={view.ritual} divineEx={view.divineEx} />
  {/if}
  {#if view.message}
    <div class="note message">{t(messages[view.message] ?? 'expedition.error')}</div>
  {/if}
{/if}

<style>
  /* A label is a plate dark enough to read over anything the game draws
     behind it, with a gold line around and a dark one outside. */
  .row, .note {
    border: 1px solid color-mix(in srgb, var(--ui-gold-dim, #6a6047) 90%, transparent);
    border-radius: 4px;
    background: color-mix(in srgb, var(--ui-sunk, #0a0c0e) 92%, transparent);
    box-shadow:
      0 0 0 1px rgba(0, 0, 0, 0.75),
      inset 0 0 0 1px color-mix(in srgb, var(--ui-gold-bright, #e2d4ae) 7%, transparent),
      0 3px 12px rgba(0, 0, 0, 0.55);
    color: var(--ui-text, #dcdcd8);
    font-weight: 600;
    line-height: 1.35;
  }
  .note { position: fixed; }
  /* The column: a row for each row of the game's panel, as tall as the way
     to the next one. */
  .board {
    position: fixed;
    display: grid;
    grid-template-columns: auto auto;
    white-space: nowrap;
  }
  /* A plate stands in the middle of its row, as slim as a line of text needs.
     It spans both columns and shares them with the others: every plate is as
     wide as the widest, every worth ends at one line and every name starts at
     one. */
  .row {
    position: relative;
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: stretch;
    align-self: center;
    box-sizing: border-box;
    height: 2.4em;
    max-height: 100%;
    overflow: hidden;
  }
  .worth, .what { display: flex; align-items: center; min-width: 0; }
  .worth {
    justify-content: flex-end;
    padding: 0 0.6em 0 0.75em;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    color: var(--ui-gold-bright, #e2d4ae);
  }
  .what {
    padding: 0 0.9em 0 0.65em;
    border-left: 1px solid color-mix(in srgb, var(--ui-line-strong, #4a525b) 45%, transparent);
  }
  .what:empty { padding: 0; border-left: 0; }
  .count { margin-right: 0.4em; color: var(--ui-gold, #c2ae7e); }
  /* The worth in the loot filter's colours for an item of that worth. */
  .chip.styled {
    padding: 0.05em 0.5em;
    border: 1px solid transparent;
    border-radius: 3px;
  }
  /* Under the filter's threshold: quieter, and still plain to read. */
  .row.below .worth, .row.below .what, .row.unknown .worth { color: var(--ui-text-2, #a9afb6); }
  .row.below .count { color: inherit; }
  .row.best { background: linear-gradient(90deg, color-mix(in srgb, var(--ui-gold, #c2ae7e) 20%, transparent), transparent 85%); }
  .row.best::before {
    content: '';
    position: absolute;
    inset: 0 auto 0 0;
    width: 3px;
    background: var(--ui-gold-bright, #e2d4ae);
  }
  .row.best .worth, .row.best .what { color: var(--ui-gold-bright, #e2d4ae); }

  .tier { font-weight: 700; }
  .row.g-best { background: linear-gradient(90deg, rgba(242, 212, 107, 0.2), transparent 85%); }
  .row.g-best .tier { color: #f2d46b; }
  .row.g-good .tier { color: #cfe7a8; }
  .row.g-lord .tier { color: #9fe07a; }
  .row.g-low .tier, .row.g-low .what, .row.g-unknown .tier, .row.g-unknown .what { color: var(--ui-text-2, #a9afb6); }
  .row.g-best::before, .row.g-lord::before {
    content: '';
    position: absolute;
    inset: 0 auto 0 0;
    width: 3px;
    background: #f2d46b;
  }
  .row.g-lord::before { background: #4f8a35; }

  .note { padding: 0.35em 0.8em; }
  .hint {
    max-width: 24em;
    font-weight: 500;
    color: var(--ui-text-2, #a9afb6);
  }
  .message {
    left: 2vw;
    top: 12vh;
    font-size: 15px;
    color: var(--ui-gold-bright, #e2d4ae);
  }

  .slot {
    position: fixed;
    font-weight: 700;
    line-height: 1.15;
    white-space: nowrap;
  }
  .slot.below { opacity: 0.5; }
  .slot span {
    position: absolute;
    padding: 0 0.3em;
    border: 1px solid color-mix(in srgb, var(--ui-line-strong, #555042) 80%, transparent);
    border-radius: 2px;
    background: color-mix(in srgb, var(--ui-sunk, #111310) 90%, transparent);
    color: var(--ui-gold-bright, #e2d6b8);
  }
  .slot .each { left: 0; bottom: 0; }
  .slot .sum {
    right: 0;
    top: 0;
    font-size: 0.85em;
    font-weight: 600;
    color: var(--ui-muted, #b5ad98);
  }
  .slot .unknown { color: var(--ui-muted, #9a9484); }
</style>
