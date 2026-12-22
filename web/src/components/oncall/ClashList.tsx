import { useState } from 'react'
import { format, isSameDay } from 'date-fns'
import { AlertTriangle, ArrowLeftRight } from 'lucide-react'
import { shortName, useOnCallSwaps, type ClashTask, type OnCallClash, type OnCallSchedule } from '../../lib/oncall'
import { useUsers } from '../../lib/queries'
import { useTaskModal } from '../TaskModal'
import { Button, Empty, userName } from '../ui'
import { Person, PicChip } from './bits'
import { clashKey, formatDays, inZone } from './schedule'

/** Only the first entries look for swaps by themselves; the others when asked. */
const LOAD_FIRST = 4

/** The turns that fall on important work, each with teammates who could swap. */
export function ClashList({ clashes, schedule, isAdmin }: { clashes: OnCallClash[]; schedule: OnCallSchedule; isAdmin: boolean }) {
  if (!clashes.length) return <Empty>{isAdmin ? 'No turn falls on important work.' : 'None of your turns falls on important work.'}</Empty>
  return (
    <div className="space-y-3">
      <p className="text-sm text-slate-500">
        {isAdmin
          ? 'On-call turns that fall on high or urgent priority hourly work. To solve one, change it in Excel and paste it again.'
          : 'Your on-call turns that fall on high or urgent priority hourly work. Agree on a swap with one of the teammates listed, then ask an admin to change the schedule.'}
      </p>
      <ul className="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white text-sm tabular-nums">
        {clashes.map((c, i) => (
          <ClashItem key={clashKey(c.turn_start, c.pic, c.user_id)} clash={c} schedule={schedule} isAdmin={isAdmin} load={i < LOAD_FIRST} />
        ))}
      </ul>
    </div>
  )
}

function ClashItem({ clash: c, schedule: { teams, tz }, isAdmin, load }: { clash: OnCallClash; schedule: OnCallSchedule; isAdmin: boolean; load: boolean }) {
  const user = useUsers().byId.get(c.user_id)
  const team = teams.find((t) => t.workspace_id === c.workspace_id)?.name
  return (
    <li className="grid gap-x-5 gap-y-2 px-4 py-3 lg:grid-cols-[10rem_minmax(0,1.1fr)_minmax(0,1.3fr)]">
      <div>
        <div className="font-semibold">{formatDays(c.days)}</div>
        <div className="mt-1 flex items-center gap-1.5 text-xs text-slate-500">
          <PicChip pic={c.pic} teams={teams} team={c.workspace_id} />
          {team ?? `PIC${c.pic}`}
        </div>
      </div>
      <div className="min-w-0">
        {user?.initial && <span className="font-semibold">{user.initial} </span>}
        <span className={user?.initial ? 'text-slate-500' : 'font-semibold'}>{user ? userName(user) : 'Nobody assigned'}</span>
        {c.tasks.map((t) => (
          <TaskLine key={t.id} task={t} tz={tz} />
        ))}
      </div>
      <Swaps clash={c} isAdmin={isAdmin} load={load} />
    </li>
  )
}

function TaskLine({ task: t, tz }: { task: ClashTask; tz: string }) {
  const modal = useTaskModal()
  const start = inZone(t.start_at, tz)
  const end = inZone(t.end_at, tz)
  return (
    <button type="button" onClick={() => modal.openTask(t.id)} className="group mt-1 flex w-full items-baseline gap-1.5 rounded text-left text-[13px] text-amber-800">
      <AlertTriangle size={13} className="shrink-0 translate-y-0.5" aria-hidden />
      <span className="min-w-0">
        <span className="font-medium group-hover:underline">{t.title}</span>{' '}
        <span className="inline-block">
          {format(start, 'EEE, MMM d, HH:mm')}–{format(end, isSameDay(start, end) ? 'HH:mm' : 'EEE, MMM d, HH:mm')}
        </span>
      </span>
    </button>
  )
}

function Swaps({ clash: c, isAdmin, load }: { clash: OnCallClash; isAdmin: boolean; load: boolean }) {
  const [asked, setAsked] = useState(false)
  const swaps = useOnCallSwaps(c.turn_start, c.pic, c.user_id, load || asked)
  const holder = useUsers().byId.get(c.user_id)

  if (!load && !asked) {
    return (
      <div>
        <Button className="px-2 py-1 text-xs" onClick={() => setAsked(true)}>
          <ArrowLeftRight size={12} /> Who could swap?
        </Button>
      </div>
    )
  }
  if (swaps.isPending) return <p className="text-xs text-slate-400">Looking for swaps…</p>
  if (swaps.isError) {
    return (
      <p className="text-xs text-red-600">
        Couldn’t load who could swap.{' '}
        <button type="button" className="font-medium underline" onClick={() => swaps.refetch()}>
          Try again
        </button>
      </p>
    )
  }
  if (!swaps.data.length) return <p className="text-xs text-slate-500">No teammate is free to swap.{!isAdmin && ' Ask an admin.'}</p>
  return (
    <div className="text-xs text-slate-600">
      <p className="text-slate-500">Could swap:</p>
      <ul className="mt-0.5 space-y-0.5">
        {swaps.data.slice(0, 3).map((s) => (
          <li key={s.user_id}>
            <Person id={s.user_id} className="font-semibold text-slate-800" /> takes {!s.gives && 'only '}
            {formatDays(s.takes.days)}
            {s.gives && (
              <>
                , {isAdmin ? shortName(holder) : 'you'} {isAdmin ? 'takes' : 'take'} {formatDays(s.gives.days)} as PIC{s.gives.pic}
              </>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}
