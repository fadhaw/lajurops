import type { ImportRow } from './oncall'
import type { User } from './types'

// Reads the rows an admin copied from the on-call spreadsheet
// (docs/design/oncall.md, "Importing from Excel"). It only judges what it can't
// read: a date, or a name it doesn't know. All other checks are the server's.
// Only type imports here, so that Node can run the tests without a build.

type Person = Pick<User, 'id' | 'username' | 'email' | 'display_name' | 'initial' | 'active' | 'deleted_at'>

export interface PasteCell {
  /** As pasted; '' for an empty cell. */
  text: string
  /** null while the name is unknown, or for an empty cell. */
  user_id: string | null
}

export interface PasteRow {
  /** Counted from the first pasted row, with the header and empty rows. */
  line: number
  /** The dates as pasted. */
  dates: string
  /** yyyy-MM-dd; null if they can't be read. */
  start: string | null
  end: string | null
  problems: string[]
  /** PIC1 to PIC5. */
  cells: PasteCell[]
}

/** A name that isn't one known person, so the admin is asked once. */
export interface AskedName {
  key: string
  text: string
  lines: number[]
  /** The answer, once there is one. */
  user_id: string | null
}

export interface Paste {
  rows: PasteRow[]
  asked: AskedName[]
  /** Why nothing could be read at all. */
  problem: string | null
}

/** One line, without the invisible characters that spreadsheets and chats add. */
const clean = (s: string) => s.replace(/[\u200b-\u200f\u2060]/g, '').replace(/\u2011/g, '-').replace(/\s+/g, ' ').trim()
const plain = (s: string) => clean(s).normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()

// --- cells ---

/** Tab separated cells; Excel puts quotes around one with a line break or a quote in it. */
function readCells(text: string): string[][] {
  const s = text.replace(/\r\n?/g, '\n')
  const quoted = /"((?:[^"]|"")*)"(?=[\t\n]|$)/y
  const bare = /[^\t\n]*/y
  const rows: string[][] = [[]]
  for (let i = 0; ; i++) {
    quoted.lastIndex = bare.lastIndex = i
    const q = quoted.exec(s)
    const raw = q ? q[0] : bare.exec(s)![0]
    rows.at(-1)!.push(clean(q ? q[1].replace(/""/g, '"') : raw))
    i += raw.length
    if (i >= s.length) return rows
    if (s[i] === '\n') rows.push([])
  }
}

// --- dates ---

