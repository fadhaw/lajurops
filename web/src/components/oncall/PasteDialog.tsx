import { useEffect, useRef, useState } from 'react'
import clsx from 'clsx'
import { CheckCircle2, X } from 'lucide-react'
import { Button, Field, inputCls } from '../ui'
import { PasteCheck, people, type Imported } from './PasteCheck'
import { count } from './schedule'

const EXAMPLE = [
  ['Date Start', '7 Dec 2026'],
  ['Date End', '9 Dec 2026'],
  ['PIC 1', 'BBR'],
  ['PIC 2', 'LMT'],
  ['PIC 3', 'LWB'],
  ['PIC 4', 'OHD'],
  ['PIC 5', 'AAN'],
]

/** Paste from Excel: reads the copied rows, previews them and imports. Admins only. */
export function PasteDialog({ onClose }: { onClose: () => void }) {
  const [text, setText] = useState('')
  const [checking, setChecking] = useState(false)
  /** Who the asked names are, by their key; kept when the paste is edited. */
  const [answers, setAnswers] = useState<Record<string, string>>({})
  const [saving, setSaving] = useState(false)
  const [done, setDone] = useState<Imported | null>(null)
  const pasted = useRef(false)

  const close = () => {
    if (saving) return
    if (!done && text.trim() && !confirm('Close without importing? The rows you pasted are thrown away.')) return
    onClose()
  }

  // Escape closes an open list of people first.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || document.querySelector('[data-floating-ui-portal] > *')) return
      e.preventDefault()
      close()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  })

  const title = done ? 'Imported' : checking ? 'Check before importing' : 'Paste from Excel'
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-slate-900/40 p-2 sm:p-4" onMouseDown={close}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={clsx('flex max-h-full w-full flex-col rounded-xl bg-white text-sm shadow-2xl', checking && !done ? 'max-w-6xl' : 'max-w-2xl sm:mt-[6vh]')}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3 sm:px-5">
          <h2 className="text-base font-semibold">{title}</h2>
          <Button variant="ghost" onClick={close} disabled={saving} aria-label="Close">
            <X size={16} />
          </Button>
        </div>

        {done ? (
          <Done {...done} onClose={onClose} />
        ) : checking ? (
          <PasteCheck
            text={text}
            answers={answers}
            onAnswer={(key, id) => setAnswers((a) => ({ ...a, [key]: id }))}
            onBack={() => setChecking(false)}
            onCancel={close}
            saving={saving}
            onSaving={setSaving}
            onDone={setDone}
          />
        ) : (
          <form
            className="relative space-y-4 overflow-y-auto p-4 sm:p-5"
            onSubmit={(e) => {
              e.preventDefault()
              if (text.trim()) setChecking(true)
            }}
          >
            <p className="text-slate-600">Select the rows in your spreadsheet, copy them, and paste them below. You see every change before it is saved.</p>
            <div className="overflow-x-auto rounded-lg border border-slate-200" tabIndex={0} role="region" aria-label="Expected columns">
              <table className="w-full text-left text-xs whitespace-nowrap">
                <thead className="bg-slate-100">
                  <tr>
                    {EXAMPLE.map(([head]) => (
                      <th key={head} className="px-2.5 py-1.5 font-semibold">
                        {head}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    {EXAMPLE.map(([head, cell]) => (
                      <td key={head} className="px-2.5 py-1.5">
                        {cell}
                      </td>
                    ))}
                  </tr>
                </tbody>
              </table>
            </div>
            <Field label="Cells from Excel">
              <textarea
                autoFocus
                rows={8}
                wrap="off"
                spellCheck={false}
                placeholder="Paste here"
                className={clsx(inputCls, 'font-mono')}
                value={text}
                // A first paste goes straight to the check; a paste into other text may not be finished.
                onPaste={() => (pasted.current = !text.trim())}
                onChange={(e) => {
                  setText(e.target.value)
                  if (pasted.current && e.target.value.includes('\t')) setChecking(true)
                  pasted.current = false
                }}
              />
            </Field>
            <ul className="list-disc space-y-0.5 pl-5 text-xs text-slate-500">
              <li>The header row is optional. With one, the PIC columns can be in any order.</li>
              <li>Date End is the last day on call.</li>
              <li>Dates can look like 7 Dec 2026, 7-Dec-26 or 7/12/2026, which is read as 7 December.</li>
              <li>Use initials, full names, usernames or email addresses.</li>
              <li>An empty PIC 5 is the usual person. Any other empty cell keeps who is there now.</li>
            </ul>
            <div className="flex justify-end gap-2">
              <Button type="button" onClick={close}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" disabled={!text.trim()}>
                Check the rows
              </Button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}

function Done({ result, notified, initials, onClose }: Imported & { onClose: () => void }) {
  return (
    <div className="space-y-4 p-4 sm:p-5">
      <div className="flex gap-2" role="status">
        <CheckCircle2 size={18} className="mt-px shrink-0 text-emerald-600" />
        <div className="space-y-1">
          <p className="font-medium text-slate-800">{result.changed_days ? `${count(result.changed_days, 'day')} changed in the schedule.` : 'The schedule stays the same.'}</p>
          {initials > 0 && <p className="text-slate-600">Initials saved for {people(initials)}.</p>}
          {result.notify_count > 0 && (
            <p className="text-slate-600">
              {notified ? `${people(result.notify_count)} ${result.notify_count === 1 ? 'gets' : 'get'} a notification in LajurOps, unless they switched it off.` : 'Nobody was notified.'}
            </p>
          )}
        </div>
      </div>
      <div className="flex justify-end">
        <Button autoFocus variant="primary" onClick={onClose}>
          Done
        </Button>
      </div>
    </div>
  )
}
