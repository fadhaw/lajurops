import { useMemo } from 'react'
import { addDays, format, parseISO } from 'date-fns'
import { placeKey, useOnCallClashes, useOnCallSchedule, workByPlace, type ClashTask, type OnCallClash, type OnCallDay, type OnCallSchedule, type Pic } from './oncall'

/** Days in a row with the same people on call, as columns of a calendar row. */
export interface DutySegment {
  /** First and last+1 column. */
  from: number
  to: number
  /** The people, by PIC. */
  list: OnCallDay[]
  days: string[]
  /** The same people are on call before the first, or after the last column. */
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
  /** All days in a row around this one with the same people; first: only the first place counts. */
  around: (day: string, first?: boolean) => string[]
  /** The days of the person's own turn that this day belongs to. */
  ownTurn: (d: OnCallDay) => string[]
  /** Everyone's important work on a day. */
  work: (day: string) => { pic: Pic; user_id: string; task: ClashTask }[]
}

export const dayKey = (d: Date) => format(d, 'yyyy-MM-dd')

const moveDay = (day: string, n: number) => dayKey(addDays(parseISO(day), n))

/**
 * The calendar's on-call data, following its filters: one person's turns in
 * any place, or a workspace's own team, or else PIC1 to PIC4.
 */
export function makeDuty(schedule: OnCallSchedule, clashes: OnCallClash[], workspaceId: string | undefined, person: string): Duty {
  const byDay = new Map<string, OnCallDay[]>()
  for (const d of schedule.days) byDay.set(d.day, [...(byDay.get(d.day) ?? []), d])

  const tasks = workByPlace(clashes, schedule.tz)
  const byTask = new Map<string, OnCallClash[]>()
  for (const c of clashes) {
    for (const t of c.tasks) {
      const have = byTask.get(t.id) ?? []
      if (!have.some((x) => x.user_id === c.user_id && x.pic === c.pic)) byTask.set(t.id, [...have, c])
    }
  }

  const on = (day: string, pic5 = false) =>
    (byDay.get(day) ?? []).filter((d) => (person ? d.user_id === person : workspaceId ? d.workspace_id === workspaceId : pic5 || d.pic !== 5))

  const pick = (day: string, first: boolean) => (first ? on(day).slice(0, 1) : on(day))
  // PIC5 is the same person every day, so there the rows of the spreadsheet keep the turns apart.
  const id = (list: OnCallDay[]) => list.map((d) => `${d.pic}/${d.user_id}/${d.pic === 5 ? d.turn_start : ''}`).join()

  /** The days in a row around one for which `same` holds. */
  const spread = (day: string, same: (day: string) => boolean) => {
    const out = [day]
    while (same(moveDay(out[0], -1))) out.unshift(moveDay(out[0], -1))
    while (same(moveDay(out.at(-1)!, 1))) out.push(moveDay(out.at(-1)!, 1))
    return out
  }

  const segments = (days: Date[], first = false) => {
    const out: DutySegment[] = []
    days.map(dayKey).forEach((day, i) => {
      const list = pick(day, first)
      if (!list.length) return
      const last = out.at(-1)
      if (last?.to === i && id(last.list) === id(list)) {
        last.to++
        last.days.push(day)
      } else out.push({ from: i, to: i + 1, list, days: [day], before: false, after: false })
    })
    for (const s of out) {
      s.before = s.from === 0 && id(pick(moveDay(dayKey(days[0]), -1), first)) === id(s.list)
      s.after = s.to === days.length && id(pick(moveDay(dayKey(days[0]), days.length), first)) === id(s.list)
    }
    return out
  }

  return {
    schedule,
    person,
    hasRow: !!person || !workspaceId || schedule.teams.some((t) => t.workspace_id === workspaceId),
    on,
    segments,
    clashes: (d) => tasks.has(placeKey(d.day, d.pic)),
    onCallFor: (taskId) => byTask.get(taskId) ?? [],
    around: (day, first = false) => {
      const here = id(pick(day, first))
      return here ? spread(day, (x) => id(pick(x, first)) === here) : [day]
    },
    ownTurn: (d) => spread(d.day, (x) => !!byDay.get(x)?.some((o) => o.pic === d.pic && o.user_id === d.user_id)),
    work: (day) => (byDay.get(day) ?? []).flatMap((d) => (d.user_id ? (tasks.get(placeKey(day, d.pic)) ?? []).map((task) => ({ pic: d.pic, user_id: d.user_id!, task })) : [])),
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
