import { Fragment, useEffect, useMemo, useState } from 'react'
import clsx from 'clsx'
import { format } from 'date-fns'
import { AlertTriangle, ChevronRight, UserRound } from 'lucide-react'
import { placeKey, useTurns, workByPlace, type ClashTask, type OnCallClash, type OnCallSchedule, type Pic } from '../../lib/oncall'
import { useMe, useUsers } from '../../lib/queries'
import { SearchSelect } from '../SearchSelect'
import { Button, Empty, userName } from '../ui'
import { Person, teamCls } from './bits'
import { count, formatDay, formatDays, formatSpan, formatWeekdays, groupRounds, inZone, PICS, placeParts, type Round, type TurnRow } from './schedule'

// Below lg every row is a card with its places in two columns. Changing a
// table's display removes its meaning for screen readers, hence the roles.
const rowCls = 'grid grid-cols-2 lg:table-row'
const cellCls = 'block text-left align-top font-normal lg:table-cell'

/** The spreadsheet, with the same rows: one per turn, or several if someone changes during it; one column per place, folded by round. */
export function ScheduleTable({ schedule, clashes, ready, person, focus, onPerson }: { schedule: OnCallSchedule; clashes: OnCallClash[]; ready: boolean; person: string; focus: string; onPerson: (id: string) => void }) {
  const { today, teams } = schedule
  const turns = useTurns(schedule.days)
  const rounds = useMemo(() => groupRounds(turns), [turns])
  const tasks = useMemo(() => workByPlace(clashes, schedule.tz), [clashes, schedule.tz])
  // A link can point to one turn, by its first day.
  const target = rounds.find((r) => r.turns.some((t) => t.start === focus))
  const [older, setOlder] = useState(() => !!target?.turns.some((t) => t.start === focus && t.end < today))
  // Rounds opened or closed by hand, by first day.
  const [toggled, setToggled] = useState<Record<string, boolean>>(() => (target ? { [target.start]: true } : {}))
  // Again when the clashes are in, because they make the rows above taller.
  useEffect(() => {
    document.getElementById(`turn-${focus}`)?.scrollIntoView({ block: 'center' })
  }, [focus, ready])
  const me = useMe().data?.id
  const { byId } = useUsers()

  const has = (t: TurnRow, id: string) => PICS.some((p) => t.pics[p].some((d) => d.user_id === id))
  const matches = (t: TurnRow) => !person || has(t, person)
  // Days, not turns: a turn can be several rows.
  const past = rounds.flatMap((r) => r.turns).filter((t) => t.end < today && matches(t)).reduce((n, t) => n + t.days.length, 0)
  const gapShown = (t: TurnRow) => !person && !!t.gap && (older || t.gap.to >= today)
  const current = rounds.find((r) => r.end >= today)
  const shown = rounds
    .map((round) => ({ round, rows: round.turns.filter((t) => (older || t.end >= today) && matches(t)) }))
    .filter(({ rows }) => rows.length > 0)
  const end = turns.reduce((e, t) => (t.end > e ? t.end : e), '')
  const filtered = byId.get(person)

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <PersonFilter schedule={schedule} value={person} onChange={onPerson} />
        {past > 0 && (
          <Button variant="ghost" onClick={() => setOlder(!older)}>
            {older ? 'Hide' : 'Show'} {count(past, 'past day')}
          </Button>
        )}
      </div>

      {shown.length > 0 ? (
        <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
          <table role="table" aria-label="On-call schedule" className="block w-full table-fixed border-collapse text-sm tabular-nums lg:table">
            <colgroup className="hidden lg:table-column-group">
              <col className="w-46" />
              <col span={4} />
              <col className="w-32" />
            </colgroup>
            {shown.map(({ round, rows }) => {
              const open = !!person || (toggled[round.start] ?? round === current)
              return (
                <Fragment key={round.start}>
                  {/* Between two rounds a gap stays visible even if the round is folded. */}
                  {rows[0] === round.turns[0] && gapShown(rows[0]) && (
                    <tbody role="rowgroup" className="block lg:table-row-group">
                      <GapRow gap={rows[0].gap!} />
                    </tbody>
                  )}
                  <tbody role="rowgroup" className="block border-t border-slate-200 first-of-type:border-t-0 lg:table-row-group">
                    <RoundHead
                      round={round}
                      open={open}
                      onToggle={person ? undefined : () => setToggled({ ...toggled, [round.start]: !open })}
                      today={today}
                      teams={teams}
                      clashes={clashes.filter((c) => (!person || c.user_id === person) && round.turns.some((t) => t.start === c.turn_start)).length}
                    />
                    {open &&
                      rows.map((t) => (
                        <Fragment key={t.start}>
                          {t !== round.turns[0] && gapShown(t) && <GapRow gap={t.gap!} />}
                          <Row turn={t} focused={t.start === focus} today={today} me={me} person={person} tasks={tasks} tz={schedule.tz} />
                        </Fragment>
                      ))}
                  </tbody>
                </Fragment>
              )
            })}
          </table>
        </div>
      ) : (
        <Empty>
          {person ? `${person === me ? 'You have' : `${filtered ? userName(filtered) : 'This person'} has`} no turns from today on.` : 'All planned turns are in the past.'}
        </Empty>
      )}
      <p className={clsx('text-xs', end < today ? 'font-medium text-amber-800' : 'text-slate-500')}>
        {end < today ? `Nobody is on call: the last planned day was ${formatDay(end, 'EEE, MMM d, yyyy')}.` : `The last planned day is ${formatDay(end, 'EEE, MMM d, yyyy')}.`}
      </p>
    </div>
  )
}

