<script lang="ts">
  // Services in two steps: the kind first, then the services of that kind as
  // buttons. The board looks for one with it, the form takes several.
  import type { Kind } from '../../bindings/poe2filter/internal/publiccarry/models'
  import { currentLang, t } from './i18n.svelte'
  import { kindName, offerLabel } from './carryBoard'

  let { kinds, kind = $bindable(), chosen, any = false, full = false, onkind, onpick }: {
    kinds: Kind[]
    kind: string // the kind whose services are shown, '' for none
    chosen: string[]
    any?: boolean // offers "all" in both steps, for a search
    full?: boolean // no more can be taken; what is chosen can still be left
    onkind?: (kind: string) => void
    onpick: (service: string) => void // '' for any of the kind
  } = $props()

  const shown = $derived(kinds.find((k) => k.id === kind))
  const count = (k: Kind) => (k.services ?? []).filter((s) => chosen.includes(s.id)).length

  function open(id: string) {
    kind = id
    onkind?.(id)
  }
</script>

<div class="pick">
  <div class="kinds" role="group" aria-label={t('cb.kind')}>
    {#if any}<button type="button" class:on={!kind} aria-pressed={!kind} onclick={() => open('')}>{t('fs.all')}</button>{/if}
    {#each kinds as k (k.id)}
      <button type="button" class:on={k.id === kind} aria-pressed={k.id === kind} onclick={() => open(k.id)}>
        {kindName(k, currentLang())}{#if !any && count(k)}<span class="count num">{count(k)}</span>{/if}
      </button>
    {/each}
  </div>
  {#if shown}
    <div class="services" role="group" aria-label={kindName(shown, currentLang())}>
      {#if any}<button type="button" class:on={!chosen.length} aria-pressed={!chosen.length} onclick={() => onpick('')}>{t('fs.all')}</button>{/if}
      {#each shown.services ?? [] as s (s.id)}
        {@const on = chosen.includes(s.id)}
        <button type="button" class:on aria-pressed={on} disabled={full && !on} onclick={() => onpick(s.id)}>{offerLabel(s, currentLang())}</button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .pick {
    display: flex;
    flex-direction: column;
    gap: 9px;
    min-width: 0;
  }
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 2px;
    border-bottom: 1px solid var(--line-strong);
  }
  .kinds button {
    margin-bottom: -1px;
    padding: 7px 14px 8px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: transparent;
    font-size: 13px;
    color: var(--text-2);
  }
  .kinds button:hover {
    color: var(--text);
  }
  .kinds button.on {
    border-bottom-color: var(--gold);
    color: var(--gold-bright);
  }
  .count {
    display: inline-block;
    min-width: 17px;
    margin-left: 6px;
    padding: 0 5px;
    border-radius: 999px;
    background: var(--gold-dim);
    font-size: 11px;
    text-align: center;
    color: var(--text);
  }
  .services {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .services button {
    padding: 5px 11px;
    border: 1px solid var(--line-strong);
    border-radius: 999px;
    background: var(--surface-2);
    font-size: 12px;
    color: var(--text-2);
  }
  .services button:hover:not(:disabled) {
    background: var(--surface-3);
    color: var(--text);
  }
  .services button.on {
    border-color: var(--gold-dim);
    background: var(--surface-3);
    color: var(--gold-bright);
  }
  .services button:disabled {
    opacity: 0.45;
  }
</style>
