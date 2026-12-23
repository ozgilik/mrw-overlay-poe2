import { t } from './i18n.mjs';
import { candidates, chooseWeighted, roll, removeMod, drawPools, overlaps, statShape } from './engine.mjs';
import { applicable } from './special.mjs';

// Forgemarks (Conquerors of Wraeclast). The currency is used on one affix of
// the player's choice, which gives way to a Forgemark: an unfinished modifier
// in the same slot. Reforging the item at the Reforging Bench finishes every
// Forgemark on it at once, and what comes out is Fractured:
//   Forgemark, Greater, Perfect   a new modifier of that side from the pool the
//                                 item normally rolls, by weight (Greater and
//                                 Perfect with a minimum modifier level)
//   Upgrading Forgemark           the marked modifier, one tier higher
//   Bloodmark                     one of the vial's own modifiers for the item
//                                 class, each equally likely; suffixes only,
//                                 one per item
// An item with a Fractured modifier takes no Forgemark. One placed before
// still opens, which is how a Fracturing Orb and Forgemarks meet on one item:
// mark, fracture, then reforge.
// The currencies and the Bloodmark modifiers come with craft-rules.json
// (specials with operation "forge", and "bloodmarks").

const names = { forgemark: 'Forgemark', greater: 'Greater Forgemark', perfect: 'Perfect Forgemark',
  upgrade: 'Upgrading Forgemark', bloodmark: 'Bloodmark' };
export const markName = rule => names[rule.mark] || names.forgemark;
export const isForgemark = mod => Boolean(mod?.forgemark);
export const forgemarks = item => item.mods.map((_, index) => index).filter(index => item.mods[index].forgemark);

// The Bloodmark modifiers of one data page, as rows like the page's own.
export function bloodRows(page, list = []) {
  return list.filter(row => row.pages.includes(page)).map(row => ({
    source_id: `bloodmark:${row.id}`, pool: 'bloodmark', affix: row.affix, name: row.name, families: row.families,
    tier: 1, required_ilvl: row.level, weight: 1, text: row.text, ranges: row.ranges, tags: [], spawn_tags: [], vials: row.vials,
  }));
}
export function withBloodmarks(dataset, list) {
  if (!dataset.mods.some(m => m.pool === 'bloodmark')) dataset.mods.push(...bloodRows(dataset.page, list));
  return dataset;
}
export const vialRows = (data, vial) => data.mods.filter(m => m.pool === 'bloodmark' && m.vials.includes(vial));

// Where a modifier's tier stands, the game shows the league's tag on a
// Forgemark and on every modifier the Reforging Bench opened (forged), a
// Bloodmark's or not. A pool that came with the data can name its own
// (tierLabel).
export const leagueTag = 'CoW';
export const tierTag = mod => mod.forgemark || mod.forged || mod.pool === 'bloodmark' ? leagueTag : mod.tierLabel || `T${mod.tier}`;

// The next tier of a modifier's line: same pool, side and family, one tier up.
export function nextTier(mod, data) {
  const shape = statShape(mod.text);
  const rows = data.mods.filter(r => r.pool === mod.pool && r.affix === mod.affix &&
    r.families[0] === mod.families[0] && r.tier === mod.tier - 1);
  return rows.find(r => statShape(r.text) === shape) || rows[0] || null;
}

// Why this affix cannot take the mark.
export function markReason(item, data, rule, index) {
  const mod = item.mods[index];
  if (!mod) return t('err.noMods');
  if (mod.forgemark) return t('err.forgeOnMark');
  if (mod.unrevealed) return t('err.forgeUnrevealed');
  if (rule.mark === 'bloodmark' && mod.affix !== 'Suffix') return t('err.forgeOnlySuffix');
  if (rule.mark === 'upgrade' && !nextTier(mod, data)) return t('err.forgeNoHigher');
  return '';
}
export const markable = (item, data, rule) => item.mods.map((_, index) => index).filter(index => !markReason(item, data, rule, index));

