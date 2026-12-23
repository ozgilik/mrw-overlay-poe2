<script lang="ts">
  // The player's own card: whom to whisper, what for how much, and how it
  // looks as far as the vouches have opened that.
  import { untrack } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { CarryBoard } from '../../bindings/poe2filter/internal/app/models'
  import type { Listing, Style } from '../../bindings/poe2filter/internal/publiccarry/models'
  import { currentLang, t } from './i18n.svelte'
  import ServicePick from './ServicePick.svelte'
  import CarryCard from './CarryCard.svelte'
  import { CURRENCY, LIMITS, VOUCH, amountOf, carryDocument, carryReason, levelOf, offerNames, perkOpen, PERKS, type CarryDraft, type Perk } from './carryBoard'
  import { errorText, hasLink } from './farmShare'

  let { draft = $bindable(), card, account, board, confirmAsk, oncancel, onsaved, onremoved }: {
    draft: CarryDraft
    card: Listing | null
    account: string
    board: CarryBoard
    confirmAsk: (message: string, confirmLabel: string, warn?: boolean) => Promise<boolean>
    oncancel: () => void
    onsaved: (card: Listing) => void
    onremoved: () => void
  } = $props()

  let busy = $state(false)
  let error = $state('')

  const reason = $derived(carryReason(draft) || (hasLink(draft.style.note ?? '') ? 'fs.noLinks' : ''))
  const vouches = $derived(card?.vouches ?? 0)
  const levels = $derived(board.levels ?? [])
  const level = $derived(levelOf(vouches, levels).level)
  const kinds = $derived(board.kinds ?? [])
  const names = $derived(offerNames(kinds, currentLang()))
  let kind = $state(untrack(() => board.kinds?.[0]?.id ?? ''))
  const opensAt = (perk: Perk) => levels[PERKS.indexOf(perk)] ?? 0

  // What the others will see, prices still being typed left at 0.
  const preview = $derived<Listing>({
    id: '', author: account, league: '', character: draft.character.trim() || '…',
    services: draft.services.map((s) => ({ id: s.id, amount: amountOf(s.amount) || 0, currency: s.currency })),
    style: Object.fromEntries(PERKS.filter((p) => perkOpen(p, level) && draft.style[p]).map((p) => [p, draft.style[p]])) as Style,
    ratings: card?.ratings ?? 0, stars: card?.stars ?? 0, vouches, online: true,
  })

  // Pressed again, a service is taken back.
  function toggleService(id: string) {
    if (draft.services.some((s) => s.id === id)) draft.services = draft.services.filter((s) => s.id !== id)
    else if (draft.services.length < LIMITS.services) draft.services = [...draft.services, { id, amount: '', currency: draft.services.at(-1)?.currency ?? 'divine' }]
  }
  // Pressed again, a choice is taken back.
  function choose(perk: Perk, id: string) {
    draft.style = { ...draft.style, [perk]: draft.style[perk] === id ? undefined : id }
  }

  async function save() {
    busy = true
    error = ''
    try {
      onsaved(await AppService.SaveCarry(carryDocument(draft)))
    } catch (e) {
      error = errorText(e)
    }
    busy = false
  }
  async function remove() {
    if (!(await confirmAsk(t('cb.removeConfirm'), t('cb.remove')))) return
    busy = true
    error = ''
    try {
      await AppService.RemoveCarry()
      onremoved()
    } catch (e) {
      error = errorText(e)
    }
    busy = false
  }
</script>

