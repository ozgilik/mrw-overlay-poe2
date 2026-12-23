import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { affixOffer, cleanText, draftReason, errorText, hasLink, isWaystone, itemSearch, modLine, newDraft, olderPatch, proofFigures, rollOf, withRoll } from '../src/lib/farmShare.ts'

const pack = 'explicit.stat_2017682521'
const tribute = { text: 'Deferring Favours at Ritual Altars in Map costs #% increased Tribute', min: -30, max: -20 }

test('a modifier reads as a player says it, with the least roll wanted', () => {
  assert.deepEqual(modLine({ stat: pack, min: 6 }, '#% increased Pack Size in Map'), { text: '#% increased Pack Size in Map', roll: '≥ 6' })
  assert.deepEqual(modLine({ stat: pack }, 'Map contains an additional Shrine'), { text: 'Map contains an additional Shrine', roll: '' })
  assert.deepEqual(modLine({ stat: pack, max: -25 }, tribute.text), { text: 'Deferring Favours at Ritual Altars in Map costs #% reduced Tribute', roll: '≥ 25' })
  assert.equal(modLine({ stat: pack, min: 5, max: 7 }, 'x').roll, '5–7')
  assert.equal(modLine({ stat: pack, max: 9 }, 'x').roll, '≤ 9')
  // A file from elsewhere may say null for "not given".
  assert.equal(modLine({ stat: pack, min: null, max: null }, 'x').roll, '')
})

test('a typed roll goes to the side of the stat it is better on', () => {
  const offer = affixOffer(tribute)
  assert.deepEqual([offer.text.includes('reduced'), offer.low, offer.high, offer.reduced], [true, 20, 30, true])
  assert.deepEqual(withRoll('s', '25', offer.reduced), { stat: 's', max: -25 })
  assert.deepEqual(withRoll('s', '2,5', false), { stat: 's', min: 2.5 })
  assert.deepEqual(withRoll('s', '', false), { stat: 's' })
  assert.deepEqual(withRoll('s', 'much', true), { stat: 's' })
  for (const [typed, reduced] of [['25', true], ['6', false], ['', false]]) assert.equal(rollOf(withRoll('s', typed, reduced)), typed)
})

const session = { start: 1766480000, maps: 20, read: 20, seconds: 7200, value_ex: 480, cost_ex: 60, divine_ex: 30, exp: 1000, exp_maps: 20, gold: 900, gold_maps: 15 }

test('a session comes to its net by map and by hour', () => {
  // 480 / 20 - 60 / 20 = 21 a map; (480 - 60) / 2 h = 210 an hour
  const f = proofFigures(session)
  assert.deepEqual([f.perMap, f.perHour, f.expPerHour, f.goldPerMap, f.enough, f.unread], [21, 210, 500, 60, true, 0])
})

test('what a session cannot tell is not told', () => {
  const few = proofFigures({ ...session, maps: 9, read: 9, exp_maps: 9, gold_maps: 9 })
  assert.deepEqual([few.perMap, few.perHour, few.expPerHour, few.goldPerMap, few.enough], [null, null, null, null, false])
  assert.equal(proofFigures({ ...session, maps: 60, read: 9 }).perMap, null)
  assert.equal(proofFigures({ ...session, seconds: 0 }).perHour, null)
  assert.equal(proofFigures({ ...session, seconds: 0 }).perMap, 21)
  // The hours cover every map, so experience read in some says too little.
  assert.equal(proofFigures({ ...session, exp_maps: 12 }).expPerHour, null)
  // Without a cost the loot is the net; a loss stays one.
  assert.equal(proofFigures({ ...session, cost_ex: undefined }).perMap, 24)
  assert.equal(proofFigures({ ...session, cost_ex: 1000 }).perHour, -260)
})

test('maps whose loot was not read do not count as empty ones', () => {
  // 71 of 161 maps read: 23300 / 71 = 328 a map, not 23300 / 161 = 145; the
  // cost was paid for all of them.
  const p = { start: 1, maps: 161, read: 71, seconds: 47560, value_ex: 23300 }
  const f = proofFigures(p)
  assert.equal(Math.round(f.perMap), 328)
  assert.deepEqual([f.perHour, f.unread], [null, 90])
  assert.equal(Math.round(proofFigures({ ...p, cost_ex: 1610 }).perMap), 318)
  // A map or two missed leave the hour nearly right.
  const near = proofFigures({ ...session, read: 18 })
  assert.deepEqual([near.perHour, near.unread], [210, 0])
})

