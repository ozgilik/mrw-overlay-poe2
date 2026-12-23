<script lang="ts">
  import { onDestroy } from 'svelte'
  import { setHotkeyCapture } from './hotkeyCapture'
  import { t } from './i18n.svelte'
  import { clearsHotkey, recordedHotkey } from './hotkey'
  // compact (for lists) shows the hint only while a key is awaited.
  let { value = $bindable(''), label, onchange, compact = false }: { value: string; label: string; onchange: () => void; compact?: boolean } = $props()
  let ready = $state(false)
  let error = $state('')
  let recording = false
  let input: HTMLInputElement
  async function begin() {
    recording = true
    error = ''
    try { await setHotkeyCapture(true); ready = recording } catch (e) { error = String(e) }
  }
  function end() {
    recording = false
    ready = false
    void setHotkeyCapture(false).catch((e) => error = String(e))
  }
  function capture(event: KeyboardEvent) {
    if (event.key === 'Tab') return
    event.preventDefault()
    event.stopPropagation()
    if (event.key === 'Escape') { (event.currentTarget as HTMLInputElement).blur(); return }
    if (!ready) return
    const next = clearsHotkey(event) ? '' : recordedHotkey(event)
    if (next === null) return
    set(next)
    ;(event.currentTarget as HTMLInputElement).blur()
  }
  function set(next: string) {
    if (value !== next) { value = next; onchange() }
  }
  onDestroy(() => { if (recording) end() })
</script>

<svelte:window onblur={() => { if (recording) { input.blur(); end() } }} />

<span class="key">
  <input bind:this={input} readonly {value} placeholder={t('hotkey.none')} onfocus={begin} onblur={end} onkeydown={capture} aria-label={label} title={t('hotkey.record')} />
  {#if value}
    <button type="button" title={t('hotkey.clear')} aria-label="{label}: {t('hotkey.clear')}" onclick={() => set('')}>×</button>
  {/if}
</span>
{#if !compact || ready}<span class="hint">{ready ? t('hotkey.listening') : t('hotkey.record')}</span>{/if}
{#if error}<span class="error">{error}</span>{/if}

<style>
  .key { position: relative; display: block; }
  .key input {
    width: 100%;
    box-sizing: border-box;
    padding: 6px 26px 6px 9px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
  }
  .key button {
    position: absolute;
    inset: 0 2px 0 auto;
    width: 24px;
    border: 0;
    background: transparent;
    color: var(--muted);
    font-size: 15px;
    line-height: 1;
  }
  .key button:hover { color: var(--text); }
  input:focus { border-color: var(--gold-bright); }
  .hint { color: var(--muted); font-size: 11px; }
  .error { color: var(--danger); }
</style>