{#snippet lock(perk: Perk)}
  {#if !perkOpen(perk, level)}<small>{t('cb.opensAt', opensAt(perk))}</small>{/if}
{/snippet}

<div class="top">
  <button type="button" class="link" onclick={oncancel}>‹ {t('cb.back')}</button>
  <h2>{t('cb.myCard')}</h2>
</div>

<div class="columns">
  <div class="fields">
    <section>
      <label class="field">
        <span>{t('cb.character')}</span>
        <input bind:value={draft.character} maxlength="30" spellcheck="false" autocomplete="off" />
        <small>{t('cb.characterHint')}</small>
      </label>
    </section>

    <section>
      <h3>{t('cb.services')}</h3>
      <ServicePick {kinds} bind:kind chosen={draft.services.map((s) => s.id)} full={draft.services.length >= LIMITS.services} onpick={toggleService} />
      {#each draft.services as s, i (s.id)}
        <div class="service">
          <span class="name">{names[s.id] ?? s.id}</span>
          {#if s.currency !== VOUCH}<input class="num" inputmode="decimal" bind:value={s.amount} placeholder="3" aria-label={t('cb.price')} />{/if}
          <select bind:value={s.currency} aria-label={t('cb.currency')}>
            {#each board.currencies ?? [] as c (c)}<option value={c}>{c === VOUCH ? t('cb.forVouch') : CURRENCY[c]}</option>{/each}
          </select>
          <button type="button" class="x" title={t('cb.removeService')} aria-label={t('cb.removeService')} onclick={() => (draft.services = draft.services.filter((_, k) => k !== i))}>✕</button>
        </div>
      {/each}
    </section>

    <section>
      <h3>{t('cb.look')}</h3>
      <p class="hint">{t('cb.lookHint', vouches)}</p>
      <div class="field">
        <span>{t('cb.color')} {@render lock('color')}</span>
        <div class="choices">
          {#each board.colors ?? [] as id (id)}
            <button type="button" class="swatch {id}" class:on={draft.style.color === id} disabled={!perkOpen('color', level)} aria-pressed={draft.style.color === id} title={t('cb.color.' + id)} aria-label={t('cb.color.' + id)} onclick={() => choose('color', id)}></button>
          {/each}
        </div>
      </div>
      <label class="field">
        <span>{t('cb.note')} {@render lock('note')}</span>
        <input value={draft.style.note ?? ''} maxlength={LIMITS.note} disabled={!perkOpen('note', level)} placeholder={t('cb.notePlaceholder')} spellcheck="false"
          oninput={(e) => (draft.style = { ...draft.style, note: e.currentTarget.value })} />
      </label>
      {#each [{ perk: 'frame', list: board.frames }, { perk: 'title', list: board.titles }] as const as part (part.perk)}
        <div class="field">
          <span>{t('cb.' + part.perk)} {@render lock(part.perk)}</span>
          <div class="choices">
            {#each part.list ?? [] as id (id)}
              <button type="button" class="chip" class:on={draft.style[part.perk] === id} disabled={!perkOpen(part.perk, level)} aria-pressed={draft.style[part.perk] === id} onclick={() => choose(part.perk, id)}>{t(`cb.${part.perk}.${id}`)}</button>
            {/each}
          </div>
        </div>
      {/each}
    </section>
  </div>

  <aside>
    <h3>{t('cb.preview')}</h3>
    <CarryCard card={preview} {names} {levels} preview />
    <p class="hint">{reason ? t(reason) : t('cb.publicNote', account.split('#')[0])}</p>
    <button type="button" class="primary" disabled={busy || !!reason} onclick={save}>{card ? t('cb.update') : t('cb.publish')}</button>
    {#if card}<button type="button" class="danger" disabled={busy} onclick={remove}>{t('cb.remove')}</button>{/if}
    {#if error}<p class="bad" role="alert">{error}</p>{/if}
  </aside>
</div>

<style>
  .top {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  h2,
  h3 {
    margin: 0;
    font-family: var(--serif);
    font-size: 16px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  h3 {
    font-size: 13.5px;
    color: var(--gold);
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) minmax(250px, 1fr);
    gap: 14px;
    align-items: start;
  }
  @media (max-width: 780px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .fields,
  aside,
  section {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  section {
    padding: 13px 15px 14px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .field > span {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    font-size: 12.5px;
    color: var(--text-2);
  }
  small,
  .hint {
    margin: 0;
    font-size: 12px;
    line-height: 1.45;
    color: var(--muted);
  }
  input,
  select {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
    color: var(--text);
    padding: 7px 10px;
    font: inherit;
    font-size: 13px;
  }
  input:disabled {
    opacity: 0.5;
  }
  .service {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .service .name {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    color: var(--text-2);
  }
  .service input {
    flex: none;
    width: 74px;
    text-align: right;
  }
  .choices {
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
    opacity: 0.45;
  }
  button.link,
  button.x {
    border-color: transparent;
    background: transparent;
    color: var(--text-2);
  }
  button.x {
    padding: 3px 8px;
    color: var(--muted);
  }
  button.primary {
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  button.danger {
    color: var(--bad);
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
  .swatch {
    width: 26px;
    height: 26px;
    padding: 0;
    border-radius: 50%;
  }
  .swatch.on {
    outline: 2px solid var(--text);
    outline-offset: 2px;
  }
  .swatch.gold { background: #e8c66a; }
  .swatch.crimson { background: #e0665c; }
  .swatch.azure { background: #6fb3ea; }
  .swatch.emerald { background: #63c08a; }
  .swatch.violet { background: #b48ae8; }
  .swatch.silver { background: #cfd6de; }
  .bad {
    margin: 0;
    font-size: 12.5px;
    color: var(--warn);
  }
</style>
