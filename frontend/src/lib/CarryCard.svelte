<script lang="ts">
  // One carrier: who, how well liked, and what for how much. The look is the
  // carrier's own as far as the vouches have opened it.
  import type { Listing } from '../../bindings/poe2filter/internal/publiccarry/models'
  import { t } from './i18n.svelte'
  import { VOUCH, averageText, levelOf, priceText, servicesFirst } from './carryBoard'

  let { card, names, levels, wanted = [], preview = false, note = '', busy = false, reasons = [], onwhisper, onstars, onreport }: {
    card: Listing
    names: Record<string, string> // the services known here, by id
    levels: number[]
    wanted?: string[] // the services looked for
    preview?: boolean // shown in the form: nothing to press
    note?: string // how the last thing pressed went
    busy?: boolean
    reasons?: string[]
    onwhisper?: (service: string) => void
    onstars?: (stars: number) => void
    onreport?: (reason: string) => void
  } = $props()

  const SHOWN = 4
  let all = $state(false)
  let over = $state(0) // the star under the cursor
  let reporting = $state(false)

  // A service of a newer list has no name here and is left out.
  const services = $derived(servicesFirst((card.services ?? []).filter((s) => names[s.id]), wanted))
  const level = $derived(levelOf(card.vouches, levels).level)
  const style = $derived(card.style ?? {})
  const lit = $derived(over || card.my_stars || 0)
</script>