export function PersonFilter({ schedule, value, onChange }: { schedule: OnCallSchedule; value: string; onChange: (id: string) => void }) {
  const me = useMe().data
  const { byId } = useUsers()
  const options = useMemo(() => {
    const people = [...new Set(schedule.days.map((d) => d.user_id))].map((id) => byId.get(id ?? '')).filter((u) => !!u && !u.deleted_at && u.id !== me?.id)
    return [
      { id: '', label: 'Everyone', fixed: true },
      ...(me ? [{ id: me.id, label: 'Only me', fixed: true }] : []),
      ...people
        .map((u) => u!)
        .sort((a, b) => userName(a).localeCompare(userName(b)))
        .map((u) => ({
          id: u.id,
          label: userName(u),
          keywords: [u.initial ?? '', u.username],
          row: (
            <>
              <span className="w-9 shrink-0 text-xs font-semibold text-slate-500">{u.initial}</span>
              <span className="min-w-0 flex-1 truncate text-slate-800">{userName(u)}</span>
            </>
          ),
        })),
    ]
  }, [schedule.days, byId, me])
  return <SearchSelect value={value} onChange={onChange} options={options} icon={UserRound} placeholder="Everyone" noun="people" />
}

function RoundHead({ round, open, onToggle, today, teams, clashes }: { round: Round; open: boolean; onToggle?: () => void; today: string; teams: OnCallSchedule['teams']; clashes: number }) {
  const days = [...new Set(round.turns.flatMap((t) => t.days))].sort()
  const here = days.indexOf(today)
  const missing = open ? 0 : round.turns.slice(1).reduce((n, t) => n + (t.gap && t.gap.to >= today ? t.gap.days : 0), 0)
  const year = round.end.slice(0, 4) === today.slice(0, 4) ? '' : `, ${round.end.slice(0, 4)}`
  const dates = formatSpan(round.start, round.end) + year
  const name = (id: string | null) => (id === 'mixed' ? 'Different teams' : teams.find((t) => t.workspace_id === id)?.name)
  return (
    <tr role="row" className={clsx(rowCls, !open && 'bg-slate-50')}>
      <th role="columnheader" scope="col" className={clsx(cellCls, 'col-span-2 px-2.5 pt-3 pb-2', open && 'border-slate-300 lg:border-b-2')}>
        {onToggle ? (
          <button type="button" aria-expanded={open} onClick={onToggle} className="flex w-full items-center gap-1 rounded text-left font-semibold text-slate-900 hover:text-blue-700">
            <ChevronRight size={16} className={clsx('shrink-0 text-slate-500 transition', open && 'rotate-90')} />
            {dates}
          </button>
        ) : (
          <span className="pl-5 font-semibold text-slate-900">{dates}</span>
        )}
        <span className="block pl-5 text-xs text-slate-500">
          {here >= 0 ? `Day ${here + 1} of ${days.length}` : count(days.length, 'day')}
          {clashes > 0 && <span className="text-amber-800">, {count(clashes, 'clash')}</span>}
          {missing > 0 && <span className="font-medium text-amber-800">, {count(missing, 'day')} missing</span>}
        </span>
      </th>
      {PICS.map((p) => {
        const team = name(round.teams[p])
        const cls = teamCls(teams, round.teams[p])
        return (
          <th
            key={p}
            role="columnheader"
            scope="col"
            className={clsx(
              cellCls,
              'px-3 pt-1 pb-1.5 text-xs lg:pt-3 lg:align-bottom',
              // On a phone the cards name the place themselves; the head is only for the teams.
              (!open || !team) && 'hidden',
              open ? `border-b-2 ${cls.border} ${cls.text}` : 'text-slate-500',
            )}
          >
            <span className="block font-semibold">PIC{p}</span>
            {team && <span className="block truncate font-medium" title={team}>{team}</span>}
          </th>
        )
      })}
    </tr>
  )
}

