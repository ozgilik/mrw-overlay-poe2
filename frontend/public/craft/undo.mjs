// The undo steps as handed from one craft page to the next. Every step holds
// the whole history as it was, which grows with the square of the steps; a
// step's history is nearly always the end of the next step's (each currency
// adds one entry to its front), so only its length is written then.
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

export function packUndo(undo, history) {
  return undo.map((step, i) => {
    const next = i + 1 < undo.length ? undo[i + 1].history : history;
    const n = step.history.length, end = next.slice(next.length - n);
    // Entries are never changed once written: the newest being the same,
    // so are all below it.
    if (next.length >= n && (n === 0 || same(end[0], step.history[0]))) return { ...step, history: n };
    return step;
  });
}

export function unpackUndo(steps, history) {
  if (!Array.isArray(steps) || !steps.every(s => s?.item && Array.isArray(s.item.mods))) return [];
  const out = [];
  let next = history;
  for (let i = steps.length - 1; i >= 0; i--) {
    const n = steps[i].history;
    if (typeof n === 'number' && n > next.length) return out;
    const own = typeof n === 'number' ? structuredClone(next.slice(next.length - n)) : n;
    if (!Array.isArray(own)) return out;
    out.unshift({ ...steps[i], history: own });
    next = own;
  }
  return out;
}
