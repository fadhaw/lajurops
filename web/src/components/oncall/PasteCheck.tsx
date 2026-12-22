import { useEffect, useMemo, useRef, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { AlertTriangle, Loader2, UserRound } from 'lucide-react'
import { ApiError } from '../../lib/api'
import { previewOnCallImport, useImportOnCall, type ImportInput, type ImportResultOnCall } from '../../lib/oncall'
import { newInitials, readableRows, readPaste, similarPeople, type AskedName } from '../../lib/oncallImport'
import { useUsers } from '../../lib/queries'
import type { User } from '../../lib/types'
import { SearchSelect } from '../SearchSelect'
import { Avatar, Button, userName } from '../ui'
import { PasteTable, type CheckedRow } from './PasteTable'
import { count, formatDay, formatSpan } from './schedule'

export interface Imported {
  result: ImportResultOnCall
  notified: boolean
  /** How many people got their initials with it. */
  initials: number
}

export const people = (n: number) => (n === 1 ? '1 person' : `${n} people`)

/** Step 2: what the server says about the rows, and questions about names it can't know. */
export function PasteCheck({
  text,
  answers,
  onAnswer,
  onBack,
  onCancel,
  saving,
  onSaving,
  onDone,
}: {
  text: string
  answers: Record<string, string>
  onAnswer: (key: string, userId: string) => void
  onBack: () => void
  onCancel: () => void
  saving: boolean
  onSaving: (saving: boolean) => void
  onDone: (done: Imported) => void
}) {
  const { byId, data, error: usersError, refetch: refetchUsers } = useUsers()
  const all = useMemo(() => data ?? [], [data])
  const paste = useMemo(() => readPaste(text, all, answers), [text, all, answers])
  const input = useMemo<ImportInput>(() => ({ rows: readableRows(paste), initials: newInitials(paste.asked, all), notify: false }), [paste, all])
  // The rows are the key, so an older answer never shows up for newer rows.
  const preview = useQuery({
    queryKey: ['oncall-import', input],
    queryFn: () => previewOnCallImport(input),
    enabled: !!data && input.rows.length > 0,
    placeholderData: keepPreviousData,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
  })
  const save = useImportOnCall()
  const [tell, setTell] = useState(true)
  const [notice, setNotice] = useState('')
  const top = useRef<HTMLDivElement>(null)
  useEffect(() => top.current?.focus(), [])

  const rows = useMemo<CheckedRow[]>(() => {
    const sent = new Set(input.rows.map((r) => r.line))
    const results = new Map(preview.data?.rows.map((r) => [r.line, r]))
    return paste.rows.map((row) => {
      let result = sent.has(row.line) ? results.get(row.line) : undefined
      // The server sees a gap where a row wasn't sent yet.
      if (result && sent.size < paste.rows.length) result = { ...result, warnings: result.warnings.filter((w) => w.code !== 'gap') }
      const unnamed = [...new Set(row.cells.filter((c) => c.text && !c.user_id).map((c) => c.text))]
      const problems = [...row.problems, ...unnamed.map((t) => `Who is “${t}”?`), ...(result?.errors.map((e) => e.message) ?? [])]
      return { row, result, problems, status: problems.length ? 'problem' : (result?.status ?? 'checking') }
    })
  }, [paste, input, preview.data])

  if (!data) {
    return (
      <p className="flex items-center gap-2 p-5 text-slate-500">
        {usersError ? usersError.message : <><Loader2 size={14} className="animate-spin" /> Reading the rows…</>}
      </p>
    )
  }

  const unanswered = paste.asked.filter((a) => !a.user_id).length
  const bad = rows.filter((r) => r.row.problems.length || r.result?.errors.length).length
  const initials = Object.keys(input.initials).length
  const { notify_count = 0, changed_days = 0, version } = preview.data ?? {}
  const checked = !!preview.data && !preview.isFetching && !preview.error
  const complete = !paste.problem && !unanswered && !bad
  const reason =
    paste.problem ? 'Nothing to import'
    : bad || unanswered ? [bad && `fix ${count(bad, 'row')}`, unanswered && `choose who ${unanswered === 1 ? 'one name is' : `${unanswered} names are`}`].filter(Boolean).join(' and ').replace(/^./, (c) => c.toUpperCase()) + ' first'
    : preview.error ? 'The rows aren’t checked yet'
    : !checked ? 'Checking the rows…'
    : !initials && rows.every((r) => r.status === 'same' || r.status === 'past') ? 'Nothing would change'
    : ''

  const run = async () => {
    setNotice('')
    onSaving(true)
    try {
      const notify = tell && notify_count > 0
      const result = await save.mutateAsync({ ...input, notify, version })
      onDone({ result, notified: notify, initials })
    } catch (e) {
      const status = e instanceof ApiError ? e.status : 0
      setNotice(
        status === 409
          ? 'The schedule changed while you were checking, so nothing was imported. The rows are now checked against the new schedule. Look at them again before you import.'
          : `Nothing was imported. ${(e as Error).message}`,
      )
      if (status === 409) preview.refetch()
      if (status === 400) await Promise.all([refetchUsers(), preview.refetch()]) // someone else may have those initials by now
    } finally {
      onSaving(false)
    }
  }

  return (
    <>
      <div ref={top} tabIndex={-1} className="relative min-h-0 flex-1 space-y-4 overflow-y-auto p-4 focus:outline-none sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-slate-600">
            {rows.length > 0 && `${count(rows.length, 'row')}${datesOf(rows)}. `}Nothing is saved yet.
          </p>
          <Button onClick={onBack} disabled={saving}>
            Edit or paste again
          </Button>
        </div>
        {paste.problem && <Warning>{paste.problem}</Warning>}
        {paste.asked.length > 0 && (
          <fieldset disabled={saving} className="min-w-0 rounded-lg border border-amber-200 bg-amber-50 p-3" aria-label="Names to match">
            <h3 className="font-semibold text-amber-900">{unanswered === 0 ? 'Names you matched' : unanswered === 1 ? 'One name isn’t known yet. Who is it?' : `${unanswered} names aren’t known yet. Who are they?`}</h3>
            <p className="text-xs text-amber-800">Your answer is used for all rows. New initials are saved with the import.</p>
            <ul className="mt-2 space-y-2">
              {paste.asked.map((a) => (
                <WhoIs key={a.key} asked={a} users={all} code={a.user_id ? input.initials[a.user_id] : undefined} onAnswer={(id) => onAnswer(a.key, id)} />
              ))}
            </ul>
          </fieldset>
        )}
        {preview.error && (
          <Warning>
            Can’t check the rows. {preview.error.message}{' '}
            <button type="button" className="font-semibold underline" onClick={() => preview.refetch()}>
              Try again
            </button>
          </Warning>
        )}
        {rows.length > 0 && (
          <>
            <Summary rows={rows} changedDays={complete && checked ? changed_days : null} />
            <PasteTable rows={rows} byId={byId} initials={input.initials} busy={preview.isFetching} />
          </>
        )}
      </div>

      <div className="space-y-2 border-t border-slate-200 px-4 py-3 sm:px-5">
        {notice && (
          <div role="alert">
            <Warning>{notice}</Warning>
          </div>
        )}
        <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-2">
          {complete && notify_count > 0 && (
            <label className="mr-auto flex items-center gap-2">
              <input type="checkbox" className="h-4 w-4 accent-blue-600" checked={tell} onChange={(e) => setTell(e.target.checked)} disabled={saving} />
              Notify {people(notify_count)} in LajurOps
            </label>
          )}
          <span id="paste-reason" role="status" className="text-slate-600">
            {reason}
          </span>
          <div className="flex gap-2">
            <Button onClick={onCancel} disabled={saving}>
              Cancel
            </Button>
            <Button variant="primary" onClick={run} disabled={!!reason || saving} aria-describedby="paste-reason">
              {saving && <Loader2 size={14} className="animate-spin" />}
              Import
            </Button>
          </div>
        </div>
      </div>
    </>
  )
}

/** ", Dec 7–Jan 2, 2027" */
function datesOf(rows: CheckedRow[]) {
  const starts = rows.flatMap((r) => r.row.start ?? []).sort()
  const ends = rows.flatMap((r) => r.row.end ?? []).sort()
  return starts.length ? `, ${formatSpan(starts[0], ends.at(-1)!)}, ${formatDay(ends.at(-1)!, 'yyyy')}` : ''
}

function Warning({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex gap-2 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
      <AlertTriangle size={14} className="mt-0.5 shrink-0" />
      <span>{children}</span>
    </div>
  )
}

function WhoIs({ asked, users, code, onAnswer }: { asked: AskedName; users: User[]; code?: string; onAnswer: (id: string) => void }) {
  const options = useMemo(() => {
    const present = users.filter((u) => !u.deleted_at)
    const similar = new Set(similarPeople(asked.text, present))
    return present
      .sort((a, b) => Number(similar.has(b)) - Number(similar.has(a)) || userName(a).localeCompare(userName(b)))
      .map((u) => ({
        id: u.id,
        label: userName(u),
        keywords: [u.username, u.email, u.initial ?? ''],
        dimmed: !u.active,
        row: (
          <>
            <Avatar user={u} />
            <span className="min-w-0 flex-1 truncate text-slate-800">
              {userName(u)} {u.initial && <span className="text-xs text-slate-500">{u.initial}</span>}
            </span>
            {(!u.active || similar.has(u)) && <span className="shrink-0 text-xs text-slate-500">{u.active ? 'Similar name' : 'Inactive'}</span>}
          </>
        ),
      }))
  }, [asked.text, users])
  const lines = asked.lines.slice(0, 5).join(', ') + (asked.lines.length > 5 ? ` and ${asked.lines.length - 5} more` : '')
  return (
    <li className="grid items-center gap-x-3 gap-y-1 sm:grid-cols-[minmax(0,1fr)_18rem]">
      <div className="min-w-0 break-words">
        <b>{asked.text}</b> <span className="text-xs text-slate-600">{asked.lines.length === 1 ? 'row' : 'rows'} {lines}</span>
        {code && <p className="text-xs text-slate-600">{code} is saved as their initials.</p>}
      </div>
      <div role="group" aria-label={`Who is ${asked.text}?`}>
        <SearchSelect variant="field" value={asked.user_id ?? ''} onChange={onAnswer} options={options} icon={UserRound} placeholder="Choose a person" noun="people" />
      </div>
    </li>
  )
}

function Summary({ rows, changedDays }: { rows: CheckedRow[]; changedDays: number | null }) {
  const n = (status: CheckedRow['status']) => rows.filter((r) => r.status === status).length
  const warnings = rows.flatMap((r) => (r.problems.length ? [] : (r.result?.warnings ?? [])))
  const clashes = warnings.filter((w) => w.code === 'clash').length
  const other = warnings.length - clashes
  const bad = rows.filter((r) => r.status === 'problem')
  const counts = [
    [n('new'), 'new'],
    [n('changed'), 'changed'],
    [n('same'), 'without a change'],
    [n('past'), 'in the past, left as they are'],
  ] as const
  return (
    <ul className="space-y-0.5 text-slate-700">
      {bad.length > 0 && (
        <li className="font-medium text-red-700">
          {bad.length === 1 ? 'A row has a problem' : `${bad.length} rows have a problem`}:{' '}
          {bad.slice(0, 10).map((r, i) => (
            <span key={r.row.line}>
              {i > 0 && ', '}
              <button type="button" className="underline" onClick={() => document.getElementById(`paste-row-${r.row.line}`)?.scrollIntoView({ block: 'center' })}>
                row {r.row.line}
              </button>
            </span>
          ))}
          {bad.length > 10 && ` and ${bad.length - 10} more`}
        </li>
      )}
      {counts.some(([c]) => c > 0) && (
        <li>
          Rows: {counts.filter(([c]) => c > 0).map(([c, label]) => `${c} ${label}`).join(' · ')}
          {changedDays ? <b> · {count(changedDays, 'day')} would change</b> : null}
        </li>
      )}
      {clashes > 0 && <li>{count(clashes, 'clash')} with important work. You can solve {clashes === 1 ? 'it' : 'them'} after importing, in the Clashes tab.</li>}
      {other > 0 && <li>{count(other, clashes ? 'other warning' : 'warning')}. Warnings don’t stop the import.</li>}
    </ul>
  )
}
