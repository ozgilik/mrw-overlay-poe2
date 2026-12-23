<script lang="ts">
  // The build comparison (Alt+B): the player's Path of Building code, and what
  // a pasted item would change in that build. Path of Building itself does the
  // numbers in the app (internal/pob); without a code nothing runs.
  import { onMount } from 'svelte'
  import { Clipboard, Events, Window } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { Stat, View } from '../bindings/poe2filter/internal/pob/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { build, followBuildStatus } from './lib/buildStatus.svelte'
  import { DAMAGE, fmtNum } from './lib/buildFormat'
  import ConfirmDialog from './lib/ConfirmDialog.svelte'
  import BuildImpact from './lib/BuildImpact.svelte'
  import BuildGear from './lib/BuildGear.svelte'
  import { keepPage } from './lib/pageKeep'

  const status = $derived(build.status)
  let view = $state<View | null>(null)
  let code = $state('')
  let editing = $state(false)
  let busy = $state(false)
  // The equipment's pictures by slot; those not known yet come one by one.
  let pictures = $state<Record<string, string | undefined>>({})
  let note = $state<{ text: string; bad: boolean } | null>(null)
  let askRemove = $state(false)
  let itemText = $state('')
  let groupsText = $state('')
  let groupsBusy = $state(false)
  // Path of Building's licence file, read when the credit is first opened.
  let licence = $state('')

  function readLicence(e: Event) {
    if ((e.currentTarget as HTMLDetailsElement).open && !licence) {
      AppService.BuildLicence().then((text) => (licence = text)).catch(() => {})
    }
  }

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^RuntimeError:\s*/i, '')
  let noteTimer = 0
  function say(text: string, bad = false) {
    note = text ? { text, bad } : null
    clearTimeout(noteTimer)
    if (text && !bad) noteTimer = window.setTimeout(() => (note = null), 6000)
  }

  // The numbers beside the equipment: damage and what keeps the character
  // alive large, then the pools, then the resistances by element.
  const pick = (groups: string[][]) => {
    const stats = view?.build.stats ?? []
    const out: Stat[] = []
    for (const keys of groups) {
      const s = keys.map((k) => stats.find((x) => x.stat === k && x.value > 0)).find(Boolean) ?? stats.find((x) => x.stat === keys[0])
      if (s && !out.includes(s)) out.push(s)
    }
    return out
  }
  let headline = $derived(pick([DAMAGE, ['TotalEHP']]))
  let pools = $derived(pick([['Life'], ['EnergyShield'], ['Mana'], ['Spirit'], ['Armour'], ['Evasion']]))
  let resists = $derived(pick([['FireResist'], ['ColdResist'], ['LightningResist'], ['ChaosResist']]))
  let unknownGems = $derived([...new Set((view?.build.groups ?? []).flatMap((g) => (g.gems ?? []).filter((x) => !x.known && x.name).map((x) => x.name)))])
  let skillOptions = $derived(
    (view?.build.groups ?? []).flatMap((g, gi) =>
      (g.actives ?? []).map((a, ai) => ({
        value: `${gi + 1}:${ai + 1}`,
        text: [a, g.label, g.from ? t('build.grantedBy', g.from) : '', g.enabled ? '' : t('build.groupOff')].filter(Boolean).join(' · '),
        selected: view?.build.mainGroup === gi + 1 && g.mainActive === ai + 1,
      })),
    ),
  )

  // ---- engine and build ----
  async function loadView() {
    busy = true
    try {
      view = await AppService.CurrentBuild()
    } catch (e) {
      say(message(e), true)
    }
    busy = false
  }
  async function load() {
    const c = code.trim()
    if (!c) return say(t('build.err.noCode'), true)
    busy = true
    say(t('build.loading'))
    try {
      view = await AppService.LoadBuild(c)
      code = ''
      editing = false
      say('')
    } catch (e) {
      say(message(e), true)
    }
    busy = false
  }
  async function pasteCode() {
    try {
      code = (await Clipboard.Text()).trim()
    } catch {
      return say(t('build.clipboardFailed'), true)
    }
    if (code) load()
  }
  async function remove() {
    askRemove = false
    try {
      await AppService.RemoveBuild()
      view = null
      editing = false
      say(t('build.removed'))
    } catch (e) {
      say(message(e), true)
    }
  }
  async function setMain(value: string) {
    const [group, active] = value.split(':').map(Number)
    busy = true
    try {
      view = await AppService.SetBuildMainSkill(group, active)
    } catch (e) {
      say(message(e), true)
    }
    busy = false
  }
  function parseGroups(text: string) {
    const groups: { name: string; level?: number }[][] = []
    let cur: { name: string; level?: number }[] = []
    for (const raw of text.split(/\r?\n/)) {
      const line = raw.replace(/\(.*?\)/g, '').trim()
      if (!line) {
        if (cur.length) groups.push(cur)
        cur = []
        continue
      }
      if (/^\d+$/.test(line)) {
        if (cur.length) cur[cur.length - 1].level = Number(line)
        continue
      }
      const m = /^(.*?)\s+(\d+)$/.exec(line)
      cur.push(m ? { name: m[1], level: Number(m[2]) } : { name: line })
    }
    if (cur.length) groups.push(cur)
    return groups
  }
  async function addGroups() {
    const groups = parseGroups(groupsText)
    if (!groups.length) return
    groupsBusy = true
    try {
      const v = await AppService.AddBuildSkillGroups(groups)
      view = v
      groupsText = ''
      const unknown = v?.build.unknownGems ?? []
      say(t('build.added', v?.build.addedGroups ?? 0) + (unknown.length ? ' ' + t('build.unknownAdded', unknown.join(', ')) : ''), unknown.length > 0)
    } catch (e) {
      say(message(e), true)
    }
    groupsBusy = false
  }

  // ---- an item tried against the build ----
  const TAGS = /\s*\((implicit|rune|crafted|fractured|desecrated|enchant)\)$/
  const STATES = new Set(['Corrupted', 'Sanctified', 'Mirrored', 'Unidentified', 'Bozulmuş', 'Kutsanmış', 'Yansıtılmış', 'Tanımlanmamış'])
  let card = $derived.by(() => {
    const text = itemText.trim()
    if (!text) return null
    const lines = text.split(/\r?\n/).map((s) => s.trim())
    // the game's text: "Item Class: …", then "Rarity: …" (in the game's language), name, base
    const labelled = (l = '') => /^[^:]{2,30}:\s*\S/.test(l)
    const iR = labelled(lines[0]) && labelled(lines[1]) ? 1 : labelled(lines[0]) ? 0 : -1
    const rarityLine = iR >= 0 ? lines[iR] : ''
    const title = iR >= 0 ? lines[iR + 1] : lines[0]
    const base = iR >= 0 && lines[iR + 2] && lines[iR + 2] !== '--------' ? lines[iR + 2] : ''
    const mods = lines
      .filter((l) => l && l !== '--------' && !l.startsWith('{') && !/:\s/.test(l) && !STATES.has(l) && l !== title && l !== base)
      .map((l) => ({ text: l.replace(TAGS, ''), kind: TAGS.exec(l)?.[1] ?? '' }))
    const rarity = /Unique|Eşsiz/i.test(rarityLine) ? 'unique' : /Magic|Büyülü/i.test(rarityLine) ? 'magic' : /Normal/i.test(rarityLine) ? 'normal' : 'rare'
    return { title: title || '?', base, rarity, mods }
  })
  // The build removed elsewhere: nothing to show.
  $effect(() => {
    if (build.status && !build.status.hasBuild && view) view = null
  })

  $effect(() => {
    if (view) AppService.BuildPictures().then((p) => (pictures = p ?? {})).catch(() => {})
  })

  function equipped(v: View) {
    view = v
    if (v.build.equipped) say(t('build.equipped', v.build.equipped.name, v.build.equipped.slot))
  }

  onMount(() => {
    const offLang = followAppLanguage()
    followBuildStatus()
    // With the build's view handed over, opening the window again does not
    // start Path of Building.
    const before = keepPage({
      busy: () => busy || groupsBusy,
      save: () => ({ view: $state.snapshot(view) as View | null, code, editing, itemText, groupsText }),
    }).then((kept) => {
      if (kept) ({ view, code, editing, itemText, groupsText } = kept)
    })
    // The kept build is opened (and Path of Building started) when the
    // window is shown.
    const offShown = Events.On('build-shown', async () => {
      await before
      try {
        build.status = await AppService.BuildStatus()
      } catch (e) {
        say(message(e), true)
      }
      if (build.status?.hasBuild && !view && !busy) loadView()
    })
    const offPictures = Events.On('build-pictures', (e) => (pictures = (e.data as typeof pictures) ?? {}))
    return () => {
      offLang()
      offShown()
      offPictures()
    }
  })

  let statusText = $derived.by(() => {
    if (!status) return ''
    if (status.error && status.state !== 'ready') return t('build.status.error', status.error)
    switch (status.state) {
      case 'unavailable': return t('build.status.unavailable')
      case 'off': return t('build.status.off')
      case 'sleeping': return t('build.status.sleeping')
      case 'starting': return t('build.status.starting')
      default: return t('build.status.ready', status.version ?? '', Math.round((status.idle ?? 300) / 60))
    }
  })