const MONTHS = ['january januari', 'february februari pebruari', 'march maret', 'april', 'may mei', 'june juni', 'july juli', 'august agustus agt ags', 'september', 'october oktober', 'november nopember', 'december desember'].map((m) => m.split(' '))
const WEEKDAY = /^(mon|tue|wed|thu|fri|sat|sun|sen|sel|rab|kam|jum|sab|min|ahad)[a-z'’]*,? (?=\w)/

/** 1 to 12, or 0: English or Indonesian, whole or shortened to three letters or more. */
const readMonth = (s: string) => (s.length < 3 ? 0 : MONTHS.findIndex((names) => names.some((n) => n.startsWith(s))) + 1)

/** One date as yyyy-MM-dd, or null. Numbers are always day first. */
export function readDate(text: string): string | null {
  const s = plain(text).replace(WEEKDAY, '').replace(/,/g, '').replace(/([a-z])\./g, '$1')
  let m: RegExpMatchArray | null
  let y: string, mo: number, d: string
  if ((m = s.match(/^(\d{4})([-/.])(\d\d?)\2(\d\d?)$/))) [y, mo, d] = [m[1], +m[3], m[4]]
  else if ((m = s.match(/^(\d\d?)([-/.])(\d\d?)\2(\d{4}|\d\d)$/))) [y, mo, d] = [m[4], +m[3], m[1]]
  else if ((m = s.match(/^(\d\d?)([-/ ])([a-z]+)\2(\d{4}|\d\d)$/))) [y, mo, d] = [m[4], readMonth(m[3]), m[1]]
  else if ((m = s.match(/^([a-z]+) (\d\d?) (\d{4})$/))) [y, mo, d] = [m[3], readMonth(m[1]), m[2]]
  else return null
  if (y.length === 2) y = `20${y}`
  if (!y.startsWith('20')) return null
  const date = new Date(Date.UTC(+y, mo - 1, +d))
  // 31/2 would roll over into March.
  return date.getUTCMonth() === mo - 1 && date.getUTCDate() === +d ? date.toISOString().slice(0, 10) : null
}

/** First and last day from one cell: "7–9 Dec 2026", "30 Dec – 2 Jan 2027" or two whole dates. */
export function readRange(text: string): [string, string] | null {
  for (const m of clean(text).matchAll(/ ?[–—] ?| (?:-|to|s\/d|sampai) |-/gi)) {
    const left = clean(text).slice(0, m.index)
    const end = readDate(clean(text).slice(m.index + m[0].length))
    if (!end) continue
    const [y, mo] = end.split('-')
    const start = readDate(left) ?? (/^\d\d?$/.test(left) ? readDate(`${left}/${mo}/${y}`) : null)
    if (start) return [start, end]
    // Only the end has a year: 30 Dec – 2 Jan 2027 starts in the year before.
    const inYear = (year: number) => ['/', ' ', '-'].map((sep) => readDate(left + sep + year)).find((d) => d) ?? null
    const same = inYear(+y)
    const first = same && same > end ? inYear(+y - 1) : same
    if (first) return [first, end]
  }
  return null
}

// --- columns ---

interface Columns {
  start: number
  /** -1: the start column holds the whole range. */
  end: number
  /** Where PIC1 to PIC5 are; -1 if the header doesn't have it. */
  pics: number[]
}

const picOf = (cell: string) => Number(/^pic[ ._-]*([1-5])\b/i.exec(cell)?.[1] ?? 0)

function readHeader(cells: string[], data: string[][]): Columns {
  const pics = [1, 2, 3, 4, 5].map((k) => cells.findIndex((c) => picOf(c) === k))
  const end = cells.findIndex((c) => /\b(end|to|until|till|finish|last|selesai|akhir|sampai|hingga)\b/i.test(c))
  const named = cells.findIndex((c, i) => i !== end && /\b(start|from|first|date|mulai|awal|dari|tanggal|tgl)\b/i.test(c))
  // Without a name for it, the start is the first column, if that is free.
  const start = named < 0 && end !== 0 && !picOf(cells[0]) ? 0 : named
  if (end >= 0 || start < 0) return { start, end, pics }
  // "Date" merged over two columns leaves the second one without a name, and
  // others have a name we don't know. Taking such a row for one day would lose
  // the rest of the turn, so a column of dates before the PICs is the end.
  return { start, end: cells.findIndex((c, i) => i > start && !cells.slice(0, i + 1).some(picOf) && ((i === start + 1 && !c) || data.some((d) => readDate(d[i] ?? '')))), pics }
}

/** Without a header: start, end, PIC1 to PIC5, or one cell with the range in front. */
function guessColumns(rows: string[][]): Columns {
  const hasEnd = rows.some((c) => /^\d/.test(c[1] ?? '') || readDate(c[1] ?? ''))
  const one = !hasEnd && rows.some((c) => readRange(c[0]))
  return { start: 0, end: one ? -1 : 1, pics: [1, 2, 3, 4, 5].map((k) => (one ? k : k + 1)) }
}

function readDays(from: string, to: string, hasEnd: boolean): Pick<PasteRow, 'start' | 'end' | 'problems'> {
  if (!from && !to) return { start: null, end: null, problems: ['The dates are missing.'] }
  const range = to ? null : readRange(from)
  if (range) return { start: range[0], end: range[1], problems: [] }
  const start = readDate(from)
  // In a sheet with one date column, a single date is a turn of one day.
  const end = hasEnd ? readDate(to) : start
  const problems: string[] = []
  if (!from) problems.push('The start date is missing.')
  else if (!start) problems.push(`Can’t read the ${hasEnd ? 'start ' : ''}date “${from}”.`)
  if (hasEnd && !to) problems.push('The end date is missing.')
  else if (hasEnd && !end) problems.push(`Can’t read the end date “${to}”.`)
  return problems.length ? { start: null, end: null, problems } : { start, end, problems }
}

// --- people ---

const nameOf = (p: Person) => p.display_name || p.username
const isCode = (s: string) => /^[a-z]{3}$/i.test(s)

/** The one person a cell can mean, or null. Never picks between two. */
function findPerson(text: string, people: Person[]): string | null {
  const byInitials = people.find((p) => p.initial === text)
  if (byInitials) return byInitials.id
  // Three capitals are most likely initials nobody has yet, even if someone is called Adi.
  if (/^[A-Z]{3}$/.test(text)) return null
  const q = plain(text)
  const hits = people.filter(
    (p) => [p.initial ?? '', p.username, p.email, p.display_name].some((v) => plain(v) === q) || (p.active && plain(nameOf(p)).split(' ')[0] === q),
  )
  return hits.length === 1 ? hits[0].id : null
}

/** Who a name could be, to offer first. For initials: people without any whose name has these letters in this order. */
export function similarPeople<P extends Person>(text: string, people: P[]): P[] {
  const q = plain(text)
  if (isCode(q)) {
    const letters = new RegExp('^' + [...q].join('.*'))
    const hits = people.filter((p) => !p.initial && letters.test(plain(nameOf(p))))
    if (hits.length) return hits
  }
  const starts = q.split(/[^a-z]+/).filter((w) => w.length > 2).map((w) => w.slice(0, 3))
  return people.filter((p) => plain(nameOf(p)).split(' ').some((w) => starts.some((s) => w.startsWith(s))))
}

// --- all together ---

/** answers: who the admin said an asked name is, by its key. */
export function readPaste(text: string, users: Person[], answers: Record<string, string>): Paste {
  const lines = readCells(text)
    .map((cells, i) => ({ line: i + 1, cells }))
    .filter((r) => r.cells.some((c) => c))
  // A note such as "PIC 1 on leave" doesn't make a row a header.
  const isHeader = (cells: string[]) => cells.filter(picOf).length > (cells === lines[0].cells ? 0 : 1) && !cells.some((c) => readDate(c) || readRange(c))
  const nothing = (problem: string): Paste => ({ rows: [], asked: [], problem })
  if (!lines.some((r) => r.cells.length > 1)) return nothing('These don’t look like cells from a spreadsheet. Select the rows in Excel, copy them and paste them here.')
  for (const { cells } of lines.filter((r) => isHeader(r.cells))) {
    const twice = cells.map(picOf).find((k, i, all) => k && all.indexOf(k) !== i)
    if (twice) return nothing(`The header has PIC ${twice} twice.`)
  }
  const data = lines.filter((r) => !isHeader(r.cells))
  if (!data.length) return nothing('There is only a header row. Copy the rows below it too.')

  const people = users.filter((u) => !u.deleted_at)
  const known = new Map<string, string | null>()
  const asked = new Map<string, AskedName>()
  const readPerson = (cell: string, line: number): PasteCell => {
    if (!cell) return { text: '', user_id: null }
    if (!known.has(cell)) known.set(cell, findPerson(cell, people))
    const id = known.get(cell)
    if (id) return { text: cell, user_id: id }
    const key = plain(cell)
    const answer = people.find((p) => p.id === answers[key])?.id ?? null
    const ask = asked.get(key) ?? { key, text: cell, lines: [], user_id: answer }
    if (!ask.lines.includes(line)) ask.lines.push(line)
    asked.set(key, ask)
    return { text: cell, user_id: answer }
  }

  let cols = guessColumns(data.map((r) => r.cells))
  const rows: PasteRow[] = []
  for (const { line, cells } of lines) {
    // Months copied together can each have their own header.
    if (isHeader(cells)) {
      cols = readHeader(cells, data.map((r) => r.cells))
      continue
    }
    const from = cells[cols.start] ?? ''
    const to = cells[cols.end] ?? ''
    rows.push({
      line,
      dates: [from, to].filter((d) => d).join(' – '),
      ...readDays(from, to, cols.end >= 0),
      cells: cols.pics.map((i) => readPerson(cells[i] ?? '', line)),
    })
  }
  return { rows, asked: [...asked.values()], problem: null }
}

/** The rows that could be read whole, for the server to check. */
export const readableRows = (paste: Paste): ImportRow[] =>
  paste.rows.flatMap(({ line, start, end, cells }) =>
    start && end && cells.every((c) => !c.text || c.user_id) ? [{ line, start, end, people: cells.map((c) => c.user_id) }] : [],
  )

/**
 * Initials to save with the import: user id -> 'ABC', for people without any
 * who were chosen for a three-letter code. The first code wins if there are
 * two. Part of someone's name ("Adi") is not a code unless it is in capitals,
 * and neither is one that is already taken.
 */
export function newInitials(asked: AskedName[], users: Person[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const { text, user_id } of asked) {
    const code = text.toUpperCase()
    const person = users.find((u) => u.id === user_id)
    if (!person || person.initial || out[person.id] || !isCode(text)) continue
    if (users.some((u) => u.initial === code || (text !== code && plain(nameOf(u)).split(' ').includes(plain(text))))) continue
    out[person.id] = code
  }
  return out
}
