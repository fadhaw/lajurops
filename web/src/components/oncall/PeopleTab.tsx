import { useMemo, useState } from 'react'
import clsx from 'clsx'
import { format } from 'date-fns'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { taskDays, useOnCallSettings, type OnCallClash, type OnCallDay, type OnCallSchedule } from '../../lib/oncall'
import { makeDuty } from '../../lib/oncallCalendar'
import { useMe, useTasks, useUsers } from '../../lib/queries'
import type { Task, User } from '../../lib/types'
import { TurnPanel } from '../calendar/OnCall'
import { useTaskModal } from '../TaskModal'
import { Button, userName } from '../ui'
import { Failed, picCls, PicChip } from './bits'
import { count, daysBetween, formatDay, formatSpan, inZone, nextDay, ownTurns } from './schedule'

/** Five weeks: every day still has room for its number. */
const SHOWN = 35
/** The least width of a mark, in days: a one-hour task must stay visible. */
const MARK = 0.25
const pct = (days: number) => `${(days / SHOWN) * 100}%`
const isWeekend = (day: string) => [0, 6].includes(new Date(day).getUTCDay())
const mondayOf = (day: string) => nextDay(day, -((new Date(day).getUTCDay() + 6) % 7))
const isDay = (s: string) => /^20\d\d-\d\d-\d\d$/.test(s) && !isNaN(Date.parse(s)) && new Date(s).toISOString().startsWith(s)

/** A list of people to compare: a team, the PIC4 group, or whoever is in no list. */
interface Group {
  /** Its name in the address. */
  key: string
  name: string
  people: User[]
}

/** An hourly task of one person, placed on the time axis. */
interface Mark {
  task: Task
  /** In days from the first one shown. */
  from: number
  to: number
  kind: 'clash' | 'important' | 'other'
  /** Tasks at the same time are below each other. */
  line: number
}

const isImportant = (t: Task) => (t.priority === 'high' || t.priority === 'urgent') && t.status !== 'done' && t.status !== 'canceled'

function marksOf(tasks: Task[], mine: OnCallDay[], start: string, tz: string, all: boolean): Mark[] {
  const onCall = new Set(mine.map((d) => d.day))
  const at = (iso: string) => {
    const t = inZone(iso, tz)
    return daysBetween(start, format(t, 'yyyy-MM-dd')) + (t.getHours() + t.getMinutes() / 60) / 24
  }
  const lines: number[] = [] // where the last mark of each line ends
  return tasks
    .flatMap((task): Omit<Mark, 'line'>[] => {
      if (!task.start_at || !task.end_at || task.status === 'canceled') return []
      const important = isImportant(task)
      if (!important && !all) return []
      const [a, b] = [at(task.start_at), at(task.end_at)]
      if (b <= 0 || a >= SHOWN) return []
      const from = Math.min(Math.max(a, 0), SHOWN - MARK)
      const [first, last] = taskDays(task.start_at, task.end_at, tz)
      const clash = important && [...onCall].some((day) => day >= first && day <= last)
      return [{ task, from, to: Math.max(Math.min(b, SHOWN), from + MARK), kind: clash ? 'clash' : important ? 'important' : 'other' }]
    })
    .sort((a, b) => a.from - b.from)
    .map((m) => {
      const free = lines.findIndex((end) => end <= m.from)
      const line = free < 0 ? lines.length : free
      lines[line] = m.to
      return { ...m, line }
    })
}

const MARK_CLS = { clash: 'bg-amber-600', important: 'bg-violet-600', other: 'bg-slate-400' }
const MARK_TEXT = { clash: 'Important work while on call', important: 'Important work', other: 'Hourly task' }

