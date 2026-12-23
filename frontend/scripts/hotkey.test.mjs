import test from 'node:test'
import assert from 'node:assert/strict'
import { clearsHotkey, keyName, recordedHotkey } from '../src/lib/hotkey.ts'

const press = (code, mods = {}) => ({ code, ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, repeat: false, isComposing: false, ...mods })

test('Backspace and Delete alone take a shortcut away', () => {
  assert.equal(clearsHotkey(press('Backspace')), true)
  assert.equal(clearsHotkey(press('Delete')), true)
  assert.equal(clearsHotkey(press('KeyE')), false)
})

test('with a modifier they are shortcuts like any other', () => {
  const event = press('Delete', { ctrlKey: true })
  assert.equal(clearsHotkey(event), false)
  assert.equal(recordedHotkey(event), 'Ctrl+Delete')
  assert.equal(recordedHotkey(press('Backspace')), null)
})

test('a text names the key, a dash for none, and the preset until the settings are known', () => {
  assert.equal(keyName('Alt+D', 'Alt+E'), 'Alt+D')
  assert.equal(keyName('', 'Alt+E'), '—')
  assert.equal(keyName(undefined, 'Alt+E'), 'Alt+E')
})
