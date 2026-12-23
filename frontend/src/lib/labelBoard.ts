// Where a column of labels goes beside a panel of the game: right of the
// panel, a row for each row of the panel, the label in its middle and so level
// with the panel's text.
//
// Sizes follow the game's own: it draws its panels to the height of its
// window, so a label's font and its distance from the panel are shares of that
// height. They do not follow the height of the text as it was read, which
// changes from one read of the same panel to the next.

export interface BoardInput {
  /** The middle of each row's text, top to bottom, physical pixels. */
  centres: number[]
  /** Where the panel's text ends on the right, physical pixels. */
  panelRight: number
  /** The game's client area, physical pixels. */
  gameW: number
  gameH: number
  /** Physical pixels to a CSS pixel. */
  dpr: number
  /** The room between panelRight and the labels, in heights of the game. */
  gap: number
}

/** The column in CSS pixels: its corner, its font size and each row's height. */
export interface Board {
  left: number
  top: number
  font: number
  heights: number[]
}

/** The labels' font in heights of the game: 27 px at 2160, where the game's
 *  own reward text has capitals 29 px tall. */
const FONT = 0.0125
/** The least the labels' font goes down to, CSS pixels. */
const MIN_FONT = 12
/** A label's height in font sizes (the plate's, in ExpeditionApp), and a little air. */
const ROW_EMS = 2.6
/** Half the height of a lone row's row, in heights of the game (the
 *  Runeshape panel's rows lie 0.044 apart). */
const ALONE = 0.022

/**
 * The height the game sizes its interface by: its window's, or what a 16:9
 * picture of the window's width would have when the window is narrower.
 */
export function gameUnit(gameW: number, gameH: number): number {
  return gameW > 0 ? Math.min(gameH, (gameW * 9) / 16) : gameH
}

export function boardLayout({ centres, panelRight, gameW, gameH, dpr, gap }: BoardInput): Board | null {
  const unit = gameUnit(gameW, gameH)
  if (!centres.length || !(dpr > 0) || !(unit > 0)) return null
  // A row reaches halfway to the rows above and below it; the first and the
  // last reach as far outwards as inwards.
  const steps = centres.slice(1).map((c, i) => c - centres[i])
  const alone = unit * ALONE
  const edges = [centres[0] - (steps.length ? steps[0] / 2 : alone)]
  for (let i = 0; i < steps.length; i++) edges.push(centres[i] + steps[i] / 2)
  edges.push(centres[centres.length - 1] + (steps.length ? steps[steps.length - 1] / 2 : alone))
  const heights = edges.slice(1).map((e, i) => Math.max(0, e - edges[i]) / dpr)
  // A label never outgrows its row.
  const font = Math.min((unit * FONT) / dpr, Math.min(...heights) / ROW_EMS)
  return {
    left: (panelRight + unit * gap) / dpr,
    top: edges[0] / dpr,
    font: Math.max(MIN_FONT, font),
    heights,
  }
}
