import test from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { artOf, BODY, cardPlace, lineClass, lineGroups, requires, slotAt, smallSlots, weaponSets } from '../src/lib/buildGear.ts'

const item = (type, over = {}) => ({ name: 'Doom Shelter, X', title: 'Doom Shelter', base: 'X', rarity: 'RARE', type, lines: [], req: { have: {} }, ...over })
// A build with both weapon sets filled, the second in hand (as Path of Building lists it).
const gear = [
  { slot: 'Weapon 1', key: 'Weapon 1', weaponSet: 1, item: item('Dagger') },
  { slot: 'Weapon 1', key: 'Weapon 1 Swap', weaponSet: 2, activeSet: true, item: item('One Hand Sword') },
  { slot: 'Weapon 2', key: 'Weapon 2', weaponSet: 1, item: item('Claw') },
  { slot: 'Weapon 2', key: 'Weapon 2 Swap', weaponSet: 2, activeSet: true, item: item('Focus') },
  { slot: 'Helmet', key: 'Helmet', item: item('Helmet') },
  { slot: 'Ring 1', key: 'Ring 1', item: item('Ring') },
  { slot: 'Ring 2', key: 'Ring 2' },
  { slot: 'Charm 1', key: 'Charm 1', item: item('Charm') },
  { slot: 'Flask 1', key: 'Flask 1', item: item('Flask', { subType: 'Life' }) },
  { slot: 'Flask 2', key: 'Flask 2', item: item('Flask', { subType: 'Mana' }) },
  { slot: 'Socket', key: 'Jewel 22613', item: item('Jewel') },
  { slot: 'Socket', key: 'Jewel 32671', item: item('Jewel') },
]

test('the weapons shown are those of the set asked for', () => {
  assert.deepEqual(weaponSets(gear), { sets: [1, 2], inHand: 2 })
  assert.equal(slotAt(gear, 'Weapon 1', 2).item.type, 'One Hand Sword')
  assert.equal(slotAt(gear, 'Weapon 2', 2).item.type, 'Focus')
  assert.equal(slotAt(gear, 'Weapon 1', 1).item.type, 'Dagger')
  assert.equal(slotAt(gear, 'Ring 1', 2).item.type, 'Ring')
})

test('a build with one weapon set, or none, needs no switch', () => {
  const one = gear.filter((g) => g.weaponSet !== 1)
  assert.deepEqual(weaponSets(one), { sets: [2], inHand: 2 })
  assert.equal(weaponSets([]).sets.length, 0)
  assert.equal(slotAt([], 'Weapon 1', 1), undefined)
})

test('every item of the build has a place in the panel', () => {
  const { flasks, charms, jewels } = smallSlots(gear)
  assert.deepEqual([flasks.length, charms.length, jewels.length], [2, 1, 2])
  const shown = new Set([...flasks, ...charms, ...jewels])
  for (const set of [1, 2]) for (const b of BODY) shown.add(slotAt(gear, b.key, set))
  assert.ok(gear.every((g) => shown.has(g)))
})

test('pictures go by type and sub-type, an empty slot by its place', () => {
  assert.equal(artOf(item('Flask', { subType: 'Mana' }), 'x'), 'manaflask')
  assert.equal(artOf(item('Flask', { subType: 'Life' }), 'x'), 'lifeflask')
  assert.equal(artOf(item('Helmet', { subType: 'Energy Shield' }), 'x'), 'helmet')
  assert.equal(artOf(item('Staff', { subType: 'Warstaff' }), 'x'), 'quarterstaff')
  assert.equal(artOf(item('Shield', { subType: 'Evasion' }), 'x'), 'buckler')
  assert.equal(artOf(item('Shield', { subType: 'Armour/Evasion' }), 'x'), 'shield')
  assert.equal(artOf(item('Something New'), 'sword'), 'sword')
  assert.equal(artOf(undefined, 'ring'), 'ring')
})

test('every picture named is there', () => {
  const src = readFileSync(new URL('../src/lib/buildGear.ts', import.meta.url), 'utf8')
  const table = src.slice(src.indexOf('const ART'), src.indexOf('/** The picture of an item'))
  const names = new Set([...table.matchAll(/: '(\w+)'/g)].map((m) => m[1]).concat(BODY.map((b) => b.art), 'manaflask', 'lifeflask', 'buckler', 'quarterstaff'))
  assert.ok(names.size > 25)
  for (const n of names) assert.ok(existsSync(new URL(`../public/gear/${n}.webp`, import.meta.url)), n)
})

test('the card groups lines as the game does and names what made them', () => {
  const lines = [{ kind: 'explicit', text: 'a' }, { kind: 'implicit', text: 'b' }, { kind: 'explicit', text: 'c', desecrated: true }, { kind: 'rune', text: 'd' }]
  assert.deepEqual(lineGroups(item('Ring', { lines })).map((g) => [g.kind, g.lines.length]), [['rune', 1], ['implicit', 1], ['explicit', 2]])
  assert.deepEqual(lines.map(lineClass), ['explicit', 'implicit', 'desecrated', 'rune'])
  assert.equal(requires(item('Helmet', { req: { level: 80, int: 115, have: {} } })), 'Level 80, 115 Int')
  assert.equal(requires(item('Ring')), '')
})

test('the card stays in the window, beside the slot', () => {
  const win = { width: 760, height: 900 }
  const card = { width: 300, height: 260 }
  assert.deepEqual(cardPlace({ left: 20, right: 120, top: 100 }, card, win), { x: 128, y: 100 })
  assert.deepEqual(cardPlace({ left: 600, right: 700, top: 100 }, card, win), { x: 292, y: 100 })
  assert.equal(cardPlace({ left: 20, right: 120, top: 800 }, card, win).y, 632)
  // no room on either side: over the slot, still in the window
  assert.equal(cardPlace({ left: 150, right: 250, top: 10 }, card, { width: 400, height: 900 }).x, 92)
})
