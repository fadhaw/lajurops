import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import clsx from 'clsx'
import { ChevronLeft, FolderKanban, Globe, Loader2, UserRound } from 'lucide-react'
import { TEAM_CLS } from '../components/oncall/bits'
import { ownTurns } from '../components/oncall/schedule'
import { GoneBadge, PeopleList, personOptions } from '../components/oncall/SettingsLists'
import { Page } from '../components/Page'
import { SearchSelect } from '../components/SearchSelect'
import { Button, Empty, inputCls, userName } from '../components/ui'
import { useAccess } from '../lib/access'
import { shortName, useOnCallSchedule, useOnCallSettings, useSaveOnCallSettings, type OnCallDay, type OnCallMember, type OnCallSettings as Settings } from '../lib/oncall'
import { useUsers, useWorkspaces } from '../lib/queries'

const TITLE = 'On-Call settings'

export default function OnCallSettings() {
  const access = useAccess()
  const { data, isFetching, error } = useOnCallSettings()
  const users = useUsers()
  const workspaces = useWorkspaces()
  // The form starts from the server's current answer and keeps its own state
  // after that, so a refetch never throws away what was typed.
  const [start, setStart] = useState<Settings>()
  if (!start && data && !isFetching) setStart(data)

  if (!access.loaded) return null
  if (!access.isAdmin)
    return (
      <Page title={TITLE}>
        <Empty>
          <p className="font-medium text-slate-700">Only administrators can change these settings.</p>
          <Link to="/oncall" className="mt-2 inline-block font-medium text-blue-600 hover:underline">
            Back to On-Call
          </Link>
        </Empty>
      </Page>
    )
  if (start && users.data && workspaces.data) return <SettingsForm start={start} />
  const failed = error ?? users.error ?? workspaces.error
  return (
    <Page title={TITLE}>
      {failed ? (
        <p className="text-sm text-red-600">{failed.message}</p>
      ) : (
        <div className="flex justify-center p-10 text-slate-400">
          <Loader2 className="animate-spin" />
        </div>
      )}
    </Page>
  )
}

interface Draft {
  tz: string
  /** As typed. */
  min_rest: string
  /** Always three; workspace_id is '' until chosen. */
  teams: { workspace_id: string; members: OnCallMember[] }[]
  pic4: OnCallMember[]
  pic5_id: string | null
}

const toDraft = (s: Settings): Draft => ({
  tz: s.tz,
  min_rest: String(s.min_rest),
  teams: [0, 1, 2].map((i) => ({ workspace_id: s.teams[i]?.workspace_id ?? '', members: s.teams[i]?.members ?? [] })),
  pic4: s.pic4,
  pic5_id: s.pic5_id,
})

const without = (list: OnCallMember[], id: string) => list.filter((m) => m.user_id !== id)

/** The draft with this person in no place at all. */
const takeOut = (d: Draft, id: string): Draft => ({
  ...d,
  teams: d.teams.map((t) => ({ ...t, members: without(t.members, id) })),
  pic4: without(d.pic4, id),
  pic5_id: d.pic5_id === id ? null : d.pic5_id,
})