/** One team at a time: everyone's turns and important work on one time axis, and how many days they have. */
export function PeopleTab({ schedule, clashes, team, from, onTeam, onFrom }: { schedule: OnCallSchedule; clashes: OnCallClash[]; team: string; from: string; onTeam: (key: string) => void; onFrom: (day: string) => void }) {
  const { today, tz, teams } = schedule
  const me = useMe().data
  const { byId } = useUsers()
  const settings = useOnCallSettings()
  const modal = useTaskModal()
  const duty = useMemo(() => makeDuty(schedule, clashes, undefined, ''), [schedule, clashes])
  const [all, setAll] = useState(false)
  const [open, setOpen] = useState<string[]>([])

  const home = mondayOf(today)
  const start = isDay(from) ? from : home
  const end = nextDay(start, SHOWN - 1)
  const days = useMemo(() => Array.from({ length: SHOWN }, (_, i) => nextDay(start, i)), [start])

  // Members see their own work only, as on the Clashes tab, and not who shares
  // it. A day more on both sides, because the axis is in the bureau's time zone.
  const tasks = useTasks(
    { type: 'hourly', from: `${nextDay(start, -1)}T00:00:00Z`, to: `${nextDay(end, 2)}T00:00:00Z`, assignee_id: me?.is_admin ? undefined : me?.id },
    !!me,
    { keepPrevious: true },
  )

  // PIC5 is one person every day, so it says nothing about the share.
  const byPerson = useMemo(() => {
    const out = new Map<string, OnCallDay[]>()
    for (const d of schedule.days) {
      if (!d.user_id || d.pic === 5) continue
      const list = out.get(d.user_id)
      if (list) list.push(d)
      else out.set(d.user_id, [d])
    }
    return out
  }, [schedule.days])

  const s = settings.data
  const groups = useMemo((): Group[] => {
    if (!s) return []
    const people = (ids: Iterable<string>) => [...ids].map((id) => byId.get(id)).filter((u): u is User => !!u && !u.deleted_at)
    const lists = [...s.teams.map((t) => ({ key: t.workspace_id, name: t.name, members: t.members })), { key: 'pic4', name: 'PIC4', members: s.pic4 }]
    const listed = new Set(lists.flatMap((l) => l.members.map((m) => m.user_id)))
    const others = people([...byPerson.keys()].filter((id) => !listed.has(id))).sort((a, b) => userName(a).localeCompare(userName(b)))
    return [
      ...lists.map((l) => ({ key: l.key, name: l.name, people: people(l.members.map((m) => m.user_id)) })),
      ...(others.length ? [{ key: 'others', name: 'In no list', people: others }] : []),
    ]
  }, [s, byId, byPerson])

  if (settings.isError && !s) return <Failed what="the teams" error={settings.error} onRetry={() => settings.refetch()} />
  if (!s) return <p className="text-sm text-slate-400">Loading…</p>

  const group = groups.find((g) => g.key === team) ?? groups.find((g) => g.people.some((u) => u.id === me?.id)) ?? groups[0]
  // The days come in order.
  const [first, last] = [schedule.days[0].day, schedule.days.at(-1)!.day]
  const go = (day: string) => {
    setOpen([])
    onFrom(day === home ? '' : day)
  }
  const now = inZone(new Date().toISOString(), tz)
  const nowAt = daysBetween(start, today) + (now.getHours() + now.getMinutes() / 60) / 24
  const hasNow = nowAt >= 0 && nowAt < SHOWN

  return (
    <div className="space-y-3">
      <div role="group" aria-label="People to show" className="inline-flex max-w-full flex-wrap rounded-md border border-slate-300 bg-white p-0.5 text-sm">
        {groups.map((g) => (
          <button
            key={g.key}
            type="button"
            aria-pressed={g === group}
            className={clsx('rounded px-3 py-1', g === group ? 'bg-slate-800 font-medium text-white' : 'text-slate-600 hover:bg-slate-100')}
            onClick={() => {
              setOpen([])
              onTeam(g.key)
            }}
          >
            {g.name}
          </button>
        ))}
      </div>
      {tasks.isError && <Failed what="the important work" error={tasks.error} onRetry={() => tasks.refetch()} />}
      <div className="relative flex items-start gap-3">
        <section aria-label={`${group.name}, ${formatSpan(start, end)}`} className="min-w-0 flex-1 overflow-hidden rounded-lg border border-slate-200 bg-white">
          <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 px-3 py-2">
            <div className="flex">
              <Button variant="ghost" title="Earlier" disabled={start <= first && start <= home} onClick={() => go(nextDay(start, -SHOWN))}>
                <ChevronLeft size={16} />
              </Button>
              <Button variant="ghost" title="Later" disabled={end >= last && start >= home} onClick={() => go(nextDay(start, SHOWN))}>
                <ChevronRight size={16} />
              </Button>
            </div>
            <Button disabled={start === home} onClick={() => go(home)}>
              Today
            </Button>
            <h2 className="mx-auto text-lg font-semibold text-slate-800">{formatSpan(start, end)}</h2>
            <Button aria-pressed={all} onClick={() => setAll(!all)}>
              {all ? 'Show only important work' : 'Show all hourly tasks'}
            </Button>
          </div>
          <div className="relative overflow-x-auto pb-2">
            <div className="min-w-[860px] lg:min-w-[980px]">
              <div className={ROW} aria-hidden>
                <span className={NAME} />
                <div className="relative h-10">
                  {days.map((day, i) => (
                    <div
                      key={day}
                      className={clsx('absolute inset-y-0 pt-1 text-center text-[11px] leading-4', isWeekend(day) && 'bg-slate-100 font-semibold', day === today ? 'font-semibold text-blue-700' : isWeekend(day) ? 'text-slate-700' : 'text-slate-500')}
                      style={{ left: pct(i), width: pct(1) }}
                    >
                      {formatDay(day, 'EEEEEE')}
                      <br />
                      {formatDay(day, 'd')}
                    </div>
                  ))}
                </div>
                <span className={clsx(TOTALS, 'items-end pb-1 text-[11px] leading-tight text-slate-500')}>
                  <span className="w-9">Days</span>
                  <span className="w-14">Weekend</span>
                </span>
              </div>
              <ul>
                {group.people.map((u) => {
                  const mine = byPerson.get(u.id) ?? []
                  const weekend = mine.filter((d) => isWeekend(d.day)).length
                  const marks = marksOf(me?.is_admin || u.id === me?.id ? (tasks.data ?? []).filter((t) => t.assignee_ids.includes(u.id)) : [], mine, start, tz, all)
                  const lines = Math.max(1, ...marks.map((m) => m.line + 1))
                  return (
                    <li key={u.id} className={clsx(ROW, 'border-t border-slate-200')}>
                      <span className={clsx(NAME, 'items-center gap-1.5 text-sm', u.id === me?.id && 'bg-blue-50!')} title={userName(u)}>
                        {u.initial && <b className="font-semibold text-slate-900">{u.initial}</b>}
                        <span className={clsx('truncate text-slate-600', u.initial && 'max-sm:sr-only')}>{userName(u)}</span>
                        {!u.active && <span className="shrink-0 rounded bg-amber-100 px-1 text-[11px] text-amber-800 max-sm:sr-only">Inactive</span>}
                      </span>
                      <div className="relative" style={{ height: 30 + lines * 10 }}>
                        {days.map((day, i) => isWeekend(day) && <span key={day} className="absolute inset-y-0 bg-slate-100" style={{ left: pct(i), width: pct(1) }} />)}
                        {ownTurns(mine).map((turn) => {
                          const [a, b] = [turn[0].day, turn.at(-1)!.day]
                          if (b < start || a > end) return null
                          const [x, y] = [Math.max(0, daysBetween(start, a)), Math.min(SHOWN, daysBetween(start, b) + 1)]
                          const { pic, workspace_id } = turn[0]
                          const list = turn.map((d) => d.day)
                          const what = `PIC${pic}, ${formatSpan(a, b)}`
                          return (
                            <button
                              key={`${a}/${pic}`}
                              type="button"
                              title={what}
                              aria-label={`${userName(u)}, ${what}`}
                              aria-pressed={open.join() === list.join()}
                              onClick={() => setOpen(list)}
                              className={clsx(
                                'absolute top-1.5 h-5 rounded px-1.5 text-left text-xs leading-none font-bold hover:brightness-95',
                                picCls(teams, workspace_id, pic),
                                pic === 3 && 'bg-white',
                                a < start && 'rounded-l-none',
                                b > end && 'rounded-r-none',
                              )}
                              style={{ left: `calc(${pct(x)} + 1px)`, width: `calc(${pct(y - x)} - 2px)` }}
                            >
                              {pic}
                            </button>
                          )
                        })}
                        {marks.map((m) => {
                          const { task: t } = m
                          const text = `${MARK_TEXT[m.kind]}: ${t.title}, ${when(t, tz)}`
                          return (
                            <button
                              key={t.id}
                              type="button"
                              title={text}
                              aria-label={`${userName(u)}, ${text}`}
                              onClick={() => modal.openTask(t.id)}
                              // The button is a little bigger than the mark, so that it is easier to hit.
                              className="absolute flex h-2.5 items-center px-px"
                              style={{ left: pct(m.from), width: pct(m.to - m.from), top: 28 + m.line * 10 }}
                            >
                              <span className={clsx('w-full rounded-[2px]', m.kind === 'clash' ? 'h-2' : 'h-1.5', MARK_CLS[m.kind])} />
                            </button>
                          )
                        })}
                        {hasNow && <span className="pointer-events-none absolute -top-px bottom-0 w-0.5 -translate-x-1/2 bg-red-500" style={{ left: pct(nowAt) }} />}
                      </div>
                      <span className={clsx(TOTALS, 'items-center text-sm text-slate-700 tabular-nums')}>
                        <span className="w-9 font-semibold">
                          {mine.length}
                          <span className="sr-only"> {mine.length === 1 ? 'day' : 'days'} in the plan,</span>
                        </span>
                        <span className="w-14">
                          {weekend}
                          <span className="sr-only"> of them on a weekend</span>
                        </span>
                      </span>
                    </li>
                  )
                })}
              </ul>
              {!group.people.length && <p className="border-t border-slate-200 px-3 py-6 text-sm text-slate-500">Nobody is in this list.</p>}
            </div>
          </div>
        </section>
        {open.length > 0 && <TurnPanel days={open} duty={duty} link="Show in the schedule" onClose={() => setOpen([])} />}
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-600">
        {(group.key === 'pic4' ? ([4] as const) : ([1, 2, 3] as const)).map((pic) => (
          <span key={pic} className="inline-flex items-center gap-1.5">
            <PicChip pic={pic} teams={teams} team={group.key} />
            PIC{pic}
          </span>
        ))}
        {(['important', 'clash', ...(all ? (['other'] as const) : [])] as const).map((k) => (
          <span key={k} className="inline-flex items-center gap-1.5">
            <span aria-hidden className={clsx('w-3 rounded-[2px]', k === 'clash' ? 'h-2' : 'h-1.5', MARK_CLS[k])} />
            {k === 'other' ? 'Other hourly tasks' : MARK_TEXT[k]}
          </span>
        ))}
        {!me?.is_admin && <span>You see only your own work.</span>}
      </div>
      <p className="text-xs text-slate-600">
        Days and weekend days count PIC1 to PIC4 in the whole plan, {formatDay(first, 'MMM d, yyyy')} to {formatDay(last, 'MMM d, yyyy')} ({count(daysBetween(first, last) + 1, 'day')}). Weekend days are Saturdays and Sundays.
      </p>
    </div>
  )
}

// The names and the totals stay in sight while the days scroll sideways.
const ROW = 'grid grid-cols-[52px_minmax(0,1fr)_auto] sm:grid-cols-[190px_minmax(0,1fr)_auto]'
const NAME = 'sticky left-0 z-10 flex min-w-0 bg-white pl-3 pr-1'
const TOTALS = 'sticky right-0 z-10 flex gap-1 bg-white pr-3 pl-2 text-right'

/** "Tue, Dec 8, 20:00–23:00" */
function when(t: Task, tz: string) {
  const [a, b] = [inZone(t.start_at!, tz), inZone(t.end_at!, tz)]
  const same = format(a, 'yyyy-MM-dd') === format(b, 'yyyy-MM-dd')
  return `${format(a, 'EEE, MMM d, HH:mm')}–${format(b, same ? 'HH:mm' : 'EEE, MMM d, HH:mm')}`
}
