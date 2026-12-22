import { useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import clsx from 'clsx'
import { AlertTriangle, ChevronLeft, ChevronRight, Printer } from 'lucide-react'
import type { OnCallClash, OnCallDay, OnCallSchedule, Pic } from '../../lib/oncall'
import { makeDuty, type Duty } from '../../lib/oncallCalendar'
import { useMe, useUsers } from '../../lib/queries'
import { TurnPanel } from '../calendar/OnCall'
import { Button, userName } from '../ui'
import { Person, picCls, PicChip, TEAM_CLS } from './bits'
import { formatDay, formatSpan, nextDay, PICS } from './schedule'
import { PersonFilter } from './ScheduleTable'

const DAY_NAMES = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
/** The first day of a month, some months later or earlier. */
const moveMonth = (month: string, n: number) => {
  const [y, m] = month.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7)
}

/** The weeks of a month from Monday to Sunday, with the days around it that fill them. */
function weeksOf(month: string): string[][] {
  const first = `${month}-01`
  const next = `${moveMonth(month, 1)}-01`
  const weeks: string[][] = []
  for (let day = nextDay(first, -((new Date(first).getUTCDay() + 6) % 7)); day < next; day = nextDay(day, 7)) weeks.push(DAY_NAMES.map((_, i) => nextDay(day, i)))
  return weeks
}

/** Days in a row of one person in one place, as columns of a week. */
interface Bar {
  from: number
  to: number
  days: OnCallDay[]
  /** The person has the place on the day before the week, or after it, too. */
  before: boolean
  after: boolean
}

function barsOf(week: string[], pic: Pic, on: (day: string, pic: Pic) => OnCallDay | undefined): Bar[] {
  const out: Bar[] = []
  week.forEach((day, i) => {
    const d = on(day, pic)
    if (!d) return
    const last = out.at(-1)
    if (last?.to === i && last.days[0].user_id === d.user_id) {
      last.to++
      last.days.push(d)
    } else out.push({ from: i, to: i + 1, days: [d], before: false, after: false })
  })
  const same = (day: string, b: Bar) => {
    const d = on(day, pic)
    return !!d && d.user_id === b.days[0].user_id
  }
  for (const b of out) {
    b.before = b.from === 0 && same(nextDay(week[0], -1), b)
    b.after = b.to === 7 && same(nextDay(week[6]), b)
  }
  return out
}

/** The turns on a month calendar; it also prints, on one page. */
export function MonthTab({ schedule, clashes, person, month: asked, onPerson, onMonth }: { schedule: OnCallSchedule; clashes: OnCallClash[]; person: string; month: string; onPerson: (id: string) => void; onMonth: (month: string) => void }) {
  const { today } = schedule
  const duty = useMemo(() => makeDuty(schedule, clashes, undefined, ''), [schedule, clashes])
  const [day, setDay] = useState('')
  const now = today.slice(0, 7)
  const month = /^20\d\d-(0[1-9]|1[0-2])$/.test(asked) ? asked : now
  // The days come in order.
  const [first, last] = [schedule.days[0].day, schedule.days.at(-1)!.day].map((d) => d.slice(0, 7))
  const go = (m: string) => {
    setDay('')
    onMonth(m === now ? '' : m)
  }
  const title = formatDay(`${month}-01`, 'MMMM yyyy')
  const grid = { duty, month, person }
  return (
    <div className="space-y-3">
      <div className="relative flex items-start gap-3">
        <section aria-label={`On call in ${title}`} className="min-w-0 flex-1 overflow-hidden rounded-lg border border-slate-200 bg-white">
          <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 px-3 py-2">
            <div className="flex">
              <Button variant="ghost" title="Previous month" disabled={month <= first && month <= now} onClick={() => go(moveMonth(month, -1))}>
                <ChevronLeft size={16} />
              </Button>
              <Button variant="ghost" title="Next month" disabled={month >= last && month >= now} onClick={() => go(moveMonth(month, 1))}>
                <ChevronRight size={16} />
              </Button>
            </div>
            <Button disabled={month === now} onClick={() => go(now)}>
              Today
            </Button>
            <h2 className="mx-auto text-lg font-semibold text-slate-800">{title}</h2>
            <PersonFilter schedule={schedule} value={person} onChange={onPerson} />
            <Button onClick={() => window.print()}>
              <Printer size={14} /> Print
            </Button>
          </div>
          <MonthGrid {...grid} selected={day} onDay={setDay} />
        </section>
        {day && <TurnPanel days={[day]} duty={duty} link="Show in the schedule" onClose={() => setDay('')} />}
      </div>
      <MonthKey {...grid} />
      <PrintedMonth {...grid} title={title} />
    </div>
  )
}