function SettingsForm({ start }: { start: Settings }) {
  const navigate = useNavigate()
  const save = useSaveOnCallSettings()
  const { users, byId } = useUsers()
  const { data: workspaces = [] } = useWorkspaces()
  const schedule = useOnCallSchedule().data
  const [d, setD] = useState(() => toDraft(start))
  const [problem, setProblem] = useState('')
  const dirty = JSON.stringify(d) !== JSON.stringify(toDraft(start))

  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  // A message is about the last try to save; it goes once something is changed.
  const { reset } = save
  useEffect(() => {
    setProblem('')
    reset()
  }, [d, reset])

  const up = (patch: Partial<Draft>) => setD((s) => ({ ...s, ...patch }))
  const teamName = (i: number) => {
    const id = d.teams[i].workspace_id
    return workspaces.find((w) => w.id === id)?.name ?? start.teams.find((t) => t.workspace_id === id)?.name ?? `Team ${i + 1}`
  }
  const placeOf = (id: string) => {
    const team = d.teams.findIndex((t) => t.members.some((m) => m.user_id === id))
    if (team >= 0) return teamName(team)
    if (d.pic4.some((m) => m.user_id === id)) return 'PIC4'
    return d.pic5_id === id ? 'PIC5' : undefined
  }

  // Someone who was in a list before keeps their settings when moved.
  const member = (id: string): OnCallMember =>
    [...start.teams.flatMap((t) => t.members), ...start.pic4].find((m) => m.user_id === id) ?? { user_id: id, active: true }

  /** Moves someone to the end of a team (0 to 2) or of PIC4. */
  const add = (list: number | 'pic4', id: string) =>
    setD((s) => {
      const rest = takeOut(s, id)
      return list === 'pic4'
        ? { ...rest, pic4: [...rest.pic4, member(id)] }
        : { ...rest, teams: rest.teams.map((t, i) => (i === list ? { ...t, members: [...t.members, member(id)] } : t)) }
    })

  /** Another workspace brings its own people, except those who already have a place. */
  const chooseWorkspace = (i: number, id: string) => {
    if (id === d.teams[i].workspace_id) return
    const own =
      start.teams.find((t) => t.workspace_id === id)?.members ??
      (start.suggested?.[id] ?? []).filter((u) => users.some((x) => x.id === u)).map(member)
    const others = [...d.teams.filter((_, j) => j !== i).flatMap((t) => t.members), ...d.pic4].map((m) => m.user_id)
    const members = own.filter((m) => !others.includes(m.user_id) && m.user_id !== d.pic5_id)
    up({ teams: d.teams.map((t, j) => (j === i ? { workspace_id: id, members } : t)) })
  }

  /** People in no list who are still on call from today on. PIC5 is left out: that place isn't made of turns. */
  const stillAhead = useMemo(() => {
    const days = new Map<string, OnCallDay[]>()
    for (const x of schedule?.days ?? []) if (x.user_id && x.pic !== 5 && x.day >= schedule!.today) days.set(x.user_id, [...(days.get(x.user_id) ?? []), x])
    return [...days].map(([id, list]) => ({ id, turns: ownTurns(list).length }))
  }, [schedule]).filter((x) => !placeOf(x.id))

  const leave = () => {
    if (!dirty || confirm('Leave without saving your changes?')) navigate('/oncall')
  }

  const check = () => {
    const rest = Number(d.min_rest)
    if (d.min_rest.trim() === '' || !Number.isInteger(rest) || rest < 0 || rest > 30) return 'Fewest free days must be a whole number from 0 to 30.'
    if (d.teams.some((t) => !t.workspace_id)) return 'Choose a workspace for each of the three teams.'
    const empty = d.teams.findIndex((t) => t.members.length === 0)
    if (empty >= 0) return `${teamName(empty)} needs at least one person.`
    if (d.pic4.length === 0) return 'PIC4 needs at least one person.'
    if (!d.pic5_id) return 'Choose who has PIC5.'
    return ''
  }
  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    const p = check()
    setProblem(p)
    if (p) return reset()
    save.mutate({ ...d, min_rest: Number(d.min_rest), source: start.source, turn_days: start.turn_days }, { onSuccess: () => navigate('/oncall') })
  }
  const message = problem || save.error?.message

  const zones = useMemo(() => [...new Set([...Intl.supportedValuesOf('timeZone'), start.tz])].sort(), [start.tz])
  const people = personOptions(users, placeOf)
  const optionsFor = (ids: OnCallMember[]) => people.filter((o) => !ids.some((m) => m.user_id === o.id))
  const five = d.pic5_id ? byId.get(d.pic5_id) : undefined

  return (
    <Page
      title={TITLE}
      actions={
        <>
          <Button type="button" onClick={leave}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form="oncall-settings" disabled={save.isPending}>
            {save.isPending && <Loader2 size={14} className="animate-spin" />} Save
          </Button>
        </>
      }
    >
      <div className="relative -m-4 h-[calc(100%+2rem)] overflow-y-auto p-4 md:-m-6 md:h-[calc(100%+3rem)] md:p-6">
        <form id="oncall-settings" noValidate onSubmit={submit} className="max-w-[1100px] space-y-4">
          <button type="button" onClick={leave} className="inline-flex items-center gap-1 text-sm font-medium text-blue-600 hover:underline">
            <ChevronLeft size={14} /> On-Call
          </button>
          {message && (
            <p role="alert" className="sticky -top-4 z-10 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 shadow-sm md:-top-6">
              {message}
            </p>
          )}

          <Card title="Where do you make the schedule?">
            <div className="grid gap-3 md:grid-cols-2">
              <Choice checked title="In Excel" hint="LajurOps only shows it and finds clashes. The one way to change it is Paste from Excel." />
              <Choice title="In LajurOps" badge="Not available yet" hint="Admins can also plan the rotation, swap turns and change days here." />
            </div>
          </Card>

          <Card title="Turns and rest">
            <div className="grid gap-4 md:grid-cols-2">
              <label className="block text-sm">
                <span className="mb-1 block">Fewest free days before someone changes place</span>
                <input type="number" min={0} max={30} className={clsx(inputCls, 'max-w-20')} value={d.min_rest} onChange={(e) => up({ min_rest: e.target.value })} />
                <span className="mt-1 block text-xs text-slate-500">For example from PIC1 to PIC3. Below this, the app warns. It doesn’t apply to PIC4.</span>
              </label>
              <div className="text-sm">
                <label className="block max-w-xs">
                  <span className="mb-1 block">Time zone</span>
                  <SearchSelect
                    variant="field"
                    icon={Globe}
                    noun="time zones"
                    placeholder="Choose a time zone"
                    value={d.tz}
                    onChange={(tz) => up({ tz })}
                    options={zones.map((z) => ({ id: z, label: z, keywords: [z.slice(z.lastIndexOf('/') + 1).replaceAll('_', ' ')] }))}
                  />
                </label>
                <span className="mt-1 block text-xs text-slate-500">Handover is at midnight here.</span>
              </div>
            </div>
          </Card>

          <Card title="Who is on call">
            <p className="text-sm text-slate-500">
              The import uses this to point out people in an unusual place. It never changes the schedule. Each person is in one list only.
              {!start.configured && ' Start by choosing a workspace for each team: its people are filled in for you.'}
            </p>
            {stillAhead.length > 0 && (
              <p className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-900">
                In no list, but still in the schedule:{' '}
                {stillAhead.map((x, i) => (
                  <span key={x.id}>
                    {i > 0 && ', '}
                    <b title={byId.get(x.id)?.display_name}>{shortName(byId.get(x.id))}</b> with {x.turns} turn{x.turns === 1 ? '' : 's'}
                  </span>
                ))}
                . Change them in Excel and paste again.
              </p>
            )}
            <div className="grid gap-x-4 gap-y-6 sm:grid-cols-2 lg:grid-cols-4">
              {d.teams.map((t, i) => (
                <PeopleList
                  key={i}
                  label={teamName(i)}
                  color={TEAM_CLS[i].border}
                  title={
                    <label>
                      <span className="sr-only">Workspace of team {i + 1}</span>
                      <SearchSelect
                        variant="field"
                        icon={FolderKanban}
                        noun="workspaces"
                        placeholder="Choose a workspace"
                        value={t.workspace_id}
                        onChange={(id) => chooseWorkspace(i, id)}
                        options={workspaces.filter((w) => !d.teams.some((x, j) => j !== i && x.workspace_id === w.id)).map((w) => ({ id: w.id, label: w.name, keywords: [w.key] }))}
                      />
                    </label>
                  }
                  ids={t.members.map((m) => m.user_id)}
                  options={optionsFor(t.members)}
                  onAdd={(id) => add(i, id)}
                  onRemove={(id) => setD((s) => takeOut(s, id))}
                />
              ))}
              <PeopleList
                label="PIC4"
                color="border-slate-500"
                title="PIC4"
                ids={d.pic4.map((m) => m.user_id)}
                options={optionsFor(d.pic4)}
                onAdd={(id) => add('pic4', id)}
                onRemove={(id) => setD((s) => takeOut(s, id))}
              />
            </div>
            <div className="max-w-md text-sm">
              <label className="block">
                <span className="mb-1 flex items-center gap-2">
                  PIC5, every day {d.pic5_id && <GoneBadge user={five} />}
                </span>
                <SearchSelect
                  variant="field"
                  icon={UserRound}
                  noun="people"
                  placeholder={d.pic5_id ? (five ? userName(five) : 'Unknown person') : 'Choose a person'}
                  value={d.pic5_id ?? ''}
                  onChange={(id) => setD((s) => ({ ...takeOut(s, id), pic5_id: id }))}
                  options={people}
                />
              </label>
              <span className="mt-1 block text-xs text-slate-500">Also used when a PIC5 cell in Excel is empty. Choosing someone takes them out of the lists above.</span>
            </div>
          </Card>
        </form>
      </div>
    </Page>
  )
}

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="space-y-3 rounded-lg border border-slate-200 bg-white p-4">
      <h2 className="text-[15px] font-semibold">{title}</h2>
      {children}
    </section>
  )
}

/** Where the schedule is made; only one of the two exists so far. */
function Choice({ title, hint, badge, checked = false }: { title: string; hint: string; badge?: string; checked?: boolean }) {
  return (
    <label className={clsx('flex items-start gap-2.5 rounded-lg border px-3 py-2.5 text-sm', checked ? 'border-blue-600 bg-blue-50' : 'cursor-not-allowed border-slate-200 bg-slate-50')}>
      <input type="radio" name="source" className="mt-0.5 h-4 w-4 shrink-0" checked={checked} disabled={!checked} readOnly />
      <span>
        <span className={clsx('font-semibold', !checked && 'text-slate-600')}>{title}</span>
        {badge && <span className="ml-2 rounded bg-slate-200 px-1.5 py-0.5 text-[11px] font-medium text-slate-700">{badge}</span>}
        <span className="block text-slate-500">{hint}</span>
      </span>
    </label>
  )
}
