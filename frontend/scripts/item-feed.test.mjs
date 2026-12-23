import test from 'node:test'
import assert from 'node:assert/strict'
import { itemFeed } from '../src/lib/itemFeed.ts'

const feed = () => {
  const taken = []
  return { taken, ...itemFeed((item) => taken.push(item.name)) }
}

test('the first item, sent before the page has loaded, is taken once', () => {
  const f = feed()
  f.sent({ name: 'Bow' })
  f.load({ name: 'Bow' })
  assert.deepEqual(f.taken, ['Bow'])
})

test('the first item, sent after the page has loaded, is taken once', () => {
  const f = feed()
  f.load({ name: 'Bow' })
  f.sent({ name: 'Bow' })
  assert.deepEqual(f.taken, ['Bow'])
})

test('an item checked while the page loads wins over the one before', () => {
  const f = feed()
  f.sent({ name: 'Bow' })
  f.sent({ name: 'Ring' })
  f.load({ name: 'Bow' })
  assert.deepEqual(f.taken, ['Ring'])
})

test('the same item checked again later is taken again', () => {
  const early = feed()
  early.sent({ name: 'Bow' })
  early.load({ name: 'Bow' })
  early.sent({ name: 'Bow' })
  assert.deepEqual(early.taken, ['Bow', 'Bow'])
  const late = feed()
  late.load({ name: 'Bow' })
  late.sent({ name: 'Bow' })
  late.sent({ name: 'Bow' })
  assert.deepEqual(late.taken, ['Bow', 'Bow'])
})
