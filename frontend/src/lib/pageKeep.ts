import { Events } from '@wailsio/runtime'
import { AppService } from '../../bindings/poe2filter/internal/app'
import { keptState, leaveAnswer, type Keeper } from './pageState'

// A window that has been closed for a while is taken out of memory, page and
// all (pages.go). Its page is asked first, and what it hands over is given
// to the page made in its place, so the window opens as it was left.
let own = ''
let keeper: Keeper | null = null

export function followPageLeave(window: string) {
  own = window
  Events.On('page-leave', (event) => {
    if (event.data !== own) return
    const { state, busy } = leaveAnswer(keeper)
    AppService.LeavePage(own, state, busy)
  })
}

/** Has k answer for this page from now on, and gives what the page before
 *  this one left (null: nothing). */
export async function keepPage<T>(k: Keeper & { save: () => T }): Promise<T | null> {
  keeper = k
  return keptState<T>(await AppService.TakePage(own).catch(() => ''))
}
