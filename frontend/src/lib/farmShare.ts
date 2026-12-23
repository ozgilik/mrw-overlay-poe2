// A shared farm as the pages work with it: what a tablet's modifier says,
// what a session comes to, and a draft on its way to being shared. The app
// checks a farm again before it is sent (internal/publicfarm).
import type { Item, Mod, Proof, Search } from '../../bindings/poe2filter/internal/publicfarm/models'

export const LIMITS = { name: 60, description: 1500, lines: 60, tags: 5, tablets: 6, waystones: 4, mods: 12, searches: 6 }

// The same as in sharedoc.mjs and internal/docrules (a test compares them).
const linkRE = /:\/\/|www\.|\b[\w-]+\.(?:com|net|org|gg|io|me|ru|cn|tv|co|xyz|shop|store|link|site|online)\b/i

/** Whether a text has an address in it, which the server refuses. */
export function hasLink(text: string): boolean {
  return linkRE.test(text)
}

/** Text as it may be sent: no control characters but line breaks. */
export function cleanText(text: string): string {
  return text
    .replace(/\r\n?/g, '\n')
    // eslint-disable-next-line no-control-regex
    .replace(/[\u0000-\u0009\u000b-\u001f\u007f-\u009f\u2028\u2029]+/g, ' ')
    .trim()
}

// "increased" stats that roll below zero are "reduced" to a player, and
// better the lower they are.
function reducedText(text: string): string {
  return text.replace(/\bincreased\b/, 'reduced').replace(/\bmore\b/, 'less')
}

/** A modifier's wording and the roll asked of it ("≥ 6", "" for any). */
export function modLine(mod: Mod, text: string): { text: string; roll: string } {
  const min = mod.min ?? null
  const max = mod.max ?? null
  if (min === null && max !== null && max < 0) return { text: reducedText(text), roll: `≥ ${-max}` }
  if (min !== null && max !== null) return { text, roll: min === max ? String(min) : `${min}–${max}` }
  if (min !== null) return { text, roll: `≥ ${min}` }
  if (max !== null) return { text, roll: `≤ ${max}` }
  return { text, roll: '' }
}

/** How an affix is offered in the form: its wording and the span of its rolls
    as a player reads them. */
export function affixOffer(affix: { text: string; min: number; max: number }): { text: string; low: number; high: number; reduced: boolean } {
  if (affix.max < 0) return { text: reducedText(affix.text), low: -affix.max, high: -affix.min, reduced: true }
  return { text: affix.text, low: affix.min, high: affix.max, reduced: false }
}

/** The least roll wanted, as typed ("" for any), on a modifier. */
export function withRoll(stat: string, typed: string, reduced: boolean): Mod {
  const n = parseFloat(typed.replace(',', '.'))
  if (!Number.isFinite(n)) return { stat }
  return reduced ? { stat, max: -Math.abs(n) } : { stat, min: n }
}

/** The roll of a modifier as the form's field shows it. */
export function rollOf(mod: Mod): string {
  if (mod.min !== undefined && mod.min !== null) return String(mod.min)
  if (mod.max !== undefined && mod.max !== null) return String(Math.abs(mod.max))
  return ''
}

// Fewer maps than this say little about a farm: one lucky drop makes them.
export const ENOUGH_MAPS = 10
// An hour's gain counts only the maps whose loot was read, so nearly all of
// them have to be.
const NEARLY_ALL = 0.9

export type ProofFigures = {
  perMap: number | null
  perHour: number | null
  expPerHour: number | null
  goldPerMap: number | null
  enough: boolean
  // How many maps' loot was not read, when that leaves the hourly figure out.
  unread: number
}

/**
 * What a session comes to, in Exalted. The loot is of the maps between two
 * reads of the inventory, the cost (0 when none was told) and the time are of all:
 *   per map = loot / maps read - cost / all maps
 *   per hour = (loot - cost) / hours played, breaks left out
 * Averages are null with too few maps read; the hourly one also when the time
 * is not known or the loot of more than a tenth of the maps is missing, which
 * would make it too low. Gold averages over the maps where it was read.
 */
