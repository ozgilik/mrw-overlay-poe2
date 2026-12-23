import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { amountOf, averageText, carryDocument, carryReason, draftOf, kindName, levelOf, newCarry, offerNames, perkOpen, priceText, servicesFirst, servicesWanted } from '../src/lib/carryBoard.ts'

const levels = [5, 20, 50, 150]
const draft = (over = {}) => ({ character: 'Yumruk', services: [{ id: 'xesht', amount: '3', currency: 'divine' }], style: {}, ...over })

test('prices and stars as the board shows them', () => {
  assert.equal(priceText({ id: 'x', amount: 2.5, currency: 'divine' }), '2.5 div')
  assert.equal(priceText({ id: 'x', amount: 40, currency: 'chaos' }), '40 chaos')
  assert.equal(priceText({ id: 'x', currency: 'vouch' }), '')
  assert.equal(averageText({ stars: 14, ratings: 3 }), '4.7')
  assert.equal(averageText({ stars: 0, ratings: 0 }), '')
})

test('vouches make levels, and levels open the look', () => {
  assert.deepEqual([0, 4, 5, 19, 20, 50, 149, 150, 900].map((v) => levelOf(v, levels).level), [0, 0, 1, 1, 2, 3, 3, 4, 4])
  assert.deepEqual([levelOf(3, levels).next, levelOf(20, levels).next, levelOf(150, levels).next], [5, 50, null])
  assert.deepEqual(['color', 'note', 'frame', 'title'].map((p) => perkOpen(p, 2)), [true, true, false, false])
})

test('the service looked for comes first, the rest keep their order', () => {
  const list = ['a', 'b', 'c'].map((id) => ({ id, currency: 'vouch' }))
  assert.deepEqual(servicesFirst(list, ['c']).map((s) => s.id), ['c', 'a', 'b'])
  assert.deepEqual(servicesFirst(list, []).map((s) => s.id), ['a', 'b', 'c'])
})

test('services are chosen by kind first', () => {
  const kinds = JSON.parse(readFileSync(new URL('../../internal/publiccarry/services.json', import.meta.url), 'utf8')).kinds
  assert.deepEqual(kinds.map((k) => k.id), ['ascendancy', 'boss', 'leveling', 'leecher'])
  assert.deepEqual(servicesWanted(kinds, '', ''), [])
  assert.deepEqual(servicesWanted(kinds, 'boss', 'xesht'), ['xesht'])
  assert.equal(servicesWanted(kinds, 'boss', '').length, 10)
  assert.equal(kindName(kinds[1], 'zh-Hant'), '首領')
  assert.equal(offerNames(kinds, 'tr')['campaign-act'], "Campaign'den bir Act")
  assert.equal(offerNames(kinds, 'tr').xesht, 'Xesht, We That Are One')
  // Named by the app's own language codes.
  const codes = [...readFileSync(new URL('../src/lib/i18n.svelte.ts', import.meta.url), 'utf8').match(/type Lang = (.*)/)[1].matchAll(/'([^']+)'/g)].map((m) => m[1])
  for (const kind of kinds) assert.deepEqual(Object.keys(kind.name).sort(), [...codes].sort(), kind.id)
  // A newer list may not have a name in this language yet.
  assert.equal(kindName({ id: 'x', name: { en: 'New' } }, 'ru'), 'New')
})

test('a price is typed with one decimal at most, comma or point', () => {
  assert.deepEqual(['3', '2,5', ' 0.5 ', '10000'].map(amountOf), [3, 2.5, 0.5, 10000])
  for (const bad of ['', '2.55', '-1', '3 div', '1e3', '.5']) assert.ok(Number.isNaN(amountOf(bad)), bad)
})

test('a card says what it still needs', () => {
  assert.equal(carryReason(draft()), '')
  assert.equal(carryReason(newCarry('Yumruk')), 'cb.needService')
  for (const character of ['', 'Two Words', 'x', '/exit', '@me']) assert.equal(carryReason(draft({ character })), 'cb.needCharacter', character)
  assert.equal(carryReason(draft({ character: 'Çelik_Yumruk' })), '')
  assert.equal(carryReason(draft({ services: [{ id: 'xesht', amount: '', currency: 'divine' }] })), 'cb.needPrice')
  assert.equal(carryReason(draft({ services: [{ id: 'xesht', amount: '0', currency: 'divine' }] })), 'cb.needPrice')
  assert.equal(carryReason(draft({ services: [{ id: 'xesht', amount: '', currency: 'vouch' }] })), '')
  assert.equal(carryReason(draft({ style: { note: '5 usd' } })), 'cb.noMoney')
})

test('a card goes to the server and back into the form the same', () => {
  const d = draft({ character: ' Yumruk ', services: [{ id: 'xesht', amount: '2,5', currency: 'divine' }, { id: 'campaign', amount: '9', currency: 'vouch' }], style: { color: 'gold', note: '  ' } })
  const doc = carryDocument(d)
  assert.deepEqual(doc.services, [{ id: 'xesht', amount: 2.5, currency: 'divine' }, { id: 'campaign', currency: 'vouch' }])
  assert.deepEqual([doc.character, doc.style.color, doc.style.note], ['Yumruk', 'gold', undefined])
  assert.deepEqual(draftOf({ ...doc }).services, [{ id: 'xesht', amount: '2.5', currency: 'divine' }, { id: 'campaign', amount: '', currency: 'vouch' }])
})

test('every look the server knows has a name in every language, and is drawn', () => {
  const go = readFileSync(new URL('../../internal/publiccarry/publiccarry.go', import.meta.url), 'utf8')
  const list = (name) => [...go.match(new RegExp(`${name} = \\[\\]string\\{([^}]*)\\}`))[1].matchAll(/"([a-z-]+)"/g)].map((m) => m[1])
  const card = readFileSync(new URL('../src/lib/CarryCard.svelte', import.meta.url), 'utf8')
  for (const [name, key] of [['Colors', 'color'], ['Frames', 'frame'], ['Titles', 'title']]) {
    const ids = list(name)
    assert.ok(ids.length >= 5, name)
    for (const id of ids) {
      for (const lang of ['en', 'tr', 'ru', 'zh']) {
        const text = readFileSync(new URL(`../src/lib/locales/${lang}.ts`, import.meta.url), 'utf8')
        assert.ok(text.includes(`'cb.${key}.${id}':`), `${lang}: ${key} ${id}`)
      }
      if (key !== 'title') assert.ok(card.includes(`.${key}-${id} {`), `${key} ${id} is not drawn`)
    }
  }
})
