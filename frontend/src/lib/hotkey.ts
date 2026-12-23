/** Backspace or Delete alone takes the shortcut away. */
export function clearsHotkey(event: Pick<KeyboardEvent, 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey'>): boolean {
  return (event.code === 'Backspace' || event.code === 'Delete') && !event.ctrlKey && !event.altKey && !event.shiftKey && !event.metaKey
}

/** A shortcut as a text names it: a dash for none, preset while the settings
 *  are not known yet. */
export function keyName(key: string | undefined, preset: string): string {
  return key === undefined ? preset : key || '—'
}

export function recordedHotkey(event: Pick<KeyboardEvent, 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey' | 'repeat' | 'isComposing'>): string | null {
  if (event.repeat || event.isComposing) return null
  const modifiers = [event.ctrlKey && 'Ctrl', event.altKey && 'Alt', event.shiftKey && 'Shift', event.metaKey && 'Super'].filter(Boolean)
  let key = ''
  if (/^Key[A-Z]$/.test(event.code)) key = event.code.slice(3)
  else if (/^Digit[0-9]$/.test(event.code)) key = event.code.slice(5)
  else if (/^F([1-9]|1[0-9]|2[0-4])$/.test(event.code)) key = event.code
  else key = ({ Space: 'Space', ArrowUp: 'Up', ArrowDown: 'Down', ArrowLeft: 'Left', ArrowRight: 'Right', Home: 'Home', End: 'End', PageUp: 'Prior', PageDown: 'Next', Insert: 'Insert', Delete: 'Delete', Backspace: 'Back', Enter: 'Return' } as Record<string, string>)[event.code] ?? ''
  if (!key || (!modifiers.length && !key.startsWith('F'))) return null
  return [...modifiers, key].join('+')
}
