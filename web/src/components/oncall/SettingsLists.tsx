import clsx from 'clsx'
import { Plus, X } from 'lucide-react'
import { useUsers } from '../../lib/queries'
import type { User } from '../../lib/types'
import { SearchSelect, type SearchOption } from '../SearchSelect'
import { userName } from '../ui'

/** Initials and full name; without initials only the name. */
function Person({ user }: { user: User | undefined }) {
  if (!user) return <span className="min-w-0 flex-1 truncate text-slate-500">Unknown person</span>
  return (
    <span className="min-w-0 flex-1 truncate text-slate-600" title={userName(user)}>
      {user.initial && <span className="mr-1.5 font-semibold text-slate-800">{user.initial}</span>}
      {userName(user)}
    </span>
  )
}

/** Marks people who can't sign in any more. */
export function GoneBadge({ user }: { user: User | undefined }) {
  if (user?.active && !user.deleted_at) return null
  return <span className="shrink-0 rounded bg-amber-100 px-1.5 py-0.5 text-[11px] font-medium text-amber-800">{!user || user.deleted_at ? 'Deleted' : 'Inactive'}</span>
}

/** People to choose from: first those in no list, then the others with the list they'd be moved from. */
export function personOptions(users: User[], placeOf: (id: string) => string | undefined): SearchOption[] {
  return users.map((u) => {
    const from = placeOf(u.id)
    return {
      id: u.id,
      label: [u.initial, userName(u)].filter(Boolean).join(' '),
      keywords: [userName(u), u.username],
      dimmed: !!from,
      row: (
        <>
          <Person user={u} />
          {from && <span className="max-w-[45%] shrink-0 truncate text-xs text-slate-500">in {from}</span>}
        </>
      ),
    }
  })
}

/** One place's people, with a way to add and remove them. */
export function PeopleList({
  title,
  label,
  color,
  ids,
  options,
  onAdd,
  onRemove,
}: {
  title: React.ReactNode
  /** The list's name for screen readers. */
  label: string
  /** Border colour class under the title. */
  color: string
  ids: string[]
  options: SearchOption[]
  onAdd: (id: string) => void
  onRemove: (id: string) => void
}) {
  const { byId } = useUsers()
  return (
    <section aria-label={label} className="min-w-0">
      <div className={clsx('flex min-h-[42px] items-center gap-2 border-b-2 pb-1.5', color)}>
        <div className="min-w-0 flex-1 text-sm font-semibold">{title}</div>
        <span className="shrink-0 text-xs text-slate-500">{ids.length === 1 ? '1 person' : `${ids.length} people`}</span>
      </div>
      <ul className="mb-2 text-sm">
        {ids.map((id) => {
          const user = byId.get(id)
          return (
            <li key={id} className="flex items-center gap-1.5 border-b border-slate-100 py-1">
              <Person user={user} />
              <GoneBadge user={user} />
              <button
                type="button"
                className="shrink-0 rounded p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-800"
                title="Remove"
                aria-label={`Remove ${user ? userName(user) : 'unknown person'}`}
                onClick={(e) => {
                  // Keep keyboard users in the list: this button is about to go.
                  const li = e.currentTarget.closest('li')
                  const next = li?.nextElementSibling ?? li?.previousElementSibling
                  next?.querySelector('button')?.focus()
                  onRemove(id)
                }}
              >
                <X size={14} />
              </button>
            </li>
          )
        })}
      </ul>
      <label>
        <span className="sr-only">Add someone to {label}</span>
        <SearchSelect variant="field" icon={Plus} noun="people" placeholder="Add a person…" value="" onChange={onAdd} options={options} />
      </label>
    </section>
  )
}