<article class="frame-{style.frame ?? 'none'}" class:away={!card.online && !preview}>
  <header>
    <div class="who">
      <strong class="name color-{style.color ?? 'none'}">{card.character}</strong>
      {#if style.title}<span class="title">{t('cb.title.' + style.title)}</span>{/if}
      <span class="account">{card.author.split('#')[0]}</span>
    </div>
    <div class="fame">
      {#if card.ratings}
        <span class="stars" title={t('cb.ratings', card.ratings)}>★ <b class="num">{averageText(card)}</b> <span class="num">({card.ratings})</span></span>
      {:else}
        <span class="new">{t('cb.new')}</span>
      {/if}
      <span class="level" title={t('cb.vouches', card.vouches)}>{#if level}{'◆'.repeat(level)}&nbsp;{/if}{t('cb.vouches', card.vouches)}</span>
    </div>
  </header>
  {#if style.note}<p class="note">{style.note}</p>{/if}
  <ul>
    {#each all || preview ? services : services.slice(0, SHOWN) as s (s.id)}
      <li class:wanted={wanted.includes(s.id)}>
        <span class="service">{names[s.id]}</span>
        <span class="price num" class:free={s.currency === VOUCH}>{s.currency === VOUCH ? t('cb.forVouch') : priceText(s)}</span>
        {#if !preview && !card.own}
          <button type="button" class="whisper" disabled={busy} title={card.online ? '' : t('cb.away')} onclick={() => onwhisper?.(s.id)}>Direct Whisper</button>
        {/if}
      </li>
    {/each}
  </ul>
  {#if !all && !preview && services.length > SHOWN}<button type="button" class="link" onclick={() => (all = true)}>{t('cb.moreServices', services.length - SHOWN)}</button>{/if}
  {#if note}<p class="said" role="status">{note}</p>{/if}
  {#if card.contacted && !card.own && !preview}
    <div class="rate" role="group" aria-label={t('cb.rate')}>
      <span>{card.my_stars ? t('cb.rated') : t('cb.rate')}</span>
      <span class="pick" onpointerleave={() => (over = 0)} role="presentation">
        {#each [1, 2, 3, 4, 5] as n (n)}
          <button type="button" class:lit={n <= lit} disabled={busy} aria-label={t('cb.giveStars', n)} aria-pressed={card.my_stars === n}
            onpointerenter={() => (over = n)} onclick={() => onstars?.(n)}>{n <= lit ? '★' : '☆'}</button>
        {/each}
      </span>
    </div>
  {/if}
  {#if !preview}
    <footer>
      <span class="state" class:on={card.online}>{card.own ? t('cb.yours') : card.online ? t('cb.online') : t('cb.away')}</span>
      {#if !card.own}
        {#if reporting}
          {#each reasons as r (r)}<button type="button" class="link" disabled={busy} onclick={() => { reporting = false; onreport?.(r) }}>{t('pub.reason.' + r)}</button>{/each}
        {:else}
          <button type="button" class="link" onclick={() => (reporting = true)}>{t('pub.report')}</button>
        {/if}
      {/if}
    </footer>
  {/if}
</article>

<style>
  article {
    display: flex;
    flex-direction: column;
    gap: 9px;
    min-width: 0;
    padding: 13px 14px 10px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .away {
    opacity: 0.72;
  }
  header {
    display: flex;
    justify-content: space-between;
    gap: 12px;
  }
  .who,
  .fame {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .fame {
    flex: none;
    align-items: flex-end;
    font-size: 12px;
    color: var(--muted);
  }
  .name {
    font-family: var(--serif);
    font-size: 15.5px;
    font-weight: 600;
    overflow-wrap: anywhere;
    color: var(--text);
  }
  .title {
    font-size: 11.5px;
    letter-spacing: 0.04em;
    color: var(--gold);
  }
  .account {
    font-size: 12px;
    color: var(--muted);
  }
  .stars {
    font-size: 13.5px;
    color: var(--gold-bright);
  }
  .stars span {
    font-size: 12px;
    color: var(--muted);
  }
  .new {
    font-size: 12.5px;
    color: var(--text-2);
  }
  .note {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.45;
    overflow-wrap: anywhere;
    color: var(--text-2);
  }
  ul {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
    border-top: 1px solid var(--line);
    font-size: 12.5px;
  }
  .service {
    flex: 1;
    min-width: 0;
    color: var(--text-2);
  }
  .wanted .service {
    color: var(--gold-bright);
  }
  .price {
    flex: none;
    font-size: 13.5px;
    color: var(--gold-bright);
  }
  .price.free {
    font-size: 12px;
    color: var(--ok);
  }
  button {
    padding: 5px 10px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    font-size: 12px;
  }
  button:hover:not(:disabled) {
    background: var(--surface-3);
  }
  button:disabled {
    opacity: 0.55;
  }
  .whisper {
    flex: none;
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  button.link {
    align-self: flex-start;
    padding: 2px 4px;
    border-color: transparent;
    background: transparent;
    color: var(--muted);
    font-size: 11.5px;
  }
  button.link:hover {
    color: var(--text);
  }
  .said {
    margin: 0;
    font-size: 12px;
    color: var(--ok);
  }
  .rate {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 6px 9px;
    border-radius: var(--radius-sm);
    background: var(--sunk);
    font-size: 12.5px;
    color: var(--text-2);
  }
  .pick button {
    padding: 0 3px;
    border: 0;
    background: transparent;
    color: var(--muted);
    font-size: 19px;
    line-height: 1;
  }
  .pick button.lit {
    color: var(--gold-bright);
  }
  footer {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: auto;
    font-size: 11.5px;
  }
  .state {
    flex: 1;
    color: var(--muted);
  }
  .state::before {
    content: '';
    display: inline-block;
    width: 7px;
    height: 7px;
    margin-right: 6px;
    border-radius: 50%;
    background: var(--line-strong);
  }
  .state.on::before {
    background: var(--ok);
  }
  .state.on {
    color: var(--text-2);
  }

  /* Opened by vouches: the name's colour, and the frame. */
  .color-gold { color: #e8c66a; }
  .color-crimson { color: #e0665c; }
  .color-azure { color: #6fb3ea; }
  .color-emerald { color: #63c08a; }
  .color-violet { color: #b48ae8; }
  .color-silver { color: #cfd6de; }
  .frame-bronze { border-color: #8a6238; box-shadow: inset 0 0 0 2px var(--surface), inset 0 0 0 3px #5e4326; }
  .frame-runes { border-color: #3f7f86; box-shadow: inset 0 0 18px rgb(63 127 134 / 28%); }
  .frame-ember { border-color: #a3462c; box-shadow: inset 0 -26px 30px -22px rgb(214 92 48 / 55%); }
  .frame-frost { border-color: #6d9fc4; box-shadow: inset 0 26px 30px -22px rgb(130 190 230 / 45%); }
  .frame-royal { border-color: #b8923f; box-shadow: inset 0 0 0 2px var(--surface), inset 0 0 0 3px #b8923f, 0 0 14px rgb(184 146 63 / 25%); }
</style>
