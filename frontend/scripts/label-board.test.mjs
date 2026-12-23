import test from 'node:test'
import assert from 'node:assert/strict'
import { boardLayout, gameUnit } from '../src/lib/labelBoard.ts'

// The Runeshape panel at 4K, Windows at 150%: rows 95 px apart.
const rows = (n, step = 95) => Array.from({ length: n }, (_, i) => 180 + i * step)
const at4k = (centres, extra = {}) => boardLayout({ centres, panelRight: 1008, gameW: 3840, gameH: 2160, dpr: 1.5, gap: 0.047, ...extra })
const near = (a, b) => assert.ok(Math.abs(a - b) < 1e-9, `${a} is not ${b}`)

test('the labels are sized by the game, not by what was read', () => {
  const board = at4k(rows(5))
  near(board.font, (2160 * 0.0125) / 1.5)
  near(board.left, (1008 + 2160 * 0.047) / 1.5)
  // The same panel in its other layout, rows 160 px apart: the same labels.
  const wide = at4k(rows(2, 160))
  assert.equal(wide.font, board.font)
  assert.equal(wide.left, board.left)
})

test('a smaller game gets smaller labels, down to a readable size', () => {
  const hd = boardLayout({ centres: [90, 137.5], panelRight: 504, gameW: 1920, gameH: 1080, dpr: 1, gap: 0.047 })
  near(hd.font, 13.5)
  near(hd.left, 504 + 1080 * 0.047)
  const small = boardLayout({ centres: [60, 92], panelRight: 336, gameW: 1280, gameH: 720, dpr: 1, gap: 0.047 })
  assert.equal(small.font, 12)
})

test('a window wider or narrower than 16:9 is sized by its 16:9 part', () => {
  assert.equal(gameUnit(5120, 1440), 1440)
  assert.equal(gameUnit(1600, 1200), 900)
  assert.equal(gameUnit(0, 1080), 1080)
})

test('a row is level with its row of the panel', () => {
  const board = at4k(rows(3))
  // From half a step above the first row to half a step below the last.
  near(board.top, (180 - 47.5) / 1.5)
  assert.deepEqual(board.heights, [95 / 1.5, 95 / 1.5, 95 / 1.5])
  // The middle of row 1 is the middle of the panel's second row.
  near(board.top + board.heights[0] * 1.5, 275 / 1.5)
})

test('rows of unequal heights meet halfway between their middles', () => {
  // Well of Souls options of one, three and two lines.
  const board = boardLayout({ centres: [400, 500, 640], panelRight: 900, gameW: 3840, gameH: 2160, dpr: 1, gap: 0.006 })
  assert.equal(board.top, 350)
  assert.deepEqual(board.heights, [100, 120, 140])
  near(board.font, 27)
})

test('a label never outgrows its row', () => {
  const tight = at4k([100, 140], { dpr: 1 })
  near(tight.font, 40 / 2.6)
})

test('a lone row gets a row of the usual height', () => {
  const board = at4k([300])
  near(board.top, (300 - 2160 * 0.022) / 1.5)
  assert.equal(board.heights.length, 1)
  near(board.heights[0], (2160 * 0.044) / 1.5)
  near(board.font, 18)
})

test('no rows or no game, no labels', () => {
  assert.equal(at4k([]), null)
  assert.equal(at4k(rows(2), { gameW: 0, gameH: 0 }), null)
})
