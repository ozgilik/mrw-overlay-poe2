export function usageEntry(id, name, prices) {
  const row = prices.currency.find(r => r.api_id === id) || prices.currency.find(r => r.name === name);
  const value = row?.value_ex;
  return {id,name,quantity:1,unit_ex:Number.isFinite(value) && value >= 0 ? value : null,
    league:prices.league,price_at:prices.generated_at,source:prices.origin};
}

// What the player paid for the base, in Divine Orbs; null when not given.
export const baseCostOf = value => typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null;
// The currency's Exalted total with the base added at the current Divine
// price. base is null when there is no such price: it is then left out.
export function withBase(total, baseCost, divine) {
  if (baseCost === null) return { total, base: 0 };
  return divine === null ? { total, base: null } : { total: total + baseCost * divine, base: baseCost * divine };
}

export function summarize(history) {
  const rows = new Map(); let total = 0, unknown = 0;
  for (const entry of history) for (const usage of entry.usages || (entry.usage ? [entry.usage] : [])) {
    if (!usage) continue;
    const current = rows.get(usage.id) || {name:usage.name,quantity:0,cost_ex:0,unknown:0};
    current.quantity += usage.quantity;
    if (usage.unit_ex === null) { current.unknown += usage.quantity; unknown += usage.quantity; }
    else { const cost = usage.quantity*usage.unit_ex; current.cost_ex += cost; total += cost; }
    rows.set(usage.id,current);
  }
  return {rows:[...rows.values()],total,unknown};
}
