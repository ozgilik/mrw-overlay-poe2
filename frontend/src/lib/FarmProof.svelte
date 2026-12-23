<script lang="ts">
  // The session an author put beside a farm: what its maps brought. The
  // averages are left out when there are too few maps to mean anything.
  import type { Proof } from '../../bindings/poe2filter/internal/publicfarm/models'
  import { t, locale } from './i18n.svelte'
  import { money } from './format'
  import { duration, signedShort } from './farm'
  import { ENOUGH_MAPS, proofFigures } from './farmShare'

  let { proof, league = '' }: { proof: Proof; league?: string } = $props()

  const figures = $derived(proofFigures(proof))
  const worth = (ex: number) => (ex < 0 ? '-' : '') + money(Math.abs(ex), proof.divine_ex ?? 0)
  // Net only with a cost told: without one the averages are of the loot.
  const net = $derived(!!proof.cost_ex)
  const cells = $derived([
    { label: net ? t('fs.perHour') : t('farm.perHour'), value: figures.perHour === null ? null : worth(figures.perHour), main: true },
    { label: net ? t('fs.perMap') : t('farm.perMap'), value: figures.perMap === null ? null : worth(figures.perMap), main: true },
    { label: t('farm.maps'), value: String(proof.maps) },
    { label: t('fs.readMaps'), value: proof.read < proof.maps ? String(proof.read) : null },
    { label: t('farm.sessionTime'), value: proof.seconds ? duration(proof.seconds) : null },
    { label: t('farm.sessionGain'), value: worth(proof.value_ex) },
    { label: t('loot.cost'), value: proof.cost_ex ? worth(proof.cost_ex) : t('fs.noCost') },
    { label: t('farm.expPerHour'), value: figures.expPerHour === null ? null : signedShort(figures.expPerHour) },
    { label: t('farm.goldPerMap'), value: figures.goldPerMap === null ? null : signedShort(figures.goldPerMap) },
  ].filter((cell) => cell.value !== null))
  const when = $derived(new Date(proof.start * 1000).toLocaleDateString(locale(), { day: 'numeric', month: 'long', year: 'numeric' }))
</script>

<div class="proof">
  <div class="cells">
    {#each cells as cell (cell.label)}
      <div class="cell" class:main={cell.main}>
        <span class="label">{cell.label}</span>
        <span class="value num">{cell.value}</span>
      </div>
    {/each}
  </div>
  <p class="note">
    {when}{#if league}&nbsp;· <span lang="en">{league}</span>{/if} · {t('fs.proofNote')}
    {#if !figures.enough}<span class="few">{t('fs.fewMaps', ENOUGH_MAPS)}</span>{:else if figures.unread}<span class="few">{t('fs.unreadMaps', figures.unread)}</span>{/if}
  </p>
  {#if proof.drops?.length}
    <ul class="drops" lang="en">
      {#each proof.drops as drop (drop.name)}
        <li><span class="count num">{drop.count}×</span><span class="name">{drop.name}</span><span class="num">{worth(drop.each_ex * drop.count)}</span></li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .proof {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .cells {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 8px;
  }
  .cell {
    display: flex;
    flex-direction: column;
    gap: 3px;
    padding: 9px 11px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--sunk);
  }
  .label {
    font-size: 11.5px;
    color: var(--muted);
  }
  .value {
    font-size: 15px;
    color: var(--text);
  }
  .cell.main .value {
    font-size: 19px;
    color: var(--gold-bright);
  }
  .note {
    margin: 0;
    font-size: 12px;
    line-height: 1.5;
    color: var(--muted);
  }
  .few {
    display: block;
    color: var(--warn);
  }
  .drops {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 3px 22px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 12.5px;
  }
  .drops li {
    display: flex;
    gap: 8px;
  }
  .count {
    flex: none;
    min-width: 34px;
    text-align: right;
    color: var(--muted);
  }
  .name {
    flex: 1;
    min-width: 0;
    color: var(--text-2);
  }
</style>
