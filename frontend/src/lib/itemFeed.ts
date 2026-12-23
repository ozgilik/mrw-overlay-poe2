// The price window's page is loaded when the first item is checked, so that
// item reaches it twice: the page asks for it while it loads, and the app
// sends it once the window is up. It must be taken (and searched) once, and
// an item checked while the page still loads must win over the one before.
export function itemFeed<T>(accept: (item: T) => void) {
  let loaded = false
  let early: { item: T } | null = null
  // The item taken at load, until the app has sent it as well.
  let twin = ''
  return {
    /** The page is loaded; item is the one the app held. */
    load(item: T) {
      loaded = true
      if (early) {
        accept(early.item)
        early = null
        return
      }
      twin = JSON.stringify(item)
      accept(item)
    },
    /** An item sent by the app. */
    sent(item: T) {
      if (!loaded) {
        early = { item }
        return
      }
      const same = twin !== '' && twin === JSON.stringify(item)
      twin = ''
      if (!same) accept(item)
    },
  }
}
