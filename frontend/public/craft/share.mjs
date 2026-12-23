// A shareable craft starts from an empty Normal base and goes forward with
// currency alone, so what it shows is what the item took. Nothing on it is
// taken back: no undo, no edits by hand, no item from the game, and its one
// saved copy is always its last step.
//
// The page keeps { id, tries, text } beside the craft: id is also the saved
// copy's, tries counts the attempts given up on each base ("page|base name"),
// text is what the author wrote for sharing it: { name, description, notes },
// a note by its step, counted from 1. published is its id on the server once
// it is shared, game the game's version at its last step.

import { validGame } from './sharedoc.mjs';

const newId = () => `s${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
export const noText = () => ({ name: '', description: '', notes: {} });
export const newShare = (tries = {}, text = noText()) => ({ id: newId(), tries: { ...tries }, text });
export const attemptOf = (share, base) => (share.tries[base] || 0) + 1;
// Starting over after a step is the next attempt on that base. The notes were
// for the steps of the last one.
export const nextAttempt = (share, base) => newShare({ ...share.tries, [base]: attemptOf(share, base) }, { ...share.text, notes: {} });

export function parseShare(value) {
  if (!value || typeof value.id !== 'string' || !value.id) return null;
  const tries = Object.entries(value.tries || {}).filter(([, n]) => Number.isInteger(n) && n > 0);
  const line = text => typeof text === 'string' ? text : '';
  const notes = Object.entries(value.text?.notes || {}).filter(([step, text]) => /^\d+$/.test(step) && typeof text === 'string' && text);
  return { id: value.id, tries: Object.fromEntries(tries), text: { name: line(value.text?.name), description: line(value.text?.description), notes: Object.fromEntries(notes) },
    ...(typeof value.published === 'string' && /^[a-z2-7]{8,16}$/.test(value.published) ? { published: value.published } : {}),
    ...(validGame(value.game) ? { game: value.game } : {}) };
}

export const isBlank = item => item.rarity === 'Normal' && !item.mods.length &&
  !item.corrupted && !item.sanctified && !item.enchant && !item.catalyst && !item.reveal;

// Sockets and quality can still be raised once the craft is on, as in the
// game. An Artificer's Orb adds a socket up to the class's own number (most
// counts the one past it, which only an exceptional base or a Vaal Orb
// gives); its text names martial weapons, wands, staves and armour, so no
// sceptres.
export const artificersOrb = { id: 'artificers', name: "Artificer's Orb", icon: 'Art/2DItems/Currency/CurrencyAddEquipmentSocket.webp' };
export const orbSockets = (classId, most) => classId === 'sceptre' ? 0 : Math.max(0, most - 1);

// What a change to a shareable craft is: a 'step' (a currency was used, or
// the game's own part of one: a reveal, the Reforging Bench, a rune, quality),
// 'setup' (the empty base is being picked, before the first step), or ''
// when it is an edit by hand, which such a craft does not take.
export function changeKind(next, { steps, paid, op }) {
  if (paid || op) return 'step';
  return !steps && isBlank(next) ? 'setup' : '';
}
