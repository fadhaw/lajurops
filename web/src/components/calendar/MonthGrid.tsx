import clsx from 'clsx'
import { addDays, format, isSameMonth, isToday, startOfDay } from 'date-fns'
import { AlertTriangle } from 'lucide-react'
import type { CalendarItem, TaskGroup } from '../../lib/calendarGroups'
import { itemId, itemStart, itemTasks, layoutLanes, moreGroup } from '../../lib/calendarLayout'
import type { Duty } from '../../lib/oncallCalendar'
import type { Task } from '../../lib/types'
import { hhmm, itemStyle, itemTitle, TaskLabel } from './items'
import { OnCallBands, useClashTitle, type OpenTurn } from './OnCall'

const LANE = 20
const MAX_LANES = 3
const HEAD = 24

/**
 * Six weeks from `start` (a Monday): multi-day bars, timed tasks as dots,
 * "+N more" per day. A week never gets lower than its content; the month
 * scrolls instead.
 */
export function MonthGrid({
  start,
  month,
  items,
  duty,
  onOpenTurn,
  onOpenTask,
  onOpenGroup,
  onCreate,
  onPickDay,
}: {
  start: Date
  month: Date
  items: CalendarItem[]
  /** Who is on call; null to leave it out. */
  duty: Duty | null
  onOpenTurn: OpenTurn
  onOpenTask: (t: Task) => void
  onOpenGroup: (g: TaskGroup) => void
  onCreate: ((start: Date, end: Date, allDay: boolean) => void) | null
  onPickDay: (d: Date) => void
}) {
  const weeks = Array.from({ length: 6 }, (_, w) => Array.from({ length: 7 }, (_, d) => addDays(start, w * 7 + d)))
  const clashTitle = useClashTitle()
  const clashes = (it: CalendarItem) => (duty ? itemTasks(it).flatMap((t) => duty.onCallFor(t.id)) : [])
  const open = (it: CalendarItem) => (it.kind === 'group' ? onOpenGroup(it.group) : onOpenTask(it.task))

  return (
    <div className="@container relative flex h-full flex-col overflow-y-auto select-none">
      <div className="sticky top-0 z-20 grid grid-cols-7 border-b border-slate-200 bg-white text-center text-xs font-medium text-slate-500">
        {weeks[0].map((d) => (
          <div key={d.toISOString()} className="py-1.5">
            {format(d, 'EEE')}
          </div>
        ))}
      </div>
      <div className="grid flex-1 grid-rows-[repeat(6,minmax(104px,1fr))]">
        {weeks.map((days) => {
          const lanes = layoutLanes(items, days)
          return (
            <div key={days[0].toISOString()} className="relative grid grid-cols-7 border-b border-slate-200 last:border-b-0">
              {days.map((d, i) => {
                const hidden = lanes.filter((l) => l.lane >= MAX_LANES && l.from <= i && l.to > i)
                return (
                  <div
                    key={d.toISOString()}
                    className={clsx('relative border-l border-slate-200 first:border-l-0', !isSameMonth(d, month) && 'bg-slate-50/70', onCreate && 'cursor-pointer hover:bg-slate-50')}
                    onClick={() => onCreate?.(startOfDay(d), addDays(startOfDay(d), 1), true)}
                    title={onCreate ? 'Click to add a daily task' : undefined}
                  >
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        onPickDay(d)
                      }}
                      className={clsx(
                        'absolute top-1 right-0 z-10 flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-xs hover:bg-slate-200 @md:right-1.5',
                        isToday(d) ? 'bg-blue-600 font-semibold text-white hover:bg-blue-700' : isSameMonth(d, month) ? 'text-slate-700' : 'text-slate-400',
                      )}
                      title="Open this day"
                    >
                      {format(d, 'd')}
                    </button>
                    {hidden.length > 0 && (
                      <button
                        type="button"
                        className="absolute left-0.5 rounded px-1 text-[11px] font-medium whitespace-nowrap text-slate-600 hover:bg-slate-200 @xl:left-1"
                        style={{ top: HEAD + MAX_LANES * LANE }}
                        onClick={(e) => {
                          e.stopPropagation()
                          const day = startOfDay(d)
                          const all = lanes.filter((l) => l.from <= i && l.to > i).flatMap((l) => itemTasks(l.item))
                          onOpenGroup({ ...moreGroup(all, day, addDays(day, 1), true), label: format(day, 'EEEE d MMMM') })
                        }}
                      >
                        +{hidden.length}
                        <span className="@max-xl:sr-only"> more</span>
                        {hidden.some((l) => clashes(l.item).length) && <AlertTriangle size={11} className="ml-1 inline text-amber-600" aria-label="some during an on-call turn" />}
                      </button>
                    )}
                  </div>
                )
              })}
              {duty?.hasRow && <OnCallBands days={days} duty={duty} onOpenTurn={onOpenTurn} />}
              {lanes
                .filter((l) => l.lane < MAX_LANES)
                .map((l) => {
                  const timed = l.item.kind === 'task' && !l.item.allDay
                  const hit = clashes(l.item)
                  return (
                    <button
                      key={itemId(l.item)}
                      type="button"
                      title={itemTitle(l.item) + clashTitle(hit)}
                      onClick={(e) => {
                        e.stopPropagation()
                        open(l.item)
                      }}
                      className={clsx('absolute truncate rounded text-left text-[11px] leading-[18px]', timed ? 'px-0.5 text-slate-700 hover:bg-slate-100 @xl:px-1.5' : 'px-1.5 hover:brightness-95')}
                      style={{
                        ...(timed ? {} : itemStyle(l.item)),
                        top: HEAD + l.lane * LANE,
                        height: LANE - 2,
                        left: `calc(${(l.from / 7) * 100}% + 2px)`,
                        width: `calc(${((l.to - l.from) / 7) * 100}% - 4px)`,
                      }}
                    >
                      {timed && l.item.kind === 'task' ? (
                        <>
                          {hit.length ? (
                            <AlertTriangle size={11} className="mr-1 inline align-[-1px] text-amber-600" aria-label="During an on-call turn" />
                          ) : (
                            <span className="mr-1 inline-block h-2 w-2 rounded-full align-middle" style={{ backgroundColor: itemStyle(l.item).backgroundColor }} />
                          )}
                          <span className="text-slate-500 tabular-nums @xl:mr-1">{hhmm(new Date(itemStart(l.item)))}</span>
                          {/* A day on a phone has room for the time only. */}
                          <span className="@max-xl:sr-only">
                            <TaskLabel task={l.item.task} withKey={false} />
                          </span>
                        </>
                      ) : l.item.kind === 'group' ? (
                        <>
                          <b className="font-semibold">{l.item.group.label}</b> · {l.item.group.tasks.length}
                        </>
                      ) : (
                        <TaskLabel task={l.item.task} />
                      )}
                    </button>
                  )
                })}
            </div>
          )
        })}
      </div>
    </div>
  )
}
