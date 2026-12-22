import { useMemo } from 'react'
import { format } from 'date-fns'
import { useOnCallClashes, useOnCallSchedule, type OnCallClash, type OnCallDay, type OnCallSchedule, type Pic } from './oncall'

/** Days in a row with the same people on call, as columns of a calendar row. */
export interface DutySegment {
  /** First and last+1 column. */
  from: number
  to: number
  /** The people, by PIC. */
  list: OnCallDay[]
  days: string[]
  /** The same people are on call in this turn before the first, or after the last column. */
  before: boolean
  after: boolean
}

/** Who is on call, as the calendars show it. */
export interface Duty {
  schedule: OnCallSchedule
  /** The person the calendar is filtered to, or ''. */
  person: string
  /** false in a workspace that isn't an on-call team: there is nobody to show. */
  hasRow: boolean
  /** The places of a day; pic5 also adds PIC5, who is the same every day. */
  on: (day: string, pic5?: boolean) => OnCallDay[]
  /** Runs of days with the same people; first: only the first place of each day. */
  segments: (days: Date[], first?: boolean) => DutySegment[]
  /** Whether a place falls on important work that day, as far as the user may know. */
  clashes: (d: OnCallDay) => boolean
  /** Who is on call during a task that is important work. */
  onCallFor: (taskId: string) => OnCallClash[]
  /** The clashes of a turn, by its first day. */
  turnClashes: (turn: string) => OnCallClash[]
}

export const dayKey = (d: Date) => format(d, 'yyyy-MM-dd')

/** The day a moment falls on in a time zone. */
const dayIn = (ms: number, tz: string) => new Date(ms).toLocaleDateString('sv-SE', { timeZone: tz })

/**
 * The calendar's on-call data, following its filters: one person's turns in
 * any place, or a workspace's own team, or else PIC1 to PIC4.
 */
export function makeDuty(schedule: OnCallSchedule, clashes: OnCallClash[], workspaceId: string | undefined, person: string): Duty {
  const byDay = new Map<string, OnCallDay[]>()
  for (const d of schedule.days) byDay.set(d.day, [...(byDay.get(d.day) ?? []), d])

  const hit = new Set<string>()
  const byTask = new Map<string, OnCallClash[]>()
  for (const c of clashes) {
    for (const t of c.tasks) {
      const first = dayIn(Date.parse(t.start_at), schedule.tz)
      const last = dayIn(Date.parse(t.end_at) - 1, schedule.tz) // ending at midnight doesn't touch the next day
      for (const day of c.days) if (day >= first && day <= last) hit.add(`${day}/${c.pic}`)
      const have = byTask.get(t.id) ?? []
      if (!have.some((x) => x.user_id === c.user_id && x.pic === c.pic)) byTask.set(t.id, [...have, c])
    }
  }

  const on = (day: string, pic5 = false) =>
    (byDay.get(day) ?? []).filter((d) => (person ? d.user_id === person : workspaceId ? d.workspace_id === workspaceId : pic5 || d.pic !== 5))

  const segments = (days: Date[], first = false) => {
    const pick = (day: string) => (first ? on(day).slice(0, 1) : on(day))
    const id = (list: OnCallDay[]) => list.map((d) => `${d.turn_start}/${d.pic}/${d.user_id}`).join()
    const out: DutySegment[] = []
    days.map(dayKey).forEach((day, i) => {
      const list = pick(day)
      if (!list.length) return
      const last = out.at(-1)
      if (last?.to === i && id(last.list) === id(list)) {
        last.to++
        last.days.push(day)
      } else out.push({ from: i, to: i + 1, list, days: [day], before: false, after: false })
    })
    const beside = (n: number) => dayKey(new Date(days[0].getFullYear(), days[0].getMonth(), days[0].getDate() + n))
    for (const s of out) {
      s.before = s.from === 0 && id(pick(beside(-1))) === id(s.list)
      s.after = s.to === days.length && id(pick(beside(days.length))) === id(s.list)
    }
    return out
  }

  return {
    schedule,
    person,
    hasRow: !!person || !workspaceId || schedule.teams.some((t) => t.workspace_id === workspaceId),
    on,
    segments,
    clashes: (d) => hit.has(`${d.day}/${d.pic}`),
    onCallFor: (taskId) => byTask.get(taskId) ?? [],
    turnClashes: (turn) => clashes.filter((c) => c.turn_start === turn),
  }
}

/** Whether a segment's place clashes on any of its days. */
export const segmentClashes = (duty: Duty, s: DutySegment, pic: Pic) => s.days.some((day) => duty.on(day, true).some((d) => d.pic === pic && duty.clashes(d)))

/** null while it is switched off, not loaded, or there is no schedule; available says whether a switch makes sense. */
export function useDuty(workspaceId: string | undefined, person: string, on: boolean): { duty: Duty | null; available: boolean } {
  const schedule = useOnCallSchedule().data
  const available = !!schedule?.days.length
  const clashes = useOnCallClashes(available && on).data
  const duty = useMemo(() => (schedule?.days.length && on ? makeDuty(schedule, clashes ?? [], workspaceId, person) : null), [schedule, clashes, workspaceId, person, on])
  return { duty, available }
}
