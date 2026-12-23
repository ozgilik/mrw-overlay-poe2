// The item as the step list keeps it: which modifiers it had, with what rolls
// and marks. No texts: those come from the item class's data again
// (restoreMod), in the language of whoever looks at the step.
import { markName } from './forgemark.mjs';

// A fixed skill level has no roll; corruption and Sanctify change the number
// in its text, so the number is kept.
const levelRE = /^\+(\d+)( to Level of all(?: [^\n]+)? Skills)$/;
const levelOf = mod => !mod.ranges?.length && levelRE.exec(mod.text || '');

export function recordMod(mod) {
  const level = levelOf(mod);
  return {
    source_id: mod.source_id, pool: mod.pool, affix: mod.affix, tier: mod.tier, values: mod.values,
    desecrated: Boolean(mod.desecrated), fractured: Boolean(mod.fractured), crafted: Boolean(mod.crafted),
    ...(level ? { level: Number(level[1]) } : {}),
    ...(mod.unrevealed ? { unrevealed: true } : {}), ...(mod.forged ? { forged: true } : {}),
    ...(mod.forgemark ? { forgemark: { ...mod.forgemark, ...(mod.forgemark.was ? { was: recordMod(mod.forgemark.was) } : {}) } } : {}),
  };
}

// What an item has besides its modifiers; only what is there is written.
export const recordMarks = item => ({
  ...(item.corrupted ? { corrupted: true } : {}),
  ...(item.sanctified ? { sanctified: true } : {}),
  ...(item.enchant ? { enchant: recordMod(item.enchant) } : {}),
  ...(item.reveal ? { reveal: { choices: item.reveal.choices.map(recordMod), echo: Boolean(item.reveal.echo), rerolled: Boolean(item.reveal.rerolled) } } : {}),
});

// restoreMod gives a recorded modifier its texts back from its class's data;
// null when the data does not have it (another game version).
export function restoreMod(record, data) {
  const { level, ...own } = record;
  if (record.forgemark) {
    const name = markName(record.forgemark), was = record.forgemark.was && restoreMod(record.forgemark.was, data);
    return { ...own, name, text: name, families: ['Forgemark'], required_ilvl: 1, ranges: [],
      forgemark: { ...record.forgemark, ...(was ? { was } : {}) } };
  }
  if (record.unrevealed) {
    return { ...own, name: 'Unrevealed', text: 'Unrevealed Desecrated modifier', families: ['Unrevealed'], required_ilvl: 1, ranges: [] };
  }
  const row = data.mods.find(m => m.source_id === record.source_id && m.pool === record.pool);
  if (!row) return null;
  return { ...row, ...own, ...(level && levelOf(row) ? { text: row.text.replace(levelRE, `+${level}$2`) } : {}) };
}