interface GridProps {
  duty: Duty
  /** yyyy-MM */
  month: string
  /** The person to stand out, or ''. */
  person: string
}

/** Who has PIC5 in a month. Nearly always it is one person, who then doesn't need a row. */
function pic5Of({ duty, month, person }: GridProps) {
  const ids = [...new Set(duty.schedule.days.filter((d) => d.pic === 5 && d.day.startsWith(month)).map((d) => d.user_id))]
  return { ids, row: ids.length > 1 || (!!person && ids.includes(person)) }
}

function MonthGrid({ duty, month, person, selected, onDay, print = false }: GridProps & { selected?: string; onDay?: (day: string) => void; print?: boolean }) {
  const me = useMe().data?.id
  const { byId } = useUsers()
  const { schedule } = duty
  const { days, today, teams } = schedule
  const byPlace = useMemo(() => new Map(days.map((d) => [`${d.day}/${d.pic}`, d])), [days])
  const on = (day: string, pic: Pic) => byPlace.get(`${day}/${pic}`)
  const pics = PICS.filter((p) => p !== 5 || pic5Of({ duty, month, person }).row)
  const [first, last] = [days[0].day, days.at(-1)!.day]
  // On paper there is no "you".
  const focus = person || (print ? '' : me)
  const nameOf = (id: string | null) => {
    const u = id ? byId.get(id) : undefined
    return u && !u.deleted_at ? u : undefined
  }

  return (
    <div className={clsx(print && 'flex min-h-0 flex-1 flex-col border border-slate-300')}>
      <div className="grid grid-cols-7 border-b border-slate-200 text-center text-xs font-medium text-slate-500">
        {DAY_NAMES.map((d) => (
          <div key={d} className={print ? 'py-0.5' : 'py-1.5'}>
            {d}
          </div>
        ))}
      </div>
      {weeksOf(month).map((week) => (
        <div
          key={week[0]}
          className={clsx('relative grid grid-cols-7 border-b border-slate-200 last:border-b-0', print ? 'min-h-0 flex-1 gap-y-px pb-0.5' : 'gap-y-[3px] pb-2')}
          style={{ gridTemplateRows: print ? `auto repeat(${pics.length}, minmax(0, 1fr))` : `auto repeat(${pics.length}, 21px)` }}
        >
          {week.map((day, i) => {
            const out = !day.startsWith(month)
            const missing = day >= first && day <= last && !PICS.some((p) => on(day, p))
            const cls = clsx('relative flex flex-col items-end border-l border-slate-200', i === 0 && 'border-l-0', print ? '-mb-0.5' : '-mb-2', out && 'bg-slate-50', day === selected && 'bg-blue-50 ring-2 ring-blue-600 ring-inset')
            const style = { gridColumn: i + 1, gridRow: '1 / -1' }
            const number = (
              <>
                <span className={clsx('inline-flex items-center justify-center rounded-full px-1 text-xs', print ? 'mr-1 h-[4.2mm]' : 'mt-1 mr-1.5 h-5 min-w-5', !print && day === today ? 'bg-blue-600 font-semibold text-white' : out ? 'text-slate-400' : 'text-slate-700')}>
                  {formatDay(day, day.endsWith('-01') ? 'MMM d' : 'd')}
                </span>
                {missing && <span className="w-full px-1 pt-1 text-center text-[11px] leading-tight font-medium text-amber-800">Not planned</span>}
              </>
            )
            return onDay ? (
              <button key={day} type="button" aria-label={`Who is on call on ${formatDay(day, 'EEEE, MMMM d')}`} aria-pressed={day === selected} className={clsx(cls, 'hover:bg-slate-100')} style={style} onClick={() => onDay(day)}>
                {number}
              </button>
            ) : (
              <div key={day} className={cls} style={style}>
                {number}
              </div>
            )
          })}
          {/* Keeps the row of the day numbers as high as the numbers. */}
          <span aria-hidden className={print ? 'h-[4.2mm]' : 'h-6'} style={{ gridRow: 1, gridColumn: 1 }} />
          {pics.flatMap((pic, row) =>
            barsOf(week, pic, on).map((b) => {
              const { user_id: id, workspace_id: team } = b.days[0]
              const mine = !!focus && id === focus && pic !== 5
              const user = nameOf(id)
              return (
                <div
                  key={`${pic}/${b.from}`}
                  className={clsx(
                    'pointer-events-none z-[1] flex min-w-0 items-center gap-1 overflow-hidden rounded px-1 text-[10px] leading-none sm:gap-1.5 sm:px-1.5 sm:text-xs',
                    print && 'text-[8pt]!',
                    picCls(teams, team, pic),
                    pic === 3 && 'bg-white',
                    b.before ? 'rounded-l-none' : 'ml-[3px]',
                    b.after ? 'rounded-r-none' : 'mr-[3px]',
                    mine && !person && 'outline-2 -outline-offset-2 outline-slate-900',
                    mine && 'font-bold',
                    person && id !== person && 'opacity-25',
                  )}
                  style={{ gridRow: row + 2, gridColumn: `${b.from + 1} / ${b.to + 1}` }}
                >
                  <b aria-hidden>{pic}</b>
                  <span className="sr-only">
                    PIC{pic}, {formatSpan(b.days[0].day, b.days.at(-1)!.day)}:
                  </span>
                  {print && user ? (
                    <span className="truncate leading-tight">
                      {user.initial && <b className="font-semibold">{user.initial} </b>}
                      {userName(user)}
                    </span>
                  ) : (
                    <Person id={id} className="truncate" />
                  )}
                  {!print && b.days.some(duty.clashes) && (
                    <>
                      <AlertTriangle size={12} className={clsx('shrink-0', pic === 1 ? 'text-amber-200' : 'text-amber-600')} aria-hidden />
                      <span className="sr-only">(clash)</span>
                    </>
                  )}
                </div>
              )
            }),
          )}
        </div>
      ))}
    </div>
  )
}

