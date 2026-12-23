// A shared craft as it travels: the base it started from and, step by step,
// what was used and the item after it. No sentences of the author's language,
// no times and no prices: the reader's app names the currencies, finds the
// modifiers in its own data (steps.mjs) and prices them itself. The author's
// own words are the name, the description and a note per step.
//
// internal/publiccraft is the same format on the Go side: it checks every
// document the server takes in and the app gets back.
import { recordMod, restoreMod } from './steps.mjs';
import { modChanges } from './changes.mjs';

export const docFormat = 1;
export const limits = Object.freeze({ name: 40, description: 300, note: 200, steps: 1000, bytes: 512 << 10 });

// Why a text cannot be shared: 'long', 'link' or ''. Line breaks and control
// characters are taken out instead (cleanText).
const linkRE = /:\/\/|www\.|\b[\w-]+\.(?:com|net|org|gg|io|me|ru|cn|tv|co|xyz|shop|store|link|site|online)\b/i;
export const cleanText = text => String(text ?? '').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]+/g, ' ').trim();
export function textReason(text, max) {
  if ([...text].length > max) return 'long';
  return linkRE.test(text) ? 'link' : '';
}

const flags = ['desecrated', 'fractured', 'crafted', 'unrevealed', 'forged'];
function modOut(record) {
  const out = { id: record.source_id, pool: record.pool, side: record.affix };
  if (Number.isInteger(record.tier)) out.tier = record.tier;
  if (record.values?.length) out.values = record.values;
  if (record.level) out.level = record.level;
  for (const flag of flags) if (record[flag]) out[flag] = true;
  if (record.forgemark) {
    const { mark, minimum, vial, was } = record.forgemark;
    out.forgemark = { mark, ...(minimum ? { minimum } : {}), ...(vial ? { vial } : {}), ...(was ? { was: modOut(was) } : {}) };
  }
  return out;
}
function modIn(mod) {
  const record = { source_id: mod.id, pool: mod.pool, affix: mod.side, tier: mod.tier ?? '?', values: mod.values || [] };
  if (mod.level) record.level = mod.level;
  for (const flag of flags) record[flag] = Boolean(mod[flag]);
  if (mod.forgemark) record.forgemark = { ...mod.forgemark, ...(mod.forgemark.was ? { was: modIn(mod.forgemark.was) } : {}) };
  return record;
}

// The item of a step: what app.mjs' snapshot kept of it, in the shared names.
function itemOut(after) {
  const runes = after.runes ? after.runes.split(',') : [];
  const [catalyst, catalystQuality] = (after.catalyst || '').split(':');
  return {
    rarity: after.rarity,
    ...(after.quality ? { quality: after.quality } : {}),
    ...(after.sockets ? { sockets: after.sockets } : {}),
    ...(runes.some(Boolean) ? { runes } : {}),
    ...(catalyst ? { catalyst: { id: catalyst, quality: Number(catalystQuality) || 0 } } : {}),
    ...(after.corrupted ? { corrupted: true } : {}), ...(after.sanctified ? { sanctified: true } : {}),
    ...(after.enchant ? { enchant: modOut(after.enchant) } : {}),
    ...(after.reveal ? { reveal: { choices: after.reveal.choices.map(modOut), ...(after.reveal.echo ? { echo: true } : {}), ...(after.reveal.rerolled ? { rerolled: true } : {}) } } : {}),
    ...(after.mods.length ? { mods: after.mods.map(modOut) } : {}),
  };
}