/** Days without a turn before this one. */
function GapRow({ gap }: { gap: NonNullable<TurnRow['gap']> }) {
  return (
    <tr role="row" className="block border-b border-amber-200 bg-amber-50 text-amber-900 lg:table-row">
      <td role="cell" colSpan={6} className="block px-3 py-2 lg:table-cell lg:pl-7.5">
        <AlertTriangle size={13} className="mr-1.5 inline -translate-y-px" aria-hidden />
        <b className="font-semibold">{formatSpan(gap.from, gap.to)}</b> not planned: {count(gap.days, 'day')} without anyone on call
      </td>
    </tr>
  )
}

function Row({ turn, focused, today, me, person, tasks, tz }: { turn: TurnRow; focused: boolean; today: string; me?: string; person: string; tasks: Map<string, ClashTask[]>; tz: string }) {
  const now = turn.days.includes(today)
  const past = turn.end < today
  return (
    <tr id={`turn-${turn.start}`} role="row" className={clsx(rowCls, 'border-b border-slate-200 pb-2 last:border-b-0 lg:pb-0', focused && 'outline-2 -outline-offset-2 outline-blue-500', now && 'bg-blue-50 shadow-[inset_3px_0_var(--color-blue-600)]', past && 'text-slate-500')}>
      <th role="rowheader" scope="row" className={clsx(cellCls, 'col-span-2 px-3 pt-2 pb-1 lg:py-2 lg:pr-2 lg:pl-7.5')}>
        <span className="font-semibold">{formatDays(turn.days)}</span> {now ? <b className="text-xs font-semibold text-blue-700">now</b> : <span className="text-xs text-slate-500">{formatWeekdays(turn.days)}</span>}
      </th>
      {PICS.map((p) => (
        <Place key={p} turn={turn} pic={p} me={me} person={person} tasks={tasks} tz={tz} />
      ))}
    </tr>
  )
}

function Place({ turn, pic, me, person, tasks, tz }: { turn: TurnRow; pic: Pic; me?: string; person: string; tasks: Map<string, ClashTask[]>; tz: string }) {
  const parts = placeParts(turn, pic)
  const has = (id?: string) => !!id && parts.some((p) => p.user_id === id)
  // PIC5 is the same person in every row, so marking it would say nothing.
  const marked = person ? has(person) : pic !== 5 && has(me)
  return (
    <td role="cell" className={clsx(cellCls, 'min-w-0 px-3 py-1 lg:py-2', marked && 'bg-blue-100')}>
      <span aria-hidden className="block text-xs text-slate-500 lg:hidden">
        PIC{pic}
      </span>
      {parts.map((part) => {
        const id = part.user_id
        const hits = id ? [...new Set(part.days.flatMap((day) => tasks.get(placeKey(day, pic)) ?? []))] : []
        return (
          <div key={part.days[0]}>
            <Person id={id} className={clsx(pic === 5 ? 'text-slate-500' : id === me && 'font-bold')} />
            {id === me && <span className="sr-only"> (you)</span>}
            {parts.length > 1 && <span className="text-xs text-slate-500"> {(turn.days.length <= 7 && formatWeekdays(part.days)) || formatDays(part.days)}</span>}
            {hits.map((t) => (
              <div key={t.id} title={`${t.title}, ${format(inZone(t.start_at, tz), 'EEE, MMM d, HH:mm')}`} className="mt-0.5 flex items-baseline gap-1 text-xs text-amber-800">
                <AlertTriangle size={12} className="shrink-0 translate-y-0.5" aria-hidden />
                <span className="sr-only">Clash:</span>
                <span className="min-w-0 xl:truncate">
                  {t.title} <span className="whitespace-nowrap xl:hidden">{format(inZone(t.start_at, tz), 'EEE HH:mm')}</span>
                </span>
                <span className="hidden shrink-0 xl:inline">{format(inZone(t.start_at, tz), 'EEE HH:mm')}</span>
              </div>
            ))}
          </div>
        )
      })}
    </td>
  )
}
