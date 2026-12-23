<script lang="ts">
  // The build's equipment laid out as in the game's inventory. An item's card
  // opens beside its slot under the pointer, or with the keyboard on it.
  import type { GearSlot } from '../../bindings/poe2filter/internal/pob/models'
  import { t } from './i18n.svelte'
  import { fmtNum } from './buildFormat'
  import { artOf, BODY, cardPlace, lineClass, lineGroups, rarityOf, requires, shortName, slotAt, smallSlots, weaponSets } from './buildGear'

  let {
    gear,
    pictures = {},
  }: {
    gear: GearSlot[]
    // The items' own pictures by slot, on the game's image server; a slot
    // without one shows the drawing of its kind.
    pictures?: Record<string, string | undefined>
  } = $props()

  const weapons = $derived(weaponSets(gear))
  const small = $derived(smallSlots(gear))
  // The set looked at: the one in hand until the other is picked.
  let picked = $state(0)
  const set = $derived(weapons.sets.includes(picked) ? picked : weapons.inHand)

  let open = $state<{ slot: GearSlot; at: DOMRect } | null>(null)
  let size = $state({ width: 0, height: 0 })
  const show = (slot: GearSlot | undefined, el: EventTarget | null) => {
    open = slot?.item && el instanceof Element ? { slot, at: el.getBoundingClientRect() } : null
  }
  const hide = () => (open = null)
  // Another build, or an item put into this one: the card's slot is gone.
  $effect(() => {
    void gear
    open = null
  })
  const place = $derived(open ? cardPlace(open.at, size, { width: window.innerWidth, height: window.innerHeight }) : { x: 0, y: 0 })
  const label = (g: GearSlot | undefined, key: string) => `${g?.slot ?? key}: ${g?.item ? g.item.name : t('build.empty')}`
</script>