</script>

<main class="build-win">
  <header class="titlebar">
    <img src="/emblem.png" alt="" class="emblem" />
    <h1 lang="en">{t('app.title')}</h1>
    <span class="crumb">{t('build.title')}</span>
    <span class="grow"></span>
    <button class="wbtn close" title={t('window.close')} aria-label={t('window.close')} onclick={() => Window.Close()}>
      <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  <div class="body">
    <p class="status" class:ok={status?.state === 'ready'} class:bad={!!status?.error && status?.state !== 'ready'}>{statusText}</p>

    {#if status?.state !== 'unavailable'}
      <section class="card">
        {#if view && !editing}
          <div class="who-row">
            <strong class="who" lang="en">{view.build.ascendancy || view.build.class} {view.build.level}</strong>
            <select disabled={busy} title={t('build.mainSkill')} aria-label={t('build.mainSkill')} onchange={(e) => setMain(e.currentTarget.value)}>
              {#each skillOptions as o (o.value)}<option value={o.value} selected={o.selected}>{o.text}</option>{/each}
            </select>
            <button class="link" onclick={() => (editing = true)}>{t('build.change')}</button>
            <button class="link" onclick={() => (askRemove = true)}>{t('build.remove')}</button>
          </div>
        {:else}
          <div class="code-row">
            <input class="code" spellcheck="false" autocomplete="off" placeholder={t('build.code')} bind:value={code}
              onkeydown={(e) => e.key === 'Enter' && load()} />
            <button class="btn ghost" disabled={busy} onclick={pasteCode}>{t('build.paste')}</button>
            <button class="btn" disabled={busy} onclick={load}>{t('build.load')}</button>
            {#if view}<button class="link" onclick={() => (editing = false)}>{t('build.cancel')}</button>{/if}
          </div>
          <p class="hint">{t('build.codeHint')}</p>
          {#if !view}<p class="off">{t('build.offNote')}</p>{/if}
        {/if}
        {#if note}<p class="note" class:bad={note.bad}>{note.text}</p>{/if}
      </section>

      {#if view}
        <section class="card">
          <div class="sheet">
            <BuildGear gear={view.build.gear ?? []} {pictures} />
            <div class="numbers" lang="en">
              {#each headline as s (s.stat)}
                <div class="headline"><b class="num">{fmtNum(s.value, s.fmt, s.pc)}</b><span>{s.label}</span></div>
              {/each}
              <dl>
                {#each pools as s (s.stat)}<div class={s.stat}><dt>{s.label}</dt><dd class="num">{fmtNum(s.value, s.fmt, s.pc)}</dd></div>{/each}
              </dl>
              {#if resists.length}
                <div class="resists">
                  {#each resists as s (s.stat)}<div class={s.stat} title={s.label}><b class="num">{fmtNum(s.value, s.fmt, s.pc)}</b><span>{s.label.replace(' Resistance', '')}</span></div>{/each}
                </div>
              {/if}
            </div>
          </div>
          {#if view.verify}
            <p class="verify" class:bad={view.verify.same < view.verify.values}>{t('build.verify', view.verify.values, view.verify.same)}</p>
          {/if}
          {#if view.edited}<p class="hint">{t('build.edited')}</p>{/if}
          {#if view.codeItems && view.build.itemCount < view.codeItems}<p class="warn">{t('build.itemsShort', view.codeItems, view.build.itemCount)}</p>{/if}
          {#if unknownGems.length}<p class="warn">{t('build.unknownGems', unknownGems.join(', '))}</p>{/if}

          <details>
            <summary>{t('build.allStats', (view.build.stats ?? []).length)}</summary>
            <table>
              <tbody>
                {#each view.build.stats ?? [] as s, i (i)}
                  <tr><td lang="en">{s.label}</td><td class="n num">{fmtNum(s.value, s.fmt, s.pc)}</td></tr>
                {/each}
              </tbody>
            </table>
          </details>
          <details>
            <summary>{t('build.addGroups')}</summary>
            <p class="hint">{t('build.addGroupsHint')}</p>
            <textarea rows="4" spellcheck="false" placeholder={'Dart Traps 15\nChain II\nFork'} bind:value={groupsText}></textarea>
            <button class="btn small" disabled={groupsBusy || !groupsText.trim()} onclick={addGroups}>{t('build.add')}</button>
          </details>
        </section>

        <section class="card">
          <h2>{t('build.tryItem')}</h2>
          <textarea class="item-text" rows="4" spellcheck="false" placeholder={t('build.tryItemHint')} bind:value={itemText}></textarea>
          {#if card}
            <div class="item-card">
              <div class="item-title {card.rarity}" lang="en">{card.title}</div>
              {#if card.base && card.base !== card.title}<div class="item-base" lang="en">{card.base}</div>{/if}
              <ul class="mods" lang="en">
                {#each card.mods as m, i (i)}<li class={m.kind}>{m.text}</li>{/each}
              </ul>
              <BuildImpact text={itemText} onequip={equipped} />
            </div>
          {/if}
        </section>
      {/if}
    {/if}
    {#if status?.state !== 'unavailable'}
      <details class="credit" ontoggle={readLicence}>
        <summary>{t('build.credit')}</summary>
        <button class="link" lang="en" onclick={() => AppService.OpenPathOfBuildingPage()}>github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2</button>
        {#if licence}<pre lang="en">{licence}</pre>{/if}
      </details>
    {/if}
  </div>

  {#if askRemove}
    <ConfirmDialog message={t('build.removeAsk')} confirmLabel={t('build.remove')} cancelLabel={t('build.cancel')} warn onconfirm={remove} oncancel={() => (askRemove = false)} />
  {/if}
</main>

<style>
  .build-win {
    height: 100%;
    display: flex;
    flex-direction: column;
    background:
      linear-gradient(180deg, var(--ui-tint, rgba(255, 255, 255, 0.03)), transparent 260px),
      var(--grain),
      var(--bg);
    border: 1px solid var(--line-strong);
    overflow: hidden;
  }
  .titlebar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 4px 0 12px;
    border-bottom: 1px solid var(--line-strong);
    background: linear-gradient(var(--ui-surface-2, #1b1f25), var(--ui-surface, #121518));
    --wails-draggable: drag;
  }
  .titlebar button {
    --wails-draggable: no-drag;
  }
  .emblem {
    width: 22px;
    height: 22px;
  }
  h1 {
    margin: 0;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    white-space: nowrap;
    color: var(--gold-bright);
  }
  .crumb {
    color: var(--muted);
    font-size: 12px;
  }
  .grow {
    flex: 1;
  }
  .wbtn {
    width: 38px;
    height: 30px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-2);
  }
  .wbtn.close:hover {
    background: var(--ui-hover, #8a2c27);
    color: var(--ui-text, #fff);
  }
  .wbtn svg {
    width: 14px;
    height: 14px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
  }
  .body {
    flex: 1;
    overflow-y: auto;
    padding: 10px 14px 18px;
    user-select: text;
  }
  .status {
    margin: 0 0 8px;
    color: var(--muted);
    font-size: 12px;
  }
  .status.ok {
    color: var(--ok);
  }
  .credit {
    margin: 10px 0 0;
    color: var(--muted);
    font-size: 11px;
  }
  .credit summary {
    cursor: pointer;
    opacity: 0.8;
  }
  .credit .link {
    margin: 6px 0 0 12px;
    font-size: 11px;
  }
  .credit pre {
    margin: 6px 0 0;
    max-height: 220px;
    overflow: auto;
    white-space: pre-wrap;
    font-size: 10.5px;
    color: var(--muted);
  }
  .status.bad,
  .note.bad,
  .warn,
  .bad {
    color: var(--bad);
  }
  .warn {
    color: var(--warn);
    margin: 6px 0 0;
  }
  .card {
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 10px 12px;
    margin-bottom: 10px;
  }
  h2 {
    margin: 0 0 8px;
    font-family: var(--serif);
    font-size: 13px;
    color: var(--gold);
  }
  .code-row,
  .who-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .who {
    font-family: var(--serif);
    font-size: 15px;
    color: var(--gold-bright);
  }
  select,
  input.code,
  textarea {
    background: var(--sunk);
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    color: var(--text);
  }
  select {
    height: 28px;
    max-width: 100%;
    min-width: 120px;
    /* gives way to the links beside it rather than push them to a new line */
    flex: 1 1 0;
  }
  input.code {
    flex: 1;
    min-width: 160px;
    height: 30px;
    padding: 0 8px;
    font-family: ui-monospace, Consolas, monospace;
    font-size: 12px;
  }
  textarea {
    width: 100%;
    resize: vertical;
    padding: 6px 8px;
    font: 12px/1.4 ui-monospace, Consolas, monospace;
  }
  .btn {
    height: 30px;
    padding: 0 12px;
    border: 1px solid var(--gold-dim);
    background: var(--surface-3);
    color: var(--gold-bright);
    border-radius: var(--radius-sm);
    white-space: nowrap;
  }
  .btn.ghost {
    background: transparent;
    color: var(--text);
    border-color: var(--line-strong);
  }
  .btn.small {
    height: 26px;
    font-size: 12px;
    margin-top: 6px;
  }
  .btn:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .link {
    border: 0;
    background: none;
    color: var(--gold);
    padding: 0;
  }
  .link:hover {
    color: var(--gold-bright);
  }
  .hint,
  .off,
  .note,
  .verify {
    margin: 6px 0 0;
    font-size: 12px;
    color: var(--muted);
  }
  .off {
    padding: 8px 10px;
    border: 1px dashed var(--line-strong);
    border-radius: var(--radius);
  }
  .note {
    color: var(--text-2);
  }
  .verify {
    color: var(--ok);
  }
  .verify.bad {
    color: var(--warn);
  }
  .sheet {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 204px;
    gap: 14px;
    align-items: start;
  }
  .numbers {
    display: grid;
    gap: 8px;
  }
  .headline {
    padding: 6px 10px 7px;
    border: 1px solid var(--line);
    border-left: 2px solid var(--gold-dim);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
  }
  .headline b {
    display: block;
    font-size: 21px;
    line-height: 1.2;
    color: var(--gold-bright);
  }
  .headline span,
  .resists span {
    color: var(--muted);
    font-size: 11px;
  }
  .numbers dl {
    margin: 0;
  }
  .numbers dl div {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    padding: 3px 2px;
    border-bottom: 1px solid var(--line);
  }
  .numbers dt {
    color: var(--muted);
  }
  .numbers dd {
    margin: 0;
    font-weight: 600;
  }
  .numbers .Life dd {
    color: #e06a5f;
  }
  .numbers .EnergyShield dd {
    color: #9cc7e8;
  }
  .numbers .Mana dd {
    color: #7c9bf0;
  }
  .resists {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    gap: 4px;
  }
  .resists div {
    display: grid;
    justify-items: center;
    padding: 4px 0 3px;
    border: 1px solid var(--line);
    border-top: 2px solid var(--element, var(--line-strong));
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    min-width: 0;
  }
  .resists b {
    font-size: 13px;
    color: var(--element, var(--text));
  }
  .resists span {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 10px;
  }
  .FireResist {
    --element: #e2704a;
  }
  .ColdResist {
    --element: #6fb4e8;
  }
  .LightningResist {
    --element: #e8cf5a;
  }
  .ChaosResist {
    --element: #c065b8;
  }
  @media (max-width: 620px) {
    .sheet {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  details {
    margin-top: 8px;
  }
  summary {
    cursor: pointer;
    color: var(--gold);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 4px;
  }
  td {
    padding: 3px 6px;
    border-bottom: 1px solid var(--line);
    vertical-align: top;
  }
  td.n {
    text-align: right;
    white-space: nowrap;
  }
  .item-card {
    margin-top: 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius);
    background: var(--sunk);
  }
  .item-title {
    padding: 6px 10px 0;
    font-family: var(--serif);
    font-weight: 700;
    color: #ebe27a;
  }
  .item-title.unique {
    color: #d68d45;
  }
  .item-title.magic {
    color: #8f94ff;
  }
  .item-title.normal {
    color: var(--text);
  }
  .item-base {
    padding: 0 10px;
    color: var(--muted);
    font-size: 12px;
  }
  .mods {
    list-style: none;
    margin: 4px 0 0;
    padding: 0 10px;
  }
  .mods li {
    color: #8f94ff;
  }
  .mods li.implicit {
    color: #7388c2;
  }
  .mods li.fractured {
    color: #a29162;
  }
  .mods li.desecrated {
    color: #b46fd0;
  }
</style>
