import test from 'node:test'
import assert from 'node:assert/strict'
import { keptState, leaveAnswer, tabsToKeep } from '../src/lib/pageState.ts'
import { packUndo, unpackUndo } from '../public/craft/undo.mjs'

test('a page with nothing to keep leaves at once', () => {
  assert.deepEqual(leaveAnswer(null), { state: '', busy: false })
  assert.equal(keptState(''), null)
})

test('a busy page is not asked for its state', () => {
  let saved = 0
  assert.deepEqual(leaveAnswer({ busy: () => true, save: () => ++saved }), { state: '', busy: true })
  assert.equal(saved, 0)
})

test('what a page hands over reaches the next one', () => {
  const { state, busy } = leaveAnswer({ busy: () => false, save: () => ({ tab: 'loot', open: { 7: true }, picked: null }) })
  assert.equal(busy, false)
  assert.deepEqual(keptState(state), { tab: 'loot', open: { 7: true }, picked: null })
})

test('a state that cannot be written or read costs the page nothing', () => {
  const loop = {}
  loop.loop = loop
  assert.deepEqual(leaveAnswer({ save: () => loop }), { state: '', busy: false })
  assert.equal(keptState('{"half":'), null)
})

test("the market's open tab is kept with the search it shows", () => {
  const tabs = [{ id: 1, label: 'Bow', origin: 'a', saved: { item: 'Bow' } }, { id: 4, label: 'old', origin: 'b', saved: null }]
  const kept = tabsToKeep(tabs, 4, { label: 'Ring', saved: { item: 'Ring' } })
  assert.deepEqual(kept, [tabs[0], { id: 4, label: 'Ring', origin: 'b', saved: { item: 'Ring' } }])
  assert.equal(tabs[1].saved, null)
})

// A craft session of n currencies as the craft page records it.
function session(n, history = [], undo = [], name = 'orb') {
  for (let i = 0; i < n; i++) {
    undo.push({ item: { base: 'Bows', mods: [i] }, history: structuredClone(history), sessionStart: 's', activeOmens: { basic: [] } })
    history = [{ time: `${name}${i}`, label: name, before: { mods: [i] }, after: { mods: [i + 1] } }, ...history]
  }
  return { history, undo }
}

test('the undo steps come back as they were, written once', () => {
  const { history, undo } = session(60)
  const text = JSON.stringify(packUndo(undo, history))
  assert.ok(text.length < JSON.stringify(undo).length / 5, `${text.length} characters`)
  assert.deepEqual(unpackUndo(JSON.parse(text), JSON.parse(JSON.stringify(history))), undo)
})

test('a step from before a new session keeps its own history', () => {
  const first = session(3)
  first.undo.push({ item: { base: 'Bows', mods: [3] }, history: structuredClone(first.history), sessionStart: 's', activeOmens: {} })
  const second = session(4, [], first.undo, 'essence')
  const packed = JSON.parse(JSON.stringify(packUndo(second.undo, second.history)))
  assert.deepEqual(unpackUndo(packed, second.history), second.undo)
})

test('undo steps that do not fit the history are dropped', () => {
  const { history, undo } = session(5)
  const packed = packUndo(undo, history)
  assert.deepEqual(unpackUndo(packed, history.slice(3)), [])
  assert.deepEqual(unpackUndo('nothing', history), [])
  assert.deepEqual(unpackUndo([{ history: 0 }], history), [])
})
