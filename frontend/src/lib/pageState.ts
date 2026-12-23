// What a page hands over before its window is taken out of memory, and how
// the page made in its place reads it (pageKeep.ts carries it to and fro).
export type Keeper = {
  /** What the next page needs to open as this one was left. */
  save: () => unknown
  /** Something runs, or waits for an answer, that would be lost: ask again
   *  later. */
  busy?: () => boolean
}

/** The page's answer when it is asked to leave. */
export function leaveAnswer(keeper: Keeper | null): { state: string; busy: boolean } {
  if (!keeper) return { state: '', busy: false }
  if (keeper.busy?.()) return { state: '', busy: true }
  try {
    return { state: JSON.stringify(keeper.save() ?? null), busy: false }
  } catch {
    return { state: '', busy: false }
  }
}

/** What the page before left, or null. */
export function keptState<T>(text: string): T | null {
  try {
    return text ? (JSON.parse(text) as T) : null
  } catch {
    return null
  }
}

/** The market's search tabs as they stand: the open one holds its search in
 *  the page itself, the others in their tab. */
export function tabsToKeep<S, T extends { id: number; label: string; saved: S | null }>(tabs: T[], active: number, open: { label: string; saved: S }): T[] {
  return tabs.map((tab) => (tab.id === active ? { ...tab, ...open } : tab))
}