{#snippet slotView(g: GearSlot | undefined, key: string, art: string, kind: string, area = '')}
  {@const url = g?.item ? pictures[g.key ?? ''] : ''}
  <button type="button" class="slot {kind} {g?.item ? rarityOf(g.item.rarity) : 'none'}" class:idle={g?.inactive} style:grid-area={area || undefined}
    aria-label={label(g, key)} onpointerenter={(e) => show(g, e.currentTarget)} onpointerleave={hide} onfocus={(e) => show(g, e.currentTarget)} onblur={hide}>
    <span class="art" style="--art: url('/gear/{artOf(g?.item ?? undefined, art)}.webp')"></span>
    {#if url}
      <!-- Laid over the drawing, which goes once this has loaded. -->
      {#key url}<img src={url} alt="" draggable="false" referrerpolicy="no-referrer" onload={(e) => e.currentTarget.classList.add('in')} />{/key}
    {/if}
    {#if g?.item && kind === 'big'}<span class="name" lang="en">{shortName(g.item)}</span>{/if}
  </button>
{/snippet}

<svelte:window onscrollcapture={hide} />

<div class="gear">
  <div class="body-slots">
    {#each BODY as b (b.key)}
      {@render slotView(slotAt(gear, b.key, set), b.key, b.art, b.key === 'Amulet' || b.key.startsWith('Ring') ? 'jewellery' : 'big', b.area)}
    {/each}
    {#if weapons.sets.length > 1}
      <div class="sets" role="group" aria-label={t('build.weaponSets')}>
        {#each weapons.sets as n (n)}
          <button type="button" class:on={n === set} aria-pressed={n === set} title={n === weapons.inHand ? t('build.setInHand', n) : t('build.setOther', n)} onclick={() => (picked = n)}>
            {['', 'I', 'II', 'III'][n] ?? n}{#if n === weapons.inHand}<i></i>{/if}
          </button>
        {/each}
      </div>
    {/if}
  </div>
  {#if small.flasks.length || small.charms.length}
    <div class="row">
      {#each small.flasks as g (g.key)}{@render slotView(g, g.slot, 'lifeflask', 'small')}{/each}
      {#if small.flasks.length && small.charms.length}<span class="gap"></span>{/if}
      {#each small.charms as g (g.key)}{@render slotView(g, g.slot, 'charm', 'small')}{/each}
    </div>
  {/if}
  {#if small.jewels.length}
    <div class="row">
      {#each small.jewels as g (g.key)}{@render slotView(g, g.slot, 'jewel', 'socket')}{/each}
    </div>
  {/if}
</div>

{#if open?.slot.item}
  {@const it = open.slot.item}
  {@const groups = lineGroups(it)}
  {@const needs = requires(it)}
  <div class="card {rarityOf(it.rarity)}" role="tooltip" lang="en" style:left="{place.x}px" style:top="{place.y}px" bind:offsetWidth={size.width} bind:offsetHeight={size.height}>
    <header>
      <strong>{shortName(it)}</strong>
      {#if it.title && it.base}<span>{it.base}</span>{/if}
    </header>
    {#if it.quality || it.props?.length}
      <dl>
        {#if it.quality}<div><dt>Quality</dt><dd class="up">+{it.quality}%</dd></div>{/if}
        {#each it.props ?? [] as p (p.label)}<div><dt>{p.label}</dt><dd>{fmtNum(p.value, p.fmt)}</dd></div>{/each}
      </dl>
    {/if}
    {#if needs}<p class="needs">Requires {needs}</p>{/if}
    {#each groups as g (g.kind)}
      <ul>
        {#each g.lines as l, i (i)}<li class={lineClass(l)} class:off={l.unsupported}>{l.text}</li>{/each}
      </ul>
    {/each}
    {#if it.corrupted}<p class="corrupted">Corrupted</p>{/if}
    {#if (it.lines ?? []).some((l) => l.unsupported)}<p class="note" lang="">{t('build.notCounted')}</p>{/if}
  </div>
{/if}

<style>
  .normal {
    --rarity: #c9c5bb;
  }
  .magic {
    --rarity: #8f94ff;
  }
  .rare {
    --rarity: #ebe27a;
  }
  .unique {
    --rarity: #d68d45;
  }
  .relic {
    --rarity: #82ad6a;
  }
  .none {
    --rarity: var(--muted);
  }
  .body-slots {
    display: grid;
    grid-template-columns: 1.25fr 0.72fr 1.25fr 0.72fr 1.25fr;
    grid-template-rows: 84px 62px 62px 72px;
    grid-template-areas:
      'w1 set helm amu w2'
      'w1 r1 body r2 w2'
      'w1 . body . w2'
      'glov belt belt belt boot';
    gap: 6px;
  }
  .slot {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 3px;
    min-width: 0;
    min-height: 0;
    padding: 6px 5px 5px;
    border: 1px solid color-mix(in srgb, var(--rarity) 45%, var(--line-strong));
    border-radius: var(--radius-sm);
    background:
      radial-gradient(ellipse at 50% 42%, color-mix(in srgb, var(--rarity) 17%, transparent), transparent 72%),
      var(--sunk);
    color: var(--text);
    cursor: default;
    transition:
      border-color 0.12s,
      filter 0.12s;
  }
  .slot:hover,
  .slot:focus-visible {
    border-color: var(--rarity);
    filter: brightness(1.18);
    outline: none;
  }
  .slot.none {
    border-style: dashed;
    border-color: var(--line-strong);
    background: transparent;
    filter: none;
  }
  .slot.idle {
    opacity: 0.55;
  }
  .art {
    flex: 1 1 0;
    min-height: 0;
    width: 100%;
    background: linear-gradient(160deg, color-mix(in srgb, var(--rarity) 82%, #fff), var(--rarity) 45%, color-mix(in srgb, var(--rarity) 62%, #000));
    mask: var(--art) center / contain no-repeat;
  }
  .none .art {
    opacity: 0.2;
  }
  .slot img {
    position: absolute;
    inset: 5px;
    width: calc(100% - 10px);
    height: calc(100% - 10px);
    object-fit: contain;
    opacity: 0;
    filter: drop-shadow(0 2px 5px rgba(0, 0, 0, 0.7));
  }
  .big img {
    height: calc(100% - 26px);
  }
  .slot :global(img.in) {
    opacity: 1;
    transition: opacity 0.25s;
  }
  .slot:has(:global(img.in)) .art {
    opacity: 0;
  }
  .name {
    flex: none;
    max-width: 100%;
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: 11px;
    line-height: 1.2;
    text-align: center;
    color: var(--rarity);
  }
  .jewellery {
    padding: 8px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
    margin-top: 6px;
  }
  .row .gap {
    width: 10px;
  }
  .small {
    width: 44px;
    height: 58px;
    padding: 6px;
  }
  .socket {
    width: 38px;
    height: 38px;
    padding: 8px;
    border-radius: 50%;
  }
  .sets {
    grid-area: set;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 4px;
  }
  .sets button {
    position: relative;
    width: 26px;
    height: 26px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    font-family: var(--serif);
    font-size: 12px;
  }
  .sets button.on {
    border-color: var(--gold-dim);
    background: var(--surface-3);
    color: var(--gold-bright);
  }
  .sets i {
    position: absolute;
    left: 50%;
    bottom: 2px;
    width: 10px;
    height: 2px;
    margin-left: -5px;
    border-radius: 1px;
    background: var(--ok);
  }
  .card {
    position: fixed;
    z-index: 20;
    width: 310px;
    max-width: calc(100vw - 16px);
    padding-bottom: 8px;
    border: 1px solid color-mix(in srgb, var(--rarity) 60%, var(--line-strong));
    border-radius: var(--radius);
    background: var(--surface-solid, #0c0e11);
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.6);
    text-align: center;
    font-size: 12.5px;
    line-height: 1.42;
    pointer-events: none;
  }
  .card header {
    display: grid;
    gap: 1px;
    padding: 8px 12px 7px;
    border-bottom: 1px solid color-mix(in srgb, var(--rarity) 35%, transparent);
    background: linear-gradient(color-mix(in srgb, var(--rarity) 20%, transparent), color-mix(in srgb, var(--rarity) 6%, transparent));
    font-family: var(--serif);
    color: var(--rarity);
  }
  .card header strong {
    font-size: 15px;
  }
  .card header span {
    font-size: 13px;
    opacity: 0.85;
  }
  .card dl,
  .card ul,
  .card p {
    margin: 0;
    padding: 6px 12px 0;
    list-style: none;
  }
  .card dl div {
    display: flex;
    justify-content: center;
    gap: 5px;
  }
  .card dt,
  .needs {
    color: var(--muted);
  }
  .card dt::after {
    content: ':';
  }
  .card dd {
    margin: 0;
    font-weight: 600;
    color: var(--text);
  }
  .card dd.up {
    color: #8f94ff;
  }
  .card ul {
    margin-top: 6px;
    border-top: 1px solid var(--line);
  }
  .card li {
    color: #8f94ff;
  }
  .card li.rune {
    color: #7fc6d8;
  }
  .card li.enchant {
    color: #b8cdf0;
  }
  .card li.implicit {
    color: #7388c2;
  }
  .card li.fractured {
    color: #a29162;
  }
  .card li.desecrated {
    color: #b46fd0;
  }
  .card li.crafted {
    color: #b4b4ff;
  }
  .card li.off {
    opacity: 0.55;
  }
  .card .corrupted {
    color: #d8433b;
  }
  .card .note {
    font-size: 11px;
    color: var(--muted);
  }
</style>