test('a tablet is searched by its base and what it should have', () => {
  const q = itemSearch({ base: 'Breach Tablet', mods: [{ stat: pack, min: 6 }, { stat: 'explicit.stat_1', max: -25 }] }).query
  assert.equal(q.baseType, 'Breach Tablet')
  assert.equal(q.rarity, undefined)
  assert.deepEqual(q.groups[0].stats, [{ id: pack, min: 6, max: undefined }, { id: 'explicit.stat_1', min: undefined, max: -25 }])
  assert.deepEqual(q.filters, [])
  const unique = itemSearch({ base: 'Ritual Tablet', name: 'Freedom of Faith' })
  assert.deepEqual([unique.name, unique.query.name, unique.query.rarity], ['Freedom of Faith', 'Freedom of Faith', 'unique'])
})

test("a waystone's totals are the trade site's own filters", () => {
  const q = itemSearch({ base: 'Waystone (Tier 15)', mods: [{ stat: 'filter.map_packsize', min: 30 }, { stat: pack, min: 2 }] }).query
  assert.deepEqual(q.filters, [{ group: 'map_filters', id: 'map_packsize', min: 30, max: undefined }])
  assert.deepEqual(q.groups[0].stats.map((s) => s.id), [pack])
  assert.deepEqual([isWaystone('Waystone (Tier 15)'), isWaystone('Breach Tablet')], [true, false])
})

test('a draft says what it still needs', () => {
  const d = (over) => draftReason({ ...newDraft(), name: 'Breach', tags: ['breach'], description: 'Three towers.', ...over })
  assert.equal(d({}), '')
  assert.equal(d({ name: ' ' }), 'fs.needName')
  assert.equal(d({ tags: [] }), 'fs.needTag')
  assert.equal(d({ description: ' \n ' }), 'fs.needContent')
  assert.equal(d({ description: '', items: [{ base: 'Breach Tablet' }] }), '')
  // A session is proof of a farm, not the farm.
  assert.equal(d({ description: '', proof: session }), 'fs.needContent')
  assert.equal(d({ description: 'join\ndiscord.gg/x' }), 'fs.noLinks')
  assert.equal(d({ description: 'a'.repeat(1501) }), 'fs.tooLong')
  assert.equal(d({ description: 'a' + '\n'.repeat(60) + 'b' }), 'fs.tooLong')
  assert.equal(hasLink('T1.5 is fine, 2.5 div'), false)
})

test('text is sent without control characters, line breaks kept', () => {
  assert.equal(cleanText(' one\r\ntwo\tthree\u0007 \n\nfour '), 'one\ntwo three  \n\nfour')
})

test('an older patch is older, a hotfix is not', () => {
  assert.equal(olderPatch('0.5.5h', '1.0.0c'), true)
  assert.equal(olderPatch('1.0.0', '1.0.0c'), false)
  assert.equal(olderPatch('1.0.0c', '1.0.10'), true)
  assert.equal(olderPatch('1.1.0', '1.0.0'), false)
  assert.equal(olderPatch('', '1.0.0'), false)
  assert.equal(olderPatch('1.0.0', ''), false)
})

test('an error is shown without its wrapping', () => {
  assert.equal(errorText(new Error('RuntimeError: no tablet')), 'no tablet')
  assert.equal(errorText('plain'), 'plain')
})

test('every tag the app offers has a name in every language', () => {
  const go = readFileSync(new URL('../../internal/publicfarm/publicfarm.go', import.meta.url), 'utf8')
  const tags = [...go.match(/var Tags = \[\]string\{([\s\S]*?)\n\}/)[1].matchAll(/"([a-z-]+)"/g)].map((m) => m[1])
  assert.ok(tags.length > 10)
  for (const lang of ['en', 'tr', 'ru', 'zh']) {
    const text = readFileSync(new URL(`../src/lib/locales/${lang}.ts`, import.meta.url), 'utf8')
    for (const tag of tags) assert.ok(text.includes(`'fs.tag.${tag}':`), `${lang}: ${tag}`)
  }
})