// Why the currency cannot be used on the item, whichever affix is picked.
export function forgeReason(item, data, rule) {
  if (item.reveal) return t('err.pendingReveal');
  if (item.sanctified) return t('err.sanctified');
  if (item.corrupted) return t('err.corrupted');
  if (!applicable(rule, data)) return t('err.notForClass');
  if (!rule.beforeRarity.includes(item.rarity)) return t('err.needRarity', rule.beforeRarity.join(' / '));
  if (rule.maxItemLevel && item.ilvl > rule.maxItemLevel) return t('err.maxIlvl', rule.maxItemLevel);
  if (rule.minItemLevel && item.ilvl < rule.minItemLevel) return t('err.needIlvl', rule.minItemLevel);
  if (item.mods.some(m => m.fractured)) return t('err.forgeFractured');
  if (rule.mark === 'bloodmark') {
    if (item.mods.some(m => m.forgemark?.mark === 'bloodmark')) return t('err.oneBloodmark');
    if (!vialRows(data, rule.vial).length) return t('err.notForClass');
  }
  if (markable(item, data, rule).length) return '';
  if (!item.mods.length) return t('err.noMods');
  return t(rule.mark === 'bloodmark' ? 'err.forgeNoSuffix' : rule.mark === 'upgrade' ? 'err.forgeNoHigher' : 'err.forgeNoMod');
}

export function applyMark(item, data, rule, index) {
  const reason = forgeReason(item, data, rule) || markReason(item, data, rule, index);
  if (reason) throw new Error(reason);
  const next = structuredClone(item), mod = next.mods[index], name = markName(rule);
  next.mods[index] = {
    source_id: `local-forgemark:${rule.mark}${rule.vial ? ':' + rule.vial : ''}`, pool: 'forgemark', affix: mod.affix, name,
    tier: '?', families: ['Forgemark'], required_ilvl: 1, text: name, ranges: [], values: [], unrevealed: true,
    forgemark: { mark: rule.mark, ...(rule.minimum ? { minimum: rule.minimum } : {}), ...(rule.vial ? { vial: rule.vial } : {}),
      ...(rule.mark === 'upgrade' ? { was: mod } : {}) },
  };
  return next;
}

// The rows the Forgemark at index can become, with the item as it stands
// (the other Forgemarks still hold their slots).
export function forgeRows(item, data, index) {
  const mod = item.mods[index], mark = mod.forgemark, rest = removeMod(item, index);
  if (mark.mark === 'upgrade') {
    const row = nextTier(mark.was, data);
    return row ? [row] : [];
  }
  if (mark.mark === 'bloodmark') {
    return vialRows(data, mark.vial).filter(m => m.affix === mod.affix && m.required_ilvl <= item.ilvl &&
      !rest.mods.some(other => overlaps(other, m)));
  }
  return candidates(rest, data, { pool: drawPools(item, 'forgemark'), minimum: mark.minimum || 1 }).filter(m => m.affix === mod.affix);
}

export function reforgeReason(item) {
  if (item.reveal) return t('err.pendingReveal');
  return forgemarks(item).length ? '' : t('err.noForgemark');
}

// Every Forgemark opens, one after the other: a modifier that came out
// leaves its family to none of the next ones.
export function reforge(item, data, random = Math.random) {
  const reason = reforgeReason(item);
  if (reason) throw new Error(reason);
  const next = structuredClone(item);
  for (const index of forgemarks(item)) {
    const rows = forgeRows(next, data, index);
    if (!rows.length) throw new Error(t('err.forgeNoPool'));
    const was = next.mods[index].forgemark.was;
    next.mods[index] = { ...roll(chooseWeighted(rows, random), random), fractured: true, forged: true,
      ...(was?.desecrated ? { desecrated: true } : {}), ...(was?.crafted ? { crafted: true } : {}) };
  }
  return next;
}
