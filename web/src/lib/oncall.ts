import { useMemo } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './api'
import type { Priority, User } from './types'

// The on-call schedule (docs/design/oncall.md). Days are 'yyyy-MM-dd' in the
// bureau's time zone, never Date objects: compare and sort them as strings.

export type Pic = 1 | 2 | 3 | 4 | 5

/** Who holds one place on one day. */
export interface OnCallDay {
  day: string
  pic: Pic
  /** The team; null for PIC4 and PIC5, or a person who is in no team. */
  workspace_id: string | null
  /** First day of the turn this day belongs to. */
  turn_start: string
  planned_id: string | null
  /** null: nobody assigned (their account was deleted). */
  user_id: string | null
  /** The admin who changed it by hand after the plan. */
  changed_by: string | null
}

export interface OnCallSchedule {
  /** Today in the bureau's time zone. */
  today: string
  /** false until an admin has set up on-call; days is then empty. */
  configured: boolean
  /** The bureau's time zone, for the times of clashing tasks. */
  tz: string
  source: OnCallSource
  pasted_at: string | null
  pasted_by: string | null
  /** Team names, also for people who can't open the workspace. */
  teams: { workspace_id: string; name: string }[]
  /** By day, then PIC. */
  days: OnCallDay[]
}

/** Where the schedule is made. */
export type OnCallSource = 'excel' | 'app'

export interface ClashTask {
  id: string
  key: string
  title: string
  priority: Priority
  start_at: string
  end_at: string
}

/** One person's turn that falls on important work. */
export interface OnCallClash {
  /** The first day of the row where the person's own turn starts; the turn can go on in the next rows. */
  turn_start: string
  pic: Pic
  user_id: string
  workspace_id: string | null
  /** All days this person has in the turn, today or later. */
  days: string[]
  tasks: ClashTask[]
}

export interface SwapSpan {
  turn_start: string
  pic: Pic
  days: string[]
}

/** A teammate who can trade without a clash for either person. */
export interface OnCallSwap {
  user_id: string
  /** The days they would take over. */
  takes: SwapSpan
  /** The days they would give back; null when only one day is handed over. */
  gives: SwapSpan | null
}

export interface OnCallMember {
  user_id: string
  active: boolean
}

export interface OnCallTeam {
  workspace_id: string
  name: string
  members: OnCallMember[]
}

export interface OnCallSettings {
  configured: boolean
  source: OnCallSource
  tz: string
  turn_days: number
  min_rest: number
  /** In the order of the first round. */
  teams: OnCallTeam[]
  pic4: OnCallMember[]
  pic5_id: string | null
  /** Workspace id -> its editors, to start a new team's list from (admins only, else null). */
  suggested: Record<string, string[]> | null
}

/** PUT replaces everything; the lists keep the order they are sent in. */
export interface OnCallSettingsInput {
  source: OnCallSource
  tz: string
  turn_days: number
  min_rest: number
  teams: { workspace_id: string; members: OnCallMember[] }[]
  pic4: OnCallMember[]
  pic5_id: string | null
}

/** One pasted row: a turn from start to end (the last day on call). */
export interface ImportRow {
  /** The row's number in the pasted text, echoed back. */
  line: number
  start: string
  end: string
  /** PIC1 to PIC5; null for an empty cell. */
  people: (string | null)[]
}

export interface ImportInput {
  rows: ImportRow[]
  /** Initials to save for people who have none: user id -> 'ABC'. */
  initials: Record<string, string>
  notify: boolean
  /** From the preview; the save is refused (409) if the schedule changed since. */
  version?: string
}

export type ImportStatus = 'new' | 'changed' | 'same' | 'past'

export interface ImportIssue {
  code:
    | 'bad_range' | 'too_long' | 'same_day' | 'two_places' | 'nobody' | 'unknown_person' // errors
    | 'clash' | 'overwrites_change' | 'same_team' | 'not_pic4' | 'gap' | 'short_rest' // warnings
  /** A sentence to show as it is. */
  message: string
  /** The place it is about; null for the whole row. */
  pic: Pic | null
}

export interface ImportRowResult {
  line: number
  status: ImportStatus
  /** Always five. was_id: who holds the place now, if someone else does. */
  people: { pic: Pic; user_id: string | null; was_id: string | null }[]
  errors: ImportIssue[]
  warnings: ImportIssue[]
}

export interface ImportResultOnCall {
  version: string
  rows: ImportRowResult[]
  /** Days that are added or get someone else. */
  changed_days: number
  /** People whose own days change, without the admin who imports. */
  notify_count: number
  saved: boolean
}

// --- queries ---

const key = ['oncall']

