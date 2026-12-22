import clsx from 'clsx'
import { format, isToday } from 'date-fns'
import { AlertTriangle, X } from 'lucide-react'
import { Link } from 'react-router-dom'
import { shortName, type OnCallClash, type OnCallDay, type Pic } from '../../lib/oncall'
import { segmentClashes, type Duty } from '../../lib/oncallCalendar'
import { useMe, useUsers } from '../../lib/queries'
import type { User } from '../../lib/types'
import { Person, PicChip, teamCls } from '../oncall/bits'
import { formatDays, inZone, PICS, placeParts } from '../oncall/schedule'
import { useTaskModal } from '../TaskModal'
import { userName } from '../ui'
import { hhmm } from './items'

// On-call in the calendars (docs/design/oncall.md, "In the calendars").

/** "ANG: PIC2, You: PIC4": who is on call during a task. */
export function useClashText() {
  const me = useMe().data?.id
  const { byId } = useUsers()
  return (list: OnCallClash[], name: (u: User | undefined) => string = shortName) => list.map((c) => `${c.user_id === me ? 'You' : name(byId.get(c.user_id))}: PIC${c.pic}`).join(', ')
}

/** Hover text for a task's mark, with full names; empty without a clash. */
export function useClashTitle() {
  const text = useClashText()
  return (list: OnCallClash[]) => (list.length ? ` · On call: ${text(list, (u) => (u ? userName(u) : 'Nobody'))}` : '')
}

/** The mark of a task that falls on someone's on-call day, for lists. */
export function ClashTag({ clashes }: { clashes: OnCallClash[] }) {
  const text = useClashText()
  if (!clashes.length) return null
  return (
    <span className="inline-flex shrink-0 items-center gap-1 rounded bg-amber-100 px-1.5 text-[11px] font-medium text-amber-900">
      <AlertTriangle size={11} aria-hidden />
      <span className="sr-only">On call: </span>
      {text(clashes)}
    </span>
  )
}

const Warn = ({ className }: { className?: string }) => (
  <>
    <AlertTriangle size={12} className={clsx('shrink-0', className ?? 'text-amber-600')} aria-hidden />
    <span className="sr-only">(clash)</span>
  </>
)

/** Opens some days in the side panel. */
export type OpenTurn = (days: string[]) => void

