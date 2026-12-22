import { addDays, differenceInCalendarDays, format, parseISO } from 'date-fns'
import type { OnCallClash, OnCallDay, OnCallSchedule, Pic, Turn } from '../../lib/oncall'

export const PICS: Pic[] = [1, 2, 3, 4, 5]

export const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : /sh$/.test(noun) ? 'es' : 's'}`

// parseISO reads a plain day as local midnight, so formatting it gives the same
// day in every time zone.

export const formatDay = (day: string, pattern = 'MMM d') => format(parseISO(day), pattern)

/** "Dec 7", "Dec 7–9" or "Dec 31–Jan 2". */
export function formatSpan(from: string, to: string): string {
  if (from === to) return formatDay(from)
  return `${formatDay(from)}–${formatDay(to, from.slice(0, 7) === to.slice(0, 7) ? 'd' : 'MMM d')}`
}

/** A moment as the clock shows it in the bureau's time zone, for format(). */
export const inZone = (iso: string, tz: string) => parseISO(new Date(iso).toLocaleString('sv-SE', { timeZone: tz }))

export const nextDay = (day: string, n = 1) => format(addDays(parseISO(day), n), 'yyyy-MM-dd')
export const daysBetween = (from: string, to: string) => differenceInCalendarDays(parseISO(to), parseISO(from))

/** Splits a sorted list where the days don't follow each other or `same` says so. */
function runs<T>(list: T[], day: (x: T) => string, same: (a: T, b: T) => boolean = () => true): T[][] {
  const out: T[][] = []
  for (const x of list) {
    const last = out.at(-1)?.at(-1)
    if (last && nextDay(day(last)) === day(x) && same(last, x)) out.at(-1)!.push(x)
    else out.push([x])
  }
  return out
}

/** "Dec 7–9", or "Dec 7, Dec 9" if days in between are missing. */
export const formatDays = (days: string[]) =>
  runs(days, (d) => d)
    .map((r) => formatSpan(r[0], r.at(-1)!))
    .join(', ')

/** "Mon–Wed"; nothing if days in between are missing. */
export function formatWeekdays(days: string[]): string {
  const [from, to] = [days[0], days.at(-1)!]
  if (from === to) return formatDay(from, 'EEE')
  return daysBetween(from, to) === days.length - 1 ? `${formatDay(from, 'EEE')}–${formatDay(to, 'EEE')}` : ''
}

/** One row of the table: a turn and what the table needs to know about it. */
export interface TurnRow extends Turn {
  /** Every day of the turn, in order. */
  days: string[]
  /** Days nobody planned between the turns before and this one. */
  gap: { from: string; to: string; days: number } | null
}

export interface Round {
  turns: TurnRow[]
  start: string
  end: string
  /** The team of each place: its id, 'mixed' if it differs between turns, or null if there is none to name. */
  teams: Record<Pic, string | null>
}

/** The team all these days have in common. */
function commonTeam(days: OnCallDay[]): string | null {
  const ids = new Set(days.map((d) => d.workspace_id))
  if (ids.size <= 1) return days[0]?.workspace_id ?? null
  ids.delete(null)
  return ids.size > 1 ? 'mixed' : null
}

/** A round is a run of turns whose PIC1 comes from the same team. */
export function groupRounds(turns: Turn[]): Round[] {
  const rounds: TurnRow[][] = []
  let team: string | null = null
  let end = '' // the last day planned so far
  for (const t of turns) {
    const days = [...new Set(PICS.flatMap((p) => t.pics[p].map((d) => d.day)))].sort()
    const missing = end ? daysBetween(end, t.start) - 1 : 0
    const row: TurnRow = { ...t, days, gap: missing > 0 ? { from: nextDay(end), to: nextDay(t.start, -1), days: missing } : null }
    if (t.end > end) end = t.end
    const first = commonTeam(t.pics[1])
    if (!rounds.length || first !== team) rounds.push([])
    rounds.at(-1)!.push(row)
    team = first
  }
  return rounds.map((list) => ({
    turns: list,
    start: list[0].start,
    end: list.reduce((e, t) => (t.end > e ? t.end : e), ''),
    teams: Object.fromEntries(PICS.map((p) => [p, commonTeam(list.flatMap((t) => t.pics[p]))])) as Record<Pic, string | null>,
  }))
}

/** Who has a place, in order: one part, or several if people share the turn. */
export function placeParts(turn: Pick<TurnRow, 'days' | 'pics'>, pic: Pic): { user_id: string | null; days: string[] }[] {
  const byDay = new Map(turn.pics[pic].map((d) => [d.day, d.user_id]))
  const who = (day: string) => byDay.get(day) ?? null
  return runs(turn.days, (d) => d, (a, b) => who(a) === who(b))
    .map((days) => ({ user_id: who(days[0]), days }))
    // Days the turn doesn't have (another turn took them) don't split a person's part.
    .reduce<{ user_id: string | null; days: string[] }[]>((out, part) => {
      const last = out.at(-1)
      if (last && last.user_id === part.user_id) last.days.push(...part.days)
      else out.push(part)
      return out
    }, [])
}

export const clashKey = (c: OnCallClash) => `${c.turn_start}/${c.pic}/${c.user_id}`

/** Someone's own turns: days in a row in the same place, also over several rows of the spreadsheet. */
export const ownTurns = (days: OnCallDay[]) => runs(days, (d) => d.day, (a, b) => a.pic === b.pic)

/** "Your next turn: Dec 16–18 as PIC4 (in 2 days), then …"; null without any. */
export function nextTurns(s: OnCallSchedule, userId: string): string | null {
  const mine = s.days.filter((d) => d.user_id === userId && d.day >= s.today)
  const [a, b] = ownTurns(mine).map((r) => ({ pic: r[0].pic, from: r[0].day, to: r.at(-1)!.day }))
  if (!a) return null
  const wait = daysBetween(s.today, a.from)
  const first =
    wait > 0
      ? `Your next turn: ${formatSpan(a.from, a.to)} as PIC${a.pic} (${wait === 1 ? 'tomorrow' : `in ${count(wait, 'day')}`})`
      : `You are on call now as PIC${a.pic}, ${a.to === s.today ? 'today only' : `until ${formatDay(a.to)}`}`
  return first + (b ? `, then ${formatSpan(b.from, b.to)} as PIC${b.pic}` : '')
}
