// The carriers' board as its pages work with it: prices, stars, and what a
// card's vouches have opened. The app checks a card again before it is sent
// (internal/publiccarry).
import type { Document, Kind, Listing, Offer, Service, Style } from '../../bindings/poe2filter/internal/publiccarry/models'

export const LIMITS = { services: 12, note: 80, amount: 10000 }

/** Carried for the stars alone, in place of a price. */
export const VOUCH = 'vouch'

const SHORT: Record<string, string> = { divine: 'div', exalted: 'ex', chaos: 'chaos' }
export const CURRENCY: Record<string, string> = { divine: 'Divine', exalted: 'Exalted', chaos: 'Chaos' }

/** A price as the lists show it ("2.5 div"); '' for one paid with a vouch. */
export function priceText(s: Service): string {
  return s.currency === VOUCH ? '' : `${s.amount ?? 0} ${SHORT[s.currency] ?? s.currency}`
}

/** The average of a card's stars with one decimal ('' while it has none). */
export function averageText(l: Pick<Listing, 'stars' | 'ratings'>): string {
  return l.ratings > 0 ? (l.stars / l.ratings).toFixed(1) : ''
}

/** How many levels so many vouches make, and what the next one takes. */
export function levelOf(vouches: number, levels: number[]): { level: number; next: number | null } {
  const level = levels.filter((need) => vouches >= need).length
  return { level, next: levels[level] ?? null }
}

// The part of the look each level opens, in the order of the levels.
export const PERKS = ['color', 'note', 'frame', 'title'] as const
export type Perk = (typeof PERKS)[number]

export function perkOpen(perk: Perk, level: number): boolean {
  return level > PERKS.indexOf(perk)
}

/** A card's services with the ones looked for first. */
export function servicesFirst(services: Service[], wanted: string[]): Service[] {
  return [...services].sort((a, b) => Number(wanted.includes(b.id)) - Number(wanted.includes(a.id)))
}

// The list of services is data that can be newer than the app: a name it has
// not in a language is the English one.
export function kindName(kind: Kind, lang: string): string {
  return kind.name?.[lang] || kind.name?.en || kind.id
}

export function offerLabel(offer: Offer, lang: string): string {
  return offer.local?.[lang] || offer.name
}

/** Every service's name by its id. */
export function offerNames(kinds: Kind[], lang: string): Record<string, string> {
  return Object.fromEntries(kinds.flatMap((k) => (k.services ?? []).map((s) => [s.id, offerLabel(s, lang)])))
}

/** What a search asks for: the service chosen, else all of its kind. */
export function servicesWanted(kinds: Kind[], kind: string, service: string): string[] {
  if (service) return [service]
  return (kinds.find((k) => k.id === kind)?.services ?? []).map((s) => s.id)
}

export type CarryDraft = { character: string; services: { id: string; amount: string; currency: string }[]; style: Style }

export function newCarry(character = ''): CarryDraft {
  return { character, services: [], style: {} }
}

export function draftOf(card: Listing): CarryDraft {
  return {
    character: card.character,
    services: (card.services ?? []).map((s) => ({ id: s.id, amount: s.amount ? String(s.amount) : '', currency: s.currency })),
    style: { ...card.style },
  }
}

/** A typed price with one decimal at most (NaN when it is none). */
export function amountOf(typed: string): number {
  const text = typed.trim().replace(',', '.')
  return /^\d+(\.\d)?$/.test(text) ? Number(text) : NaN
}

// Services are paid for in the game only; the server refuses these words too.
const moneyRE = /[$€£₺₽¥]|\b(?:usd|eur|gbp|usdt|btc|crypto|paypal|rmt|real money|cash)\b/i

/** Why a card cannot be published yet, as a wording's key ('' when it can). */
export function carryReason(d: CarryDraft): string {
  if (!/^[\p{L}\p{N}_]{2,30}$/u.test(d.character.trim())) return 'cb.needCharacter'
  if (!d.services.length) return 'cb.needService'
  for (const s of d.services) {
    const amount = amountOf(s.amount)
    if (s.currency !== VOUCH && !(amount >= 0.1 && amount <= LIMITS.amount)) return 'cb.needPrice'
  }
  if (moneyRE.test(d.style.note ?? '')) return 'cb.noMoney'
  return ''
}

export function carryDocument(d: CarryDraft): Document {
  return {
    format: 1,
    league: '',
    character: d.character.trim(),
    services: d.services.map((s) => (s.currency === VOUCH ? { id: s.id, currency: VOUCH } : { id: s.id, amount: amountOf(s.amount), currency: s.currency })),
    style: { ...d.style, note: d.style.note?.trim() || undefined },
  }
}