/** The whole schedule; about 1,800 rows a year. */
export const useOnCallSchedule = () => useQuery({ queryKey: [...key, 'days'], queryFn: () => api<OnCallSchedule>('/oncall/days') })

/** Turns from today on that fall on important work: everyone's for admins, else your own. */
export const useOnCallClashes = (enabled = true) => useQuery({ queryKey: [...key, 'clashes'], queryFn: () => api<OnCallClash[]>('/oncall/clashes'), enabled })

/** Who could take over someone's part of a turn, best first. */
export const useOnCallSwaps = (turnStart: string, pic: Pic, userId: string, enabled = true) =>
  useQuery({ queryKey: [...key, 'swaps', turnStart, pic, userId], queryFn: () => api<OnCallSwap[]>('/oncall/swaps', { query: { turn: turnStart, pic, user: userId } }), enabled })

/** Teammates who could do a task instead of someone who is on call then, best first. */
export const useOnCallFree = (userId: string, start: string, end: string, taskId?: string) =>
  useQuery({ queryKey: [...key, 'free', userId, start, end, taskId], queryFn: () => api<string[]>('/oncall/free', { query: { user: userId, start, end, task: taskId } }) })

export const useOnCallSettings = () => useQuery({ queryKey: [...key, 'settings'], queryFn: () => api<OnCallSettings>('/oncall/settings') })

export function useSaveOnCallSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: OnCallSettingsInput) => api<OnCallSettings>('/oncall/settings', { method: 'PUT', body: input }),
    onSuccess: (data) => qc.setQueryData([...key, 'settings'], data),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  })
}

/** Checks the rows without saving anything. */
export const previewOnCallImport = (input: ImportInput) =>
  api<ImportResultOnCall>('/oncall/import', { method: 'POST', query: { dry_run: true }, body: input })

export function useImportOnCall() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: ImportInput) => api<ImportResultOnCall>('/oncall/import', { method: 'POST', body: input }),
    // Also when it is refused, because the schedule changed in the meantime.
    onSettled: () => {
      qc.invalidateQueries({ queryKey: key })
      qc.invalidateQueries({ queryKey: ['users'] }) // initials may have been saved
      qc.invalidateQueries({ queryKey: ['admin-users'] })
    },
  })
}

/** Sets or clears (null) someone's initials; id is the user's LajurOps id, not Keycloak's. */
export function useSetInitial() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, initial }: { id: string; initial: string | null }) => api<User>(`/users/${id}/initial`, { method: 'PATCH', body: { initial } }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['admin-users'] })
    },
  })
}

// --- turns ---

/** The day a moment falls on in a time zone. */
const dayIn = (ms: number, tz: string) => new Date(ms).toLocaleDateString('sv-SE', { timeZone: tz })

/** The first and last day a task touches; ending at midnight doesn't touch the next day. */
export const taskDays = (start: string, end: string, tz: string) => [dayIn(Date.parse(start), tz), dayIn(Math.max(Date.parse(end) - 1, Date.parse(start)), tz)]

export const placeKey = (day: string, pic: Pic) => `${day}/${pic}`

/** The important work of whoever has a place, on each day it falls on: see placeKey. */
export function workByPlace(clashes: OnCallClash[], tz: string): Map<string, ClashTask[]> {
  const out = new Map<string, ClashTask[]>()
  for (const c of clashes) {
    for (const t of c.tasks) {
      const [first, last] = taskDays(t.start_at, t.end_at, tz)
      for (const day of c.days) if (day >= first && day <= last) out.set(placeKey(day, c.pic), [...(out.get(placeKey(day, c.pic)) ?? []), t])
    }
  }
  return out
}

export interface Turn {
  start: string
  end: string
  /** The days of each place, by PIC. */
  pics: Record<Pic, OnCallDay[]>
}

/** The schedule as rows of the spreadsheet: one per turn, in date order. */
export function groupTurns(days: OnCallDay[]): Turn[] {
  const turns = new Map<string, Turn>()
  for (const d of days) {
    let t = turns.get(d.turn_start)
    if (!t) turns.set(d.turn_start, (t = { start: d.turn_start, end: d.day, pics: { 1: [], 2: [], 3: [], 4: [], 5: [] } }))
    if (d.day > t.end) t.end = d.day
    t.pics[d.pic].push(d)
  }
  return [...turns.values()].sort((a, b) => (a.start < b.start ? -1 : 1))
}

export const useTurns = (days: OnCallDay[] | undefined) => useMemo(() => groupTurns(days ?? []), [days])

/** How the On-Call page calls someone: initials, or the first name without them. */
export const shortName = (u: Pick<User, 'initial' | 'display_name' | 'username'> | undefined) =>
  u?.initial ?? ((u?.display_name || u?.username)?.split(' ')[0] ?? 'Nobody')
