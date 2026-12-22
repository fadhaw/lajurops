import { AlertTriangle } from 'lucide-react'
import { taskDays, useOnCallFree, useOnCallSchedule, type OnCallDay } from '../../lib/oncall'
import { useMe, useUsers } from '../../lib/queries'
import { userName } from '../ui'
import { formatDay } from './schedule'

const SHOWN = 3

/** In the task form, for important work: which assignees are on call then, and who could do it instead. */
export function OnCallNote({ taskId, assignees, start, end, onChange }: { taskId?: string; assignees: string[]; start: string; end: string; onChange: (ids: string[]) => void }) {
  const schedule = useOnCallSchedule().data
  if (!schedule?.days.length) return null
  const [first, last] = taskDays(start, end, schedule.tz)
  const days = schedule.days.filter((d) => d.day >= first && d.day <= last && d.day >= schedule.today && d.pic !== 5)
  const people = assignees.map((id) => days.filter((d) => d.user_id === id)).filter((list) => list.length)
  return (
    <div role="status" className={people.length ? 'space-y-2 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900' : undefined}>
      {people.map((list) => (
        <Person key={list[0].user_id} days={list} taskId={taskId} assignees={assignees} start={start} end={end} onChange={onChange} />
      ))}
    </div>
  )
}

function Person({ days, taskId, assignees, start, end, onChange }: { days: OnCallDay[]; taskId?: string; assignees: string[]; start: string; end: string; onChange: (ids: string[]) => void }) {
  const id = days[0].user_id!
  const me = useMe().data?.id
  const { byId } = useUsers()
  const user = byId.get(id)
  const free = useOnCallFree(id, start, end, taskId).data?.filter((p) => !assignees.includes(p) && byId.has(p))
  return (
    <div>
      <p>
        <AlertTriangle size={13} className="mr-1 inline -translate-y-px text-amber-600" aria-hidden />
        <b className="font-semibold">
          {id === me ? 'You are' : `${user ? userName(user) : 'This person'} is`} on call as PIC{days[0].pic}
        </b>{' '}
        on {days.map((d) => formatDay(d.day, 'EEE, MMM d')).join(' and ')}. This task will show up as a clash.
      </p>
      {free && (
        <p className="mt-1">
          {free.length ? 'Free then and not on call: ' : 'No teammate is free then.'}
          {free.slice(0, SHOWN).map((p, i) => (
            <span key={p}>
              {i > 0 && ', '}
              <button type="button" className="font-medium underline decoration-amber-400 underline-offset-2 hover:decoration-amber-900" title={`Assign ${userName(byId.get(p)!)} instead`} onClick={() => onChange(assignees.map((a) => (a === id ? p : a)))}>
                {p === me ? 'You' : userName(byId.get(p)!)}
              </button>
            </span>
          ))}
          {free.length > SHOWN && ` and ${free.length - SHOWN} more`}
          {free.length > 0 && '.'}
        </p>
      )}
    </div>
  )
}
