<script lang="ts">
  // One tablet or waystone of a farm, as the game shows an item: its name, and
  // the modifiers it should have, each with the least roll wanted.
  import type { Item } from '../../bindings/poe2filter/internal/publicfarm/models'
  import { t } from './i18n.svelte'
  import { itemName, modLine } from './farmShare'

  let { item, texts, onsearch }: {
    item: Item
    texts: Record<string, string | undefined>
    onsearch?: () => void
  } = $props()

  // The wording comes from the reader's own trade lists; one they do not know
  // yet says so instead of showing an id.
  const lines = $derived((item.mods ?? []).map((mod) => modLine(mod, texts[mod.stat] || t('fs.unknownMod'))))
</script>

<article class="item" class:unique={!!item.name}>
  <header lang="en">
    <strong>{itemName(item)}</strong>
    {#if item.name}<span class="base">{item.base}</span>{/if}
  </header>
  {#if lines.length}
    <ul lang="en">
      {#each lines as line, i (i)}
        <li><span>{line.text}</span>{#if line.roll}<b class="num">{line.roll}</b>{/if}</li>
      {/each}
    </ul>
  {:else if !item.name}
    <p class="any">{t('fs.anyMods')}</p>
  {/if}
  {#if onsearch}<button type="button" onclick={onsearch}>{t('fs.openMarket')}</button>{/if}
</article>

<style>
  .item {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--sunk);
  }
  header {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--line);
    text-align: center;
  }
  strong {
    font-family: var(--serif);
    font-size: 14px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .unique strong {
    color: #d68d45;
  }
  .base {
    font-size: 12px;
    color: var(--text-2);
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 5px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 10px;
    font-size: 12.5px;
    line-height: 1.4;
    color: #8f94ff;
  }
  li b {
    flex: none;
    font-weight: 600;
    color: var(--text);
  }
  .any {
    margin: 0;
    font-size: 12px;
    text-align: center;
    color: var(--muted);
  }
  button {
    align-self: center;
    margin-top: auto;
    padding: 5px 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    font-size: 12px;
  }
  button:hover {
    background: var(--surface-3);
  }
</style>