// buildDoc makes the document of a shareable craft. history is the page's,
// newest first; notes are by step, counted from 1. game is the game's version
// when it was crafted, built the time of the craft data.
export function buildDoc({ item, history, baseCost = null }, { baseName, attempt = 1, game = '', built = '', notes = {} }) {
  const steps = [...history].reverse(), start = steps[0].before;
  return {
    format: docFormat, game, data: built, page: item.base, base: baseName,
    start: { ilvl: start.ilvl, quality: start.quality || 0, sockets: start.sockets || 0 },
    attempt, ...(baseCost === null ? {} : { base_cost: baseCost }),
    steps: steps.map((step, i) => {
      const note = cleanText(notes[i + 1]);
      return {
        ...(step.op ? { op: step.op } : {}),
        ...(step.usages.length ? { use: step.usages.map(u => ({ id: u.id, n: u.quantity })) } : {}),
        ...(note ? { note } : {}), item: itemOut(step.after),
      };
    }),
  };
}

// readItem gives one item of a document back, for the reader's own data of
// the class. A modifier the data does not have (another game version) is kept
// in its place and marked missing.
export function readItem(item, data, { page, base, ilvl }) {
  const mod = m => {
    const record = modIn(m), found = restoreMod(record, data);
    return found || { ...record, name: '', text: '', families: [], ranges: [], required_ilvl: 0, missing: true };
  };
  return {
    base: page, baseName: base, ilvl, rarity: item.rarity, quality: item.quality || 0, sockets: item.sockets || 0, runes: item.runes || [],
    ...(item.catalyst ? { catalyst: item.catalyst } : {}),
    ...(item.corrupted ? { corrupted: true } : {}), ...(item.sanctified ? { sanctified: true } : {}),
    ...(item.enchant ? { enchant: mod(item.enchant) } : {}),
    ...(item.reveal ? { reveal: { ...item.reveal, choices: item.reveal.choices.map(mod) } } : {}),
    mods: (item.mods || []).map(mod),
  };
}

// readDoc gives every item of a craft: states[0] is the empty base, states[n]
// the item after step n.
export function readDoc(doc, data) {
  const state = item => readItem(item, data, { page: doc.page, base: doc.base, ilvl: doc.start.ilvl });
  return {
    states: [state({ rarity: 'Normal', quality: doc.start.quality, sockets: doc.start.sockets }), ...doc.steps.map(step => state(step.item))],
    steps: doc.steps.map(step => ({ op: step.op || '', use: step.use || [], note: step.note || '' })),
    attempt: doc.attempt, baseCost: doc.base_cost ?? null, game: doc.game || '',
  };
}

// A game version without the letter of its hotfix; whether one is of an
// earlier patch than another ("1.0.0c" is not earlier than "1.0.0").
export const validGame = game => typeof game === 'string' && /^\d{1,3}\.\d{1,3}\.\d{1,3}[a-z]?$/.test(game);
export const patchOf = game => game.replace(/[a-z]$/, '');
export function olderPatch(game, now) {
  if (!validGame(game) || !validGame(now)) return false;
  const a = patchOf(game).split('.').map(Number), b = patchOf(now).split('.').map(Number), at = a.findIndex((n, i) => n !== b[i]);
  return at >= 0 && a[at] < b[at];
}

// Steps in a row that used the same currency are one line ("17 × Chaos Orb"),
// unless one of them has a note of its own. first and last count from 1.
const useKey = step => step.op || !step.use.length ? '' : step.use.map(u => u.id).join('+');
export function groupSteps(steps) {
  const groups = [];
  steps.forEach((step, i) => {
    const last = groups.at(-1), key = step.note ? '' : useKey(step);
    if (last && key && last.key === key) last.last = i + 1;
    else groups.push({ key, first: i + 1, last: i + 1 });
  });
  return groups;
}

// What the steps from first to last changed, taken together.
export const changesOver = (view, first, last) =>
  modChanges(view.states[first - 1], view.states[last], { removed: true });

// How many of each currency the steps used: [{ id, n }], in order of first use.
export function usedOver(steps) {
  const sums = new Map();
  for (const step of steps) for (const { id, n } of step.use) sums.set(id, (sums.get(id) || 0) + n);
  return [...sums].map(([id, n]) => ({ id, n }));
}