/** Week and day view: one block for as long as the same people are on call, side by side. */
export function OnCallRow({ days, duty, onOpenTurn }: { days: Date[]; duty: Duty; onOpenTurn: OpenTurn }) {
  const me = useMe().data?.id
  const { byId } = useUsers()
  const { person } = duty
  const teams = duty.schedule.teams
  const one = days.length === 1
  const segments = duty.segments(days)
  const who = person === me ? 'You are' : `${shortName(byId.get(person))} is`
  return (
    <div className="relative grid min-h-7 py-[3px]" style={{ gridColumn: `span ${days.length}`, gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))` }}>
      {days.map((d, i) => (
        <div key={i} className={clsx('absolute inset-y-0 border-l border-slate-200', isToday(d) && 'bg-blue-50/40')} style={{ left: `${(i / days.length) * 100}%`, width: `${100 / days.length}%` }} />
      ))}
      {segments.map((s) => (
        <button
          key={s.days[0]}
          type="button"
          onClick={() => onOpenTurn(duty.around(s.days[0]))}
          title="Show this turn"
          className="relative mx-0.5 flex min-w-0 flex-wrap content-center items-center gap-x-2.5 gap-y-0.5 overflow-hidden rounded bg-slate-100 px-1.5 py-[3px] text-left text-xs ring-1 ring-slate-200 ring-inset hover:ring-slate-400"
          style={{ gridColumn: `${s.from + 1} / ${s.to + 1}`, gridRow: 1 }}
        >
          <span className="sr-only">On call {formatDays(s.days)}: </span>
          {(one ? duty.on(s.days[0], true) : s.list).map((d) => (
            <span key={d.pic} className={clsx('inline-flex min-w-0 items-center gap-1', d.user_id === me && !person ? 'font-bold' : d.pic === 1 && 'font-semibold')}>
              <PicChip pic={d.pic} teams={teams} team={d.workspace_id} />
              {person ? (
                <span className="truncate">
                  {who} on call, PIC{d.pic}
                </span>
              ) : (
                <Person id={d.user_id} className="truncate" />
              )}
              {segmentClashes(duty, s, d.pic) && <Warn />}
            </span>
          ))}
        </button>
      ))}
      {!segments.length && (
        <span className="relative px-2 text-xs leading-[22px] text-slate-500" style={{ gridColumn: '1 / -1' }}>
          {person ? `${who} not on call` : 'Nobody is planned'} {one ? 'this day' : 'this week'}
        </span>
      )}
    </div>
  )
}

/** Month view: bands behind the day numbers of one week, with the first place only. */
export function OnCallBands({ days, duty, onOpenTurn }: { days: Date[]; duty: Duty; onOpenTurn: OpenTurn }) {
  const me = useMe().data?.id
  return (
    <>
      {duty.segments(days, true).map((s) => {
        const d = s.list[0]
        return (
          <button
            key={s.days[0]}
            type="button"
            title="Show this turn"
            onClick={(e) => {
              e.stopPropagation()
              onOpenTurn(duty.around(s.days[0], true))
            }}
            className={clsx(
              'absolute top-0.5 flex h-[21px] items-center gap-1 rounded px-1 text-left text-[10px] @xl:text-xs hover:brightness-95',
              d.user_id === me ? 'bg-blue-200 font-semibold' : teamCls(duty.schedule.teams, d.workspace_id).band,
              s.before && 'rounded-l-none',
              s.after && 'rounded-r-none',
            )}
            style={{ left: `calc(${(s.from / 7) * 100}% + ${s.before ? 0 : 2}px)`, width: `calc(${((s.to - s.from) / 7) * 100}% - ${(s.before ? 0 : 2) + (s.after ? 0 : 2)}px)` }}
          >
            <span className="sr-only">On call {formatDays(s.days)}: </span>
            {/* Stays in the first day, left of its number. A narrow calendar has room for the name only. */}
            <span className="flex min-w-0 items-center gap-1 [--number:24px] @md:[--number:28px]" style={{ maxWidth: `calc((100% + 12px) / ${s.to - s.from} - var(--number))` }}>
              <span className="hidden @xl:inline-flex">
                <PicChip pic={d.pic} teams={duty.schedule.teams} team={d.workspace_id} />
              </span>
              {d.user_id === me ? <span className="truncate">You</span> : <Person id={d.user_id} className="truncate" />}
              {segmentClashes(duty, s, d.pic) && <Warn className="hidden text-amber-600 @2xl:block" />}
            </span>
          </button>
        )
      })}
    </>
  )
}

/** Agenda: everyone on call that day in one line. */
export function OnCallLine({ day, duty, onOpenTurn }: { day: string; duty: Duty; onOpenTurn: OpenTurn }) {
  const me = useMe().data?.id
  const list = duty.on(day, true)
  if (!list.length) return null
  return (
    <button type="button" title="Show this turn" onClick={() => onOpenTurn(duty.around(day))} className="flex w-full items-center gap-3 border-b border-slate-100 px-3 py-1.5 text-left text-sm hover:bg-slate-50">
      <span className="shrink-0 text-xs text-slate-500 @2xl:w-24">on call</span>
      <span className="flex min-w-0 flex-wrap items-center gap-x-3.5 gap-y-1">
        {list.map((d) => (
          <span key={d.pic} className={clsx('inline-flex items-center gap-1.5', d.user_id === me ? 'font-bold' : d.pic === 1 && 'font-semibold')}>
            <PicChip pic={d.pic} teams={duty.schedule.teams} team={d.workspace_id} />
            <Person id={d.user_id} />
            {duty.clashes(d) && <Warn />}
          </span>
        ))}
      </span>
    </button>
  )
}

/** Who is on call on some days in a row, each with the dates of their own turn if those differ. */
export function TurnPanel({ days: asked, duty, link = 'Open in On-Call', onClose }: { days: string[]; duty: Duty; link?: string; onClose: () => void }) {
  const me = useMe().data?.id
  const { byId } = useUsers()
  const modal = useTaskModal()
  const { schedule } = duty
  const all = schedule.days.filter((d) => asked.includes(d.day))
  const days = [...new Set(all.map((d) => d.day))]
  const turn = { days, pics: Object.fromEntries(PICS.map((p) => [p, all.filter((d) => d.pic === p)])) as Record<Pic, OnCallDay[]> }
  // Work that goes past midnight is there on two days.
  const work = [...new Map(days.flatMap(duty.work).map((w) => [`${w.task.id}/${w.pic}/${w.user_id}`, w]))]
  const dates = (pic: Pic, part: string[], shared: boolean) => {
    const d = turn.pics[pic].find((x) => x.day === part[0])
    const own = d?.user_id && pic !== 5 ? duty.ownTurn(d) : part
    // Someone can have two parts of these days; then each says its own.
    return shared || own.length !== days.length ? formatDays(own.length > part.length ? own : part) : ''
  }
  return (
    <SidePanel title={days.length ? `On call, ${formatDays(days)}` : 'On call'} subtitle={days.length ? 'Handover at midnight' : 'These days aren’t in the schedule any more.'} onClose={onClose}>
      {days.length > 0 && (
        <div className="relative min-h-0 flex-1 overflow-y-auto">
          <ol className="divide-y divide-slate-100">
            {PICS.flatMap((pic: Pic) =>
              placeParts(turn, pic)
                .filter((p) => p.user_id || turn.pics[pic].length)
                .map((part, _, parts) => {
                  const user = part.user_id ? byId.get(part.user_id) : undefined
                  const team = turn.pics[pic].find((d) => d.day === part.days[0])?.workspace_id ?? null
                  const when = dates(pic, part.days, parts.length > 1)
                  const name = schedule.teams.find((t) => t.workspace_id === team)?.name
                  return (
                    <li key={`${pic}/${part.days[0]}`} className="flex items-start gap-2 px-3 py-2 text-sm">
                      <span className="mt-0.5 flex">
                        <PicChip pic={pic} teams={schedule.teams} team={team} />
                      </span>
                      <span className="min-w-0">
                        {user && !user.deleted_at ? <span className="font-medium">{user.id === me ? 'You' : userName(user)}</span> : <Person id={part.user_id} />}
                        {user?.initial && user.id !== me && <span className="text-slate-500"> {user.initial}</span>}
                        {when && <span className="text-xs whitespace-nowrap text-slate-500"> {when}</span>}
                        {name && <span className="block truncate text-xs text-slate-500">{name}</span>}
                      </span>
                    </li>
                  )
                }),
            )}
          </ol>
          {work.length > 0 && (
            <div className="border-t border-amber-200 bg-amber-50 px-3 py-2.5 text-amber-900">
              <p className="text-sm font-semibold">Important work on these days</p>
              <ul className="mt-1 space-y-1 text-xs">
                {work.map(([key, { task: t, user_id: user }]) => (
                  <li key={key}>
                    <button type="button" className="text-left hover:underline" onClick={() => modal.openTask(t.id)}>
                      {user === me ? 'You' : shortName(byId.get(user))}: {t.title}, {format(inZone(t.start_at, schedule.tz), 'EEE HH:mm')}–{hhmm(inZone(t.end_at, schedule.tz))}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div className="border-t border-slate-200 p-3">
            <Link to={`/oncall?turn=${all[0].turn_start}`} className="block rounded-md border border-slate-300 bg-white px-3 py-1.5 text-center text-sm font-medium text-slate-700 hover:bg-slate-50">
              {link}
            </Link>
          </div>
        </div>
      )}
    </SidePanel>
  )
}

/** The calendar's side panel; on phones it covers the calendar. */
export function SidePanel({ title, subtitle, onClose, children }: { title: React.ReactNode; subtitle: string; onClose: () => void; children?: React.ReactNode }) {
  return (
    <aside className="flex w-80 shrink-0 flex-col overflow-hidden rounded-lg border border-slate-200 bg-white max-md:absolute max-md:inset-0 max-md:z-30 max-md:w-auto">
      <div className="flex items-start gap-2 border-b border-slate-200 px-3 py-2.5">
        <div className="min-w-0 flex-1">
          {typeof title === 'string' ? <h2 className="font-semibold">{title}</h2> : title}
          <p className="mt-1 text-xs text-slate-500">{subtitle}</p>
        </div>
        <button className="rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600" title="Close" onClick={onClose}>
          <X size={16} />
        </button>
      </div>
      {children}
    </aside>
  )
}
