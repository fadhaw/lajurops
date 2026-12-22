import { useMemo, useState } from 'react'
import clsx from 'clsx'
import { AlertTriangle, ChevronDown, ChevronRight, CircleAlert } from 'lucide-react'
import { shortName, type ImportRowResult, type ImportStatus } from '../../lib/oncall'
import type { PasteRow } from '../../lib/oncallImport'
import type { User } from '../../lib/types'
import { userName } from '../ui'
import { formatDay, formatSpan, PICS } from './schedule'

export interface CheckedRow {
  row: PasteRow
  /** From the server; missing if the row can't be read yet. */
  result: ImportRowResult | undefined
  problems: string[]
  status: ImportStatus | 'problem' | 'checking'
}

const STATUS: Record<CheckedRow['status'], { label: string; cls: string }> = {
  new: { label: 'New', cls: 'bg-emerald-100 text-emerald-800' },
  changed: { label: 'Changed', cls: 'bg-blue-100 text-blue-800' },
  same: { label: 'No change', cls: 'bg-slate-100 text-slate-600' },
  past: { label: 'In the past', cls: 'bg-slate-100 text-slate-600' },
  problem: { label: 'Problem', cls: 'bg-red-100 text-red-800' },
  checking: { label: 'Checking…', cls: 'bg-slate-100 text-slate-600' },
}

/** Rows in a row that nothing happens to, and nothing is said about. */
const quiet = (r: CheckedRow) => (r.status === 'past' || r.status === 'same') && !r.result?.warnings.length
const FOLD_FROM = 3

/** The pasted rows, with long runs of past or unchanged ones folded. On phones every row is a card. */
export function PasteTable({ rows, byId, initials, busy }: { rows: CheckedRow[]; byId: Map<string, User>; initials: Record<string, string>; busy: boolean }) {
  const [open, setOpen] = useState<Set<number>>(new Set())
  const groups = useMemo(() => {
    const out: CheckedRow[][] = []
    for (const r of rows) {
      const last = out.at(-1)
      if (last && quiet(r) && quiet(last[0]) && last[0].status === r.status) last.push(r)
      else out.push([r])
    }
    return out
  }, [rows])
  const toggle = (line: number) =>
    setOpen((o) => {
      const next = new Set(o)
      if (!next.delete(line)) next.add(line)
      return next
    })

  return (
    <table className={clsx('block w-full text-left transition-opacity md:table', busy && 'opacity-60')} aria-label="Rows to import" aria-busy={busy}>
      <thead className="hidden md:table-header-group">
        <tr>
          {['Row', 'Dates', ...PICS.map((p) => `PIC${p}`), 'Result'].map((h) => (
            <th key={h} className="sticky -top-5 z-10 bg-slate-100 px-2.5 py-1.5 text-xs font-semibold">
              {h}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block space-y-2 md:table-row-group">
        {groups.flatMap((g) => {
          const line = g[0].row.line
          const show = g.length < FOLD_FROM || open.has(line)
          const list = show ? g.map((r) => <Row key={r.row.line} r={r} byId={byId} initials={initials} />) : []
          if (g.length < FOLD_FROM) return list
          return [
            <tr key={`fold-${line}`} className="block md:table-row">
              <td colSpan={8} className="block border-slate-200 md:table-cell md:border-t">
                <button type="button" aria-expanded={show} onClick={() => toggle(line)} className="flex w-full items-center gap-1.5 rounded px-1 py-2 text-left text-slate-600 hover:bg-slate-50">
                  {show ? <ChevronDown size={14} className="shrink-0" /> : <ChevronRight size={14} className="shrink-0" />}
                  <span>
                    {g.length} rows {g[0].status === 'past' ? 'in the past, left as they are' : 'without a change'}, {dates(g[0].row.start!, g.at(-1)!.row.end!)}
                  </span>
                </button>
              </td>
            </tr>,
            ...list,
          ]
        })}
      </tbody>
    </table>
  )
}

const dates = (from: string, to: string) => `${formatSpan(from, to)}, ${formatDay(to, 'yyyy')}`

function Row({ r: { row, result, problems, status }, byId, initials }: { r: CheckedRow; byId: Map<string, User>; initials: Record<string, string> }) {
  const td = 'flex gap-2 px-2.5 py-1 md:table-cell md:border-t md:border-slate-200 md:py-1.5'
  const label = (text: string) => <span className="w-12 shrink-0 text-xs leading-5 text-slate-500 md:hidden">{text}</span>
  const person = (id: string) => {
    const u = byId.get(id)
    return { short: shortName(u && { ...u, initial: u.initial ?? initials[id] ?? null }), name: userName(u ?? { display_name: 'Unknown person', username: '' }) }
  }
  return (
    <tr
      id={`paste-row-${row.line}`}
      className={clsx('block rounded-lg border border-slate-200 py-1 align-top md:table-row md:border-0', problems.length > 0 && 'bg-red-50', (status === 'past' || status === 'same') && 'text-slate-500')}
    >
      <td className={clsx(td, 'text-slate-500')}>
        <span className="md:hidden">Row</span>
        {row.line}
      </td>
      <td className={clsx(td, 'font-medium')}>
        {label('Dates')}
        {row.start && row.end ? <span className="whitespace-nowrap">{dates(row.start, row.end)}</span> : row.dates || '–'}
      </td>
      {PICS.map((pic, i) => {
        const cell = row.cells[i]
        const place = result?.people.find((p) => p.pic === pic)
        const id = place ? place.user_id : cell.user_id
        const who = id && person(id)
        const was = place?.was_id && person(place.was_id)
        const wrong = result?.errors.some((e) => e.pic === pic)
        return (
          <td key={pic} className={clsx(td, wrong && 'md:bg-red-100', was && !wrong && 'md:bg-blue-50')}>
            {label(`PIC${pic}`)}
            <div className="min-w-0">
              {who ? (
                <>
                  <b className="font-semibold">{who.short}</b> <span className="text-xs text-slate-600 md:block">{who.name}</span>
                </>
              ) : cell.text ? (
                <b className="font-semibold break-words text-red-700">{cell.text}?</b>
              ) : (
                <span className="text-slate-500">{place ? 'Empty' : '–'}</span>
              )}
              {was && (
                <div className="text-xs text-slate-600">
                  instead of <b className="font-semibold">{was.short}</b> {was.name}
                </div>
              )}
            </div>
          </td>
        )
      })}
      <td className={clsx(td, 'md:w-60')}>
        {label('Result')}
        <div className="min-w-0 space-y-1">
          <span className={clsx('inline-block rounded px-1.5 py-0.5 text-xs font-semibold', STATUS[status].cls)}>{STATUS[status].label}</span>
          {problems.map((m, i) => (
            <p key={i} className="flex gap-1 text-xs text-red-800">
              <CircleAlert size={12} className="mt-0.5 shrink-0" /> {m}
            </p>
          ))}
          {result?.warnings.map((w, i) => (
            <p key={i} className="flex gap-1 text-xs text-amber-800">
              <AlertTriangle size={12} className="mt-0.5 shrink-0" /> {w.message}
            </p>
          ))}
        </div>
      </td>
    </tr>
  )
}
