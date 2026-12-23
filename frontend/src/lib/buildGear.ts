// The equipment panel of the build window (Alt+B): which slot of Path of
// Building goes where, which picture stands for an item, and what its card
// says.
import type { GearSlot, ItemInfo, ItemLine } from '../../bindings/poe2filter/internal/pob/models'

/** The slots around the body, by Path of Building's name, and their place in the panel. */
export const BODY: { key: string; area: string; art: string }[] = [
  { key: 'Weapon 1', area: 'w1', art: 'sword' },
  { key: 'Weapon 2', area: 'w2', art: 'shield' },
  { key: 'Helmet', area: 'helm', art: 'helmet' },
  { key: 'Amulet', area: 'amu', art: 'amulet' },
  { key: 'Body Armour', area: 'body', art: 'body' },
  { key: 'Ring 1', area: 'r1', art: 'ring' },
  { key: 'Ring 2', area: 'r2', art: 'ring' },
  { key: 'Gloves', area: 'glov', art: 'gloves' },
  { key: 'Belt', area: 'belt', art: 'belt' },
  { key: 'Boots', area: 'boot', art: 'boots' },
]

const WEAPON = /^Weapon ([12])\b/

/** Which of the two hands a slot is, whatever its weapon set (0: not a weapon slot). */
export const handOf = (g: GearSlot) => Number(WEAPON.exec(g.key ?? '')?.[1] ?? 0)

/** The weapon sets that hold anything, and the one in hand. */
export function weaponSets(gear: GearSlot[]): { sets: number[]; inHand: number } {
  const sets = new Set<number>()
  let inHand = 0
  for (const g of gear) {
    if (!g.weaponSet) continue
    if (g.activeSet) inHand = g.weaponSet
    if (g.item) sets.add(g.weaponSet)
  }
  return { sets: [...sets].sort((a, b) => a - b), inHand: inHand || Math.min(1, ...sets) }
}

/** The slot at a place of the panel; weapons are those of the set asked for. */
export function slotAt(gear: GearSlot[], key: string, set: number): GearSlot | undefined {
  const hand = Number(WEAPON.exec(key)?.[1] ?? 0)
  if (!hand) return gear.find((g) => g.key === key)
  return gear.find((g) => handOf(g) === hand && (!g.weaponSet || g.weaponSet === set))
}

/** The flasks, charms and jewels, in Path of Building's order. */
export function smallSlots(gear: GearSlot[]) {
  const of = (kind: RegExp) => gear.filter((g) => g.item && kind.test(g.key ?? ''))
  const known = new Set(BODY.map((b) => b.key))
  const flasks = of(/^Flask/)
  const charms = of(/^Charm/)
  const jewels = gear.filter((g) => g.item && !handOf(g) && !known.has(g.key ?? '') && !flasks.includes(g) && !charms.includes(g))
  return { flasks, charms, jewels }
}

// Path of Building's item types to the pictures in public/gear.
const ART: Record<string, string> = {
  Helmet: 'helmet', 'Body Armour': 'body', Gloves: 'gloves', Boots: 'boots', Ring: 'ring', Amulet: 'amulet', Belt: 'belt',
  Shield: 'shield', Focus: 'focus', Quiver: 'quiver', Bow: 'bow', Crossbow: 'crossbow', Wand: 'wand', Sceptre: 'sceptre',
  Staff: 'staff', Dagger: 'dagger', Claw: 'claw', 'One Hand Sword': 'sword', 'Two Hand Sword': 'greatsword',
  'One Hand Axe': 'axe', 'Two Hand Axe': 'greataxe', 'One Hand Mace': 'mace', 'Two Hand Mace': 'maul', Spear: 'spear', Flail: 'flail',
  Talisman: 'talisman', Trap: 'trap', Jewel: 'jewel', Charm: 'charm',
}

/** The picture of an item, or fallback for a type without one. */
export function artOf(item: ItemInfo | undefined, fallback: string): string {
  if (!item) return fallback
  // Path of Building tells some kinds by their sub-type only.
  if (item.type === 'Flask') return item.subType === 'Mana' ? 'manaflask' : 'lifeflask'
  if (item.type === 'Shield' && item.subType === 'Evasion') return 'buckler'
  if (item.type === 'Staff' && item.subType === 'Warstaff') return 'quarterstaff'
  return ART[item.type ?? ''] ?? fallback
}

/** normal, magic, rare, unique or relic. */
export const rarityOf = (rarity: string | undefined) => (rarity || 'normal').toLowerCase()

/** The name on a slot: a rare's or unique's own, a magic item's whole. */
export const shortName = (item: ItemInfo) => item.title || item.name

/** The card's modifier lines as the game groups them. */
export function lineGroups(item: ItemInfo): { kind: string; lines: ItemLine[] }[] {
  const out: { kind: string; lines: ItemLine[] }[] = []
  for (const kind of ['enchant', 'rune', 'implicit', 'explicit']) {
    const lines = (item.lines ?? []).filter((l) => l.kind === kind)
    if (lines.length) out.push({ kind, lines })
  }
  return out
}

/** The colour class of a line: what made it, before where it stands. */
export const lineClass = (l: ItemLine) => (l.fractured ? 'fractured' : l.desecrated ? 'desecrated' : l.crafted ? 'crafted' : l.kind)

/** "Level 80, 115 Int" */
export function requires(item: ItemInfo): string {
  const r = item.req
  const parts: string[] = []
  if (r?.level) parts.push(`Level ${r.level}`)
  for (const [v, name] of [[r?.str, 'Str'], [r?.dex, 'Dex'], [r?.int, 'Int']] as const) if (v) parts.push(`${Math.round(v)} ${name}`)
  return parts.join(', ')
}

/**
 * Where the card goes: beside the slot, on the side with room, and moved up
 * or down to stay in the window.
 */
export function cardPlace(slot: { left: number; right: number; top: number }, card: { width: number; height: number }, win: { width: number; height: number }, gap = 8) {
  const right = slot.right + gap
  const left = slot.left - gap - card.width
  const x = right + card.width <= win.width - gap ? right : left >= gap ? left : Math.max(gap, win.width - gap - card.width)
  const y = Math.max(gap, Math.min(slot.top, win.height - gap - card.height))
  return { x, y }
}
