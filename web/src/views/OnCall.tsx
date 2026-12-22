import { useState } from 'react'
import clsx from 'clsx'
import { Link, useSearchParams } from 'react-router-dom'
import { ClipboardPaste, Settings } from 'lucide-react'
import { ClashList } from '../components/oncall/ClashList'
import { PasteDialog } from '../components/oncall/PasteDialog'
import { MonthTab } from '../components/oncall/MonthTab'
import { nextTurns } from '../components/oncall/schedule'
import { ScheduleTable } from '../components/oncall/ScheduleTable'
import { Page } from '../components/Page'
import { Button, Empty, userName } from '../components/ui'
import { formatCreatedShort } from '../lib/dates'
import { useOnCallClashes, useOnCallSchedule, type OnCallSchedule } from '../lib/oncall'
import { useMe, useUsers } from '../lib/queries'
import type { User } from '../lib/types'

const TABS = { schedule: 'Schedule', month: 'Month', clashes: 'Clashes' }
type Tab = keyof typeof TABS

export default function OnCall() {
  const [params, setParams] = useSearchParams()
  const asked = params.get('tab')
  const tab: Tab = asked === 'month' || asked === 'clashes' ? asked : 'schedule'
  const [pasting, setPasting] = useState(false)
  const me = useMe()
  const users = useUsers()
  const schedule = useOnCallSchedule()
  const clashes = useOnCallClashes()
  const isAdmin = !!me.data?.is_admin
  const s = schedule.data

  const setParam = (name: string, value: string) =>
    setParams(
      (p) => {
        if (value) p.set(name, value)
        else p.delete(name)
        return p
      },
      { replace: true },
    )

  const setPerson = (id: string) => setParam('person', id)

  const body = () => {
    const failed = [me, users, schedule].filter((q) => q.isError && !q.data)
    if (failed.length) return <Failed what="the on-call schedule" error={failed[0].error} onRetry={() => failed.forEach((q) => q.refetch())} />
    if (!s || !me.data || !users.data) return <Loading />
    if (!s.configured) {
      return isAdmin ? (
        <Empty>
          <p className="font-medium text-slate-700">On-call isn’t set up yet</p>
          <p className="mx-auto mt-1 mb-4 max-w-md">Choose the three teams and the people for PIC4 and PIC5 first. Then paste the schedule from Excel.</p>
          <SettingsLink primary>Set up on-call</SettingsLink>
        </Empty>
      ) : (
        <Empty>On-call isn’t set up yet</Empty>
      )
    }
    if (!s.days.length) {
      return (
        <Empty>
          <p>Nothing is planned yet.</p>
          {isAdmin && (
            <>
              <p className="mt-1 mb-4">Copy the rows of your schedule in Excel and paste them here.</p>
              <PasteButton onClick={() => setPasting(true)} />
            </>
          )}
        </Empty>
      )
    }
    const clashError = clashes.isError && !clashes.data && <Failed what="the clashes" error={clashes.error} onRetry={() => clashes.refetch()} />
    if (tab === 'clashes') return clashError || (clashes.data ? <ClashList clashes={clashes.data} schedule={s} isAdmin={isAdmin} /> : <Loading />)
    return (
      <>
        {clashError && <div className="mb-3">{clashError}</div>}
        {tab === 'month' ? (
          <MonthTab schedule={s} clashes={clashes.data ?? []} person={params.get('person') ?? ''} month={params.get('month') ?? ''} onPerson={setPerson} onMonth={(m) => setParam('month', m)} />
        ) : (
          <ScheduleTable schedule={s} clashes={clashes.data ?? []} ready={!clashes.isPending} person={params.get('person') ?? ''} focus={params.get('turn') ?? ''} onPerson={setPerson} />
        )}
      </>
    )
  }

  return (
    <Page
      title="On-Call"
      subtitle={s && me.data && users.data ? subtitle(s, me.data.id, users.byId) : undefined}
      actions={
        <div className="flex flex-wrap items-center gap-2">
          {!!s?.days.length && <Tabs tab={tab} params={params} clashes={clashes.data?.length ?? 0} />}
          {isAdmin && s?.configured && (
            <>
              <SettingsLink>Settings</SettingsLink>
              {s.days.length > 0 && <PasteButton onClick={() => setPasting(true)} />}
            </>
          )}
        </div>
      }
    >
      <div className="relative h-full overflow-y-auto">{body()}</div>
      {pasting && <PasteDialog onClose={() => setPasting(false)} />}
    </Page>
  )
}

/** Your next two turns, and where the schedule comes from. */
function subtitle(s: OnCallSchedule, me: string, byId: Map<string, User>) {
  const by = s.pasted_by && byId.get(s.pasted_by)
  const pasted = s.source === 'excel' && s.pasted_at && `From Excel, last pasted ${formatCreatedShort(s.pasted_at)}${by ? ` by ${userName(by)}` : ''}`
  return [nextTurns(s, me), pasted].filter(Boolean).join('. ') || undefined
}

function Tabs({ tab, params, clashes }: { tab: Tab; params: URLSearchParams; clashes: number }) {
  const to = (t: Tab) => {
    const p = new URLSearchParams(params)
    if (t === 'schedule') p.delete('tab')
    else p.set('tab', t)
    return { search: p.toString() }
  }
  return (
    <nav aria-label="On-call views" className="flex rounded-md border border-slate-300 bg-slate-50 p-0.5 text-sm">
      {(Object.keys(TABS) as Tab[]).map((t) => (
        <Link
          key={t}
          to={to(t)}
          aria-current={t === tab ? 'page' : undefined}
          className={clsx('flex items-center gap-1.5 rounded px-3 py-1', t === tab ? 'bg-white font-medium text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900')}
        >
          {TABS[t]}
          {t === 'clashes' && clashes > 0 && <span className="min-w-4.5 rounded-full bg-amber-100 px-1 text-center text-[11px] font-semibold text-amber-800">{clashes}</span>}
        </Link>
      ))}
    </nav>
  )
}

function SettingsLink({ primary, children }: { primary?: boolean; children: string }) {
  return (
    <Link
      to="/oncall/settings"
      className={clsx(
        'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition',
        primary ? 'bg-blue-600 text-white hover:bg-blue-700' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50',
      )}
    >
      <Settings size={14} /> {children}
    </Link>
  )
}

const PasteButton = ({ onClick }: { onClick: () => void }) => (
  <Button variant="primary" onClick={onClick}>
    <ClipboardPaste size={14} /> Paste from Excel
  </Button>
)

const Loading = () => <p className="text-sm text-slate-400">Loading…</p>

function Failed({ what, error, onRetry }: { what: string; error: Error | null; onRetry: () => void }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
      <span className="min-w-0 flex-1">
        Couldn’t load {what}. {error?.message}
      </span>
      <Button onClick={onRetry}>Try again</Button>
    </div>
  )
}