/** What the colours mean, and PIC5 if it has no row. */
function MonthKey(props: GridProps) {
  const { teams } = props.duty.schedule
  const { byId } = useUsers()
  const five = pic5Of(props)
  const usual = five.row ? undefined : byId.get(five.ids[0] ?? '')
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-600">
      {teams.map((t, i) => (
        <span key={t.workspace_id} className="inline-flex items-center gap-1.5">
          <span aria-hidden className={clsx('h-3 w-3 rounded-sm', TEAM_CLS[i][1])} />
          {t.name}
        </span>
      ))}
      <span className="inline-flex items-center gap-1.5">
        <PicChip pic={4} teams={teams} team={null} />
        PIC4
      </span>
      {usual && <span>PIC5 is {userName(usual)} every day</span>}
    </div>
  )
}

/** The page on paper: only the month. It is there all the time, so that Ctrl+P prints it too. */
function PrintedMonth({ title, ...props }: GridProps & { title: string }) {
  const { byId } = useUsers()
  const { tz, today } = props.duty.schedule
  const { person, month } = props
  // The height is what A4 leaves, so that a month with six weeks still fits.
  return createPortal(
    <div className="print-page hidden h-[188mm] flex-col gap-[2mm] bg-white text-slate-900" aria-hidden>
      <style>{'@media print { @page { size: A4 landscape; margin: 10mm; } }'}</style>
      <h1 className="text-lg leading-tight font-semibold">
        On call, {title}
        {person && byId.has(person) && `: ${userName(byId.get(person))}`}
      </h1>
      <MonthGrid {...props} key={month} print />
      <div className="flex items-center justify-between gap-4">
        <MonthKey {...props} />
        <span className="text-xs text-slate-600">
          Handover at midnight, {tz}. As planned on {formatDay(today, 'MMM d, yyyy')}.
        </span>
      </div>
    </div>,
    document.body,
  )
}
