import clsx from 'clsx'
import { shortName, type OnCallSchedule, type Pic } from '../../lib/oncall'
import { useUsers } from '../../lib/queries'
import { Button, userName } from '../ui'

/** Colours of the three teams, by their order in the settings; the last one is for no team. */
export const TEAM_CLS = [
  { text: 'text-blue-700', band: 'bg-blue-100', border: 'border-blue-600', 1: 'bg-blue-600 text-white', 2: 'bg-blue-100 text-slate-900', 3: 'border-[1.5px] border-blue-600 text-slate-900' },
  { text: 'text-fuchsia-700', band: 'bg-fuchsia-100', border: 'border-fuchsia-700', 1: 'bg-fuchsia-700 text-white', 2: 'bg-fuchsia-100 text-slate-900', 3: 'border-[1.5px] border-fuchsia-700 text-slate-900' },
  { text: 'text-teal-700', band: 'bg-teal-100', border: 'border-teal-700', 1: 'bg-teal-700 text-white', 2: 'bg-teal-100 text-slate-900', 3: 'border-[1.5px] border-teal-700 text-slate-900' },
  { text: 'text-slate-600', band: 'bg-slate-100', border: 'border-slate-500', 1: 'bg-slate-600 text-white', 2: 'bg-slate-200 text-slate-900', 3: 'border-[1.5px] border-slate-500 text-slate-900' },
]
export const teamCls = (teams: OnCallSchedule['teams'], id: string | null) => TEAM_CLS[teams.findIndex((t) => t.workspace_id === id)] ?? TEAM_CLS[3]

/** A place in its team's colour: PIC1 filled, PIC2 and PIC4 tinted, PIC3 outlined. */
export const picCls = (teams: OnCallSchedule['teams'], team: string | null, pic: Pic) => teamCls(teams, team)[pic === 4 ? 2 : pic === 5 ? 3 : pic]

/** The number of a place, in the colour of picCls. */
export function PicChip({ pic, teams, team }: { pic: Pic; teams: OnCallSchedule['teams']; team: string | null }) {
  return (
    <span className={clsx('inline-flex h-4 w-4 shrink-0 items-center justify-center rounded text-[11px] leading-none font-bold', picCls(teams, team, pic))}>
      <span className="sr-only">PIC</span>
      {pic}
    </span>
  )
}

/** Says that something didn't load, with a button to try again. */
export function Failed({ what, error, onRetry }: { what: string; error: Error | null; onRetry: () => void }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
      <span className="min-w-0 flex-1">
        Couldn’t load {what}. {error?.message}
      </span>
      <Button onClick={onRetry}>Try again</Button>
    </div>
  )
}

/** Initials, or the first name without them; the full name on hover and for screen readers. */
export function Person({ id, className }: { id: string | null; className?: string }) {
  const { byId } = useUsers()
  const user = id ? byId.get(id) : undefined
  if (!user || user.deleted_at) {
    return (
      <span title={user && `The account of ${userName(user)} was deleted`} className="text-slate-500 italic">
        Nobody assigned
      </span>
    )
  }
  return (
    <span title={userName(user)} className={className}>
      <span aria-hidden>{shortName(user)}</span>
      <span className="sr-only">{userName(user)}</span>
    </span>
  )
}