export function proofFigures(p: Proof): ProofFigures {
  const cost = p.cost_ex ?? 0
  const enough = p.read >= ENOUGH_MAPS
  const covered = p.read >= p.maps * NEARLY_ALL
  const hours = (p.seconds ?? 0) / 3600
  const timed = enough && hours > 1 / 60
  const expMaps = p.exp_maps ?? 0
  const goldMaps = p.gold_maps ?? 0
  return {
    enough,
    unread: enough && !covered ? p.maps - p.read : 0,
    perMap: enough ? p.value_ex / p.read - cost / p.maps : null,
    perHour: timed && covered ? (p.value_ex - cost) / hours : null,
    // Read in every map only: with some unread, the hours cover more maps
    // than the experience does.
    expPerHour: timed && expMaps === p.maps ? (p.exp ?? 0) / hours : null,
    goldPerMap: goldMaps >= ENOUGH_MAPS ? (p.gold ?? 0) / goldMaps : null,
  }
}

/** A tablet's or waystone's name: the unique's, else the base's. */
export function itemName(item: Item): string {
  return item.name || item.base
}

/** Whether a base is a waystone; what a farm holds is else a tablet. */
export function isWaystone(base: string): boolean {
  return base.startsWith('Waystone (')
}

// What a waystone adds up to is asked of the trade site by its own filters.
const TOTAL = 'filter.'

/** Whether a modifier is a waystone's total ("Pack Size"). */
export function isTotal(stat: string): boolean {
  return stat.startsWith(TOTAL)
}

/** A tablet or waystone as a market search: its base, the modifiers asked of
    it and, of a waystone, its totals. */
export function itemSearch(item: Item): Search {
  const mods = item.mods ?? []
  return {
    name: itemName(item),
    query: {
      name: item.name || undefined,
      baseType: item.base,
      rarity: item.name ? 'unique' : undefined,
      status: 'securable',
      groups: [{ type: 'and', stats: mods.filter((m) => !isTotal(m.stat)).map((m) => ({ id: m.stat, min: m.min, max: m.max })) }],
      filters: mods.filter((m) => isTotal(m.stat)).map((m) => ({ group: 'map_filters', id: m.stat.slice(TOTAL.length), min: m.min, max: m.max })),
    },
  }
}

export type FarmDraft = {
  id: string // of the farm being changed, '' for a new one
  name: string
  description: string
  tags: string[]
  items: Item[] // tablets and waystones, in the order added
  texts: Record<string, string>
  searches: Search[]
  filter: string
  league: string
  session: number // the loot log's session chosen, 0 for none or an older proof
  proof: Proof | null
}

export function newDraft(): FarmDraft {
  return { id: '', name: '', description: '', tags: [], items: [], texts: {}, searches: [], filter: '', league: '', session: 0, proof: null }
}

/** Why a draft cannot be shared yet, as a wording's key ('' when it can). */
export function draftReason(d: FarmDraft): string {
  const description = cleanText(d.description)
  if (!d.name.trim()) return 'fs.needName'
  if (!d.tags.length) return 'fs.needTag'
  if (!description && !d.items.length) return 'fs.needContent'
  if (hasLink(d.name) || hasLink(description)) return 'fs.noLinks'
  if ([...description].length > LIMITS.description || description.split('\n').length > LIMITS.lines) return 'fs.tooLong'
  return ''
}

/** An error as a player reads it: the app's own text, without its wrapping. */
export function errorText(e: unknown): string {
  return String(e instanceof Error ? e.message : e).replace(/^(?:RuntimeError|Error):\s*/i, '')
}

/** Whether made was for an older patch than now ("1.0.0c" and "1.0.0" are
    one patch: the letter is a hotfix). Unknown versions are not older. */
export function olderPatch(made: string, now: string): boolean {
  const parts = (v: string) => v.replace(/[a-z]+$/, '').split('.').map(Number)
  if (!made || !now) return false
  const a = parts(made)
  const b = parts(now)
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    if ((a[i] ?? 0) !== (b[i] ?? 0)) return (a[i] ?? 0) < (b[i] ?? 0)
  }
  return false
}
