// How a modifier reads on an item card, for the craft and for the viewer.
import { t } from './i18n.mjs';
import { isCrafted, isDesecrated } from './engine.mjs';

// "99(92-100)%": the roll with its range, as the game's advanced copy shows it.
export function rolledWithRange(mod) {
  let i = 0;
  return mod.text.replace(/\((-?\d+(?:\.\d+)?)[—–](-?\d+(?:\.\d+)?)\)/g, (all, min, max) => {
    const value = mod.values?.[i++];
    return value === undefined ? all : min === max ? String(value) : `${value}(${min}-${max})`;
  }).replace(/<br\s*\/?\s*>/gi, '\n');
}

// A Forgemark's line on the item: its kind, and what it holds until it opens.
export const vialName = vial => vial ? vial[0].toUpperCase() + vial.slice(1) : '';
export function forgeLabel(mod) {
  const mark = mod.forgemark;
  if (mark.mark === 'upgrade') return `${mod.name} · ${rolledWithRange(mark.was)}`;
  if (mark.mark === 'bloodmark') return `${mod.name} · ${vialName(mark.vial)}`;
  return mod.name + (mark.minimum ? t('forge.minShort', mark.minimum) : '');
}

// The class names that colour a modifier's line.
export function modClasses(mod) {
  const kind = mod.forgemark ? 'forgemark' : mod.unrevealed ? 'unrevealed' : mod.fractured ? 'fractured' : isCrafted(mod) ? 'crafted' : isDesecrated(mod) ? 'desecrated' : 'explicit';
  return `${kind}${isDesecrated(mod) && kind !== 'desecrated' ? ' desecrated-bg' : ''}`;
}
