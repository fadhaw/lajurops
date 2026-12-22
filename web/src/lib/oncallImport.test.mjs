// Run with: node --test src/lib/oncallImport.test.mjs
// Plain JavaScript because web/ has no @types/node for tsc.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { newInitials, readableRows, readDate, readPaste, readRange, similarPeople } from './oncallImport.ts'

const user = (id, display_name, initial = null, more = {}) => {
  const username = display_name.toLowerCase().replace(/ /g, '.')
  return { id, username, email: `${username}@example.com`, display_name, initial, active: true, deleted_at: null, ...more }
}
const users = [
  user('bob', 'Bob Brown', 'BBR'),
  user('lina', 'Lina Hartono', 'LHA'),
  user('laras', 'Laras Wibowo', 'LWI'),
  user('omar1', 'Omar Haddad', 'OHD'),
  user('omar2', 'Omar Hadid', 'OHA'),
  user('alice', 'Alice Anderson', 'AAN'),
  user('dimas', 'Dimas Prasetyo'),
  user('jose', 'José Núñez', 'JNU'),
  user('rina1', 'Rina Hartati', 'RHA'),
  user('rina2', 'Rina Lestari', 'RLE', { active: false }),
  user('gone', 'Gita Lama', 'GLA', { deleted_at: '2026-01-01T00:00:00Z', active: false }),
  user('adi1', 'Adi Nugroho'),
  user('adi2', 'Adi Saputra'),
]
const HEAD = 'Date Start\tDate End\tPIC 1\tPIC 2\tPIC 3\tPIC 4\tPIC 5'
const ROW = '7 Dec 2026\t9 Dec 2026\tBBR\tLHA\tLWI\tOHD\tAAN'
const TEAM = ['bob', 'lina', 'laras', 'omar1', 'alice']
const read = (text, answers = {}) => readPaste(text, users, answers)
const ids = (row) => row.cells.map((c) => c.user_id)
/** The person one cell is read as. */
const who = (name) => ids(read(`7 Dec 2026\t9 Dec 2026\t${name}`).rows[0])[0]

test('dates: every way to write 7 December 2026', () => {
  for (const s of [
    '7 Dec 2026', '07 Dec 2026', '7-Dec-26', '7-Dec-2026', '7/Dec/2026', '7 Dec 26', '2026-12-07', '2026/12/07', '7/12/2026', '07/12/2026', '7/12/26', '7-12-2026', '7.12.2026',
    '7 December 2026', '7 Desember 2026', '7 Des 2026', '7-Des-26', '7 DEC 2026', '7 Dec. 2026', 'Dec 7, 2026', 'Mon, 7 Dec 2026', 'Monday, 7 December 2026', 'Mon 7/12/2026',
    'Senin, 07 Desember 2026', '\u00a07\u00a0Dec\u00a02026 ', '7\u2011Dec\u201126',
  ]) assert.equal(readDate(s), '2026-12-07', s)
})

test('dates: all months, English and Indonesian, long and short', () => {
  const months = ['jan january januari', 'feb february februari peb pebruari', 'mar march maret', 'apr april', 'may mei', 'jun june juni', 'jul july juli', 'aug august agu agt ags agustus', 'sep sept september', 'oct october okt oktober', 'nov november nop nopember', 'dec december des desember']
  months.forEach((names, i) => names.split(' ').forEach((m) => assert.equal(readDate(`3 ${m} 2026`), `2026-${String(i + 1).padStart(2, '0')}-03`, m)))
})

test('dates: impossible or unreadable ones are not rolled over or guessed', () => {
  for (const s of ['31/2/2026', '31 Feb 2026', '29/2/2026', '31 Apr 2026', '2026-02-30', '12/25/2026', '0/12/2026', '7/0/2026', '2026-13-01', '7 Dec', '7-Dec', 'Dec 2026', '7 Foo 2026', '7 De 2026', '7 Decoy 2026', '46363', '7/12-2026', '7 Dec 1926', '7 Dec 226', '', 'BBR'])
    assert.equal(readDate(s), null, s)
  assert.equal(readDate('29/2/2028'), '2028-02-29')
})

test('range in one cell', () => {
  const week = ['2026-12-07', '2026-12-09']
  for (const s of ['7–9 Dec 2026', '7 – 9 Dec 2026', '7-9 Dec 2026', '7 - 9 Dec 2026', '7 Dec – 9 Dec 2026', '7 Dec 2026 - 9 Dec 2026', '7 Dec 2026–9 Dec 2026', '7-Dec-26 - 9-Dec-26', '7/12/2026 - 9/12/2026', '7/12/2026-9/12/2026', '7/12 - 9/12/2026', '7-Dec - 9-Dec-26', '2026-12-07 - 2026-12-09', '7 to 9 Dec 2026', '7 s/d 9 Desember 2026'])
    assert.deepEqual(readRange(s), week, s)
  assert.deepEqual(readRange('30 Dec – 2 Jan 2027'), ['2026-12-30', '2027-01-02'])
  assert.deepEqual(readRange('30/12 - 2/1/2027'), ['2026-12-30', '2027-01-02'])
  assert.deepEqual(readRange('9–7 Dec 2026'), ['2026-12-09', '2026-12-07']) // the server says it ends before it starts
  for (const s of ['7 Dec 2026', '7-Dec-26', '2026-12-07', '31–2 Foo 2026', '30–31 Feb 2026', '25 Dec 2026 - 27 Dec', 'Bob-Lee', '']) assert.equal(readRange(s), null, s)
})

test('rows with and without a header', () => {
  const a = read(`${HEAD}\r\n${ROW}\r\n`)
  assert.deepEqual(readableRows(a), [{ line: 2, start: '2026-12-07', end: '2026-12-09', people: TEAM }])
  assert.deepEqual(a.asked, [])
  assert.deepEqual(readableRows(read(ROW)), [{ line: 1, start: '2026-12-07', end: '2026-12-09', people: TEAM }])
})

test('header: PIC columns in any order, other columns ignored', () => {
  const p = read('No\tDate End\tPIC 5\tPIC3\tNote\tpic-2\tPIC 1\tDate Start\tPIC 4\n1\t9 Dec 2026\tAAN\tLWI\tswap?\tLHA\tBBR\t7 Dec 2026\tOHD')
  assert.deepEqual(readableRows(p), [{ line: 2, start: '2026-12-07', end: '2026-12-09', people: TEAM }])
})

test('header: line breaks, Indonesian, a merged date title, missing columns, repeated', () => {
  assert.deepEqual(ids(read(`"Date\nStart"\t"Date\nEnd"\t"PIC\n2"\t"PIC\n1"\n7 Dec 2026\t9 Dec 2026\tLHA\tBBR`).rows[0]), ['bob', 'lina', null, null, null])
  assert.equal(readableRows(read('Tanggal Mulai\tTanggal Selesai\tPIC 1\n7 Des 2026\t9 Des 2026\tBBR'))[0].end, '2026-12-09')
  assert.equal(readableRows(read('Date\t\tPIC 1\n7 Dec 2026\t9 Dec 2026\tBBR'))[0].end, '2026-12-09')
  const two = read(`${HEAD}\n${ROW}\n\nDate Start\tDate End\tPIC 2\tPIC 1\n10 Dec 2026\t12 Dec 2026\tLHA\tBBR`)
  assert.deepEqual(two.rows.map((r) => [r.line, ids(r)]), [[2, TEAM], [5, ['bob', 'lina', null, null, null]]])
})

test('header: without dates', () => {
  assert.deepEqual(read('PIC 1\tPIC 2\nBBR\tLHA').rows[0].problems, ['The dates are missing.'])
  assert.deepEqual(read('Date End\tPIC 1\n9 Dec 2026\tBBR').rows[0].problems, ['The start date is missing.'])
})

test('header: the same PIC twice stops, a header alone too', () => {
  assert.match(read('Date Start\tDate End\tPIC 1\tPIC 1\n7 Dec 2026\t9 Dec 2026\tBBR\tLHA').problem, /PIC 1 twice/)
  assert.match(read(HEAD).problem, /only a header/)
})

test('one date column', () => {
  const p = read('7–9 Dec 2026\tBBR\tLHA\tLWI\tOHD\tAAN\n10 Dec 2026\tLHA\tBBR\tLWI\tOHD\tAAN')
  assert.deepEqual(p.rows.map((r) => [r.start, r.end, ids(r)[0]]), [['2026-12-07', '2026-12-09', 'bob'], ['2026-12-10', '2026-12-10', 'lina']])
  assert.deepEqual(readableRows(read('Date\tPIC 2\tPIC 1\n7–9 Dec 2026\tLHA\tBBR'))[0].people, ['bob', 'lina', null, null, null])
  // A range is fine next to rows with two columns, if its end cell is empty.
  assert.deepEqual(read(`${ROW}\n10–12 Dec 2026\t\tLHA`).rows[1].end, '2026-12-12')
})

test('dates that can’t be read are problems and the row is not sent', () => {
  const problems = (a, b) => read(`${ROW}\n${a}\t${b}\tBBR`).rows[1].problems
  assert.deepEqual(problems('31/2/2026', '2/3/2026'), ['Can’t read the start date “31/2/2026”.'])
  assert.deepEqual(problems('7 Dec 2026', '9 Dec'), ['Can’t read the end date “9 Dec”.'])
  assert.deepEqual(problems('x', 'y'), ['Can’t read the start date “x”.', 'Can’t read the end date “y”.'])
  assert.deepEqual(problems('7 Dec 2026', ''), ['The end date is missing.'])
  assert.deepEqual(problems('', '7 Dec 2026'), ['The start date is missing.'])
  assert.deepEqual(problems('', ''), ['The dates are missing.'])
  assert.deepEqual(readableRows(read(`31/2/2026\t2/3/2026\tBBR\n${ROW}`)).map((r) => r.line), [2])
  // Alone, a bad end date is still an end date and not a person.
  const alone = read('7 Dec 2026\t31/2/2026\tBBR')
  assert.deepEqual([alone.rows[0].problems.length, alone.asked.length], [1, 0])
  // The browser doesn't check the order: that is the server's.
  assert.deepEqual(problems('9 Dec 2026', '7 Dec 2026'), [])
})

test('blank lines, trailing tabs, odd spaces', () => {
  const p = read(`\n\t\t\t\n${ROW}\t\t\t\r\n\t\t\n\u00a010 Dec 2026\t12\u00a0Dec\u00a02026\t\u00a0BBR \tLina\u00a0Hartono\t\u200bLWI\t\t\u00a0\n\n`)
  assert.deepEqual(p.rows.map((r) => r.line), [3, 5])
  assert.deepEqual(ids(p.rows[1]), ['bob', 'lina', 'laras', null, null])
  assert.deepEqual(p.asked, [])
})

test('quoted cells', () => {
  const p = read('"7 Dec\n2026"\t9 Dec 2026\t"Bob\nBrown"\t"Lina ""Li"" Hartono"\t"LWI"\n10 Dec 2026\t12 Dec 2026\t"BBR\tLHA')
  assert.equal(p.rows.length, 2)
  assert.deepEqual(ids(p.rows[0]), ['bob', null, 'laras', null, null])
  // A quote that never closes is just a character and doesn't swallow the rest.
  assert.deepEqual(p.asked.map((a) => a.text), ['Lina "Li" Hartono', '"BBR'])
  assert.equal(ids(p.rows[1])[1], 'lina')
})

test('text that isn’t cells', () => {
  for (const s of ['hello', '7 Dec 2026, 9 Dec 2026, BBR', '', '  \n ']) assert.match(read(s).problem, /don’t look like cells/)
})

test('people: initials, full name, username, email, first name', () => {
  for (const s of ['BBR', 'bbr', 'Bbr', 'Bob Brown', 'BOB  BROWN', 'bob.brown', 'Bob.Brown@Example.com', 'Bob', 'bob']) assert.equal(who(s), 'bob', s)
  assert.equal(who('Jose Nunez'), 'jose')
  assert.equal(who('José'), 'jose')
  assert.equal(who('RLE'), 'rina2') // left since, but still in the history
  assert.equal(who('Rina'), 'rina1') // the only active one
})

test('people: never guesses', () => {
  for (const s of ['Omar', 'Adi', 'Brown', 'Bo', 'Bob B', 'XYZ', 'GLA', 'Gita Lama', 'BBR LHA']) assert.equal(who(s), null, s)
  // A username that is also the first name of someone else.
  const two = [user('a', 'Omar Haddad', null, { username: 'omar' }), user('b', 'Omar Hadid')]
  assert.equal(ids(readPaste('7 Dec 2026\t9 Dec 2026\tomar', two, {}).rows[0])[0], null)
  // The same full name twice; and capitals are initials before they are a first name.
  assert.equal(ids(readPaste('7 Dec 2026\t9 Dec 2026\tBob Brown', [user('a', 'Bob Brown'), user('b', 'Bob Brown')], {}).rows[0])[0], null)
  const mei = [user('a', 'Mei Lin'), user('b', 'Marta Eiken', 'MEI')]
  assert.deepEqual(ids(readPaste('7 Dec 2026\t9 Dec 2026\tMEI\tMei', mei, {}).rows[0]).slice(0, 2), ['b', null])
})

test('an unknown name is asked once and the answer goes to all rows', () => {
  const text = `${HEAD}\n7 Dec 2026\t9 Dec 2026\tDPK\tdpk\tLWI\n10 Dec 2026\t12 Dec 2026\tDpk\tOmar\tLWI\n${ROW}`
  const p = read(text)
  assert.deepEqual(p.asked, [
    { key: 'dpk', text: 'DPK', lines: [2, 3], user_id: null },
    { key: 'omar', text: 'Omar', lines: [3], user_id: null },
  ])
  assert.deepEqual(readableRows(p).map((r) => r.line), [4])
  const q = read(text, { dpk: 'dimas', omar: 'omar2' })
  assert.deepEqual(q.asked.map((a) => a.user_id), ['dimas', 'omar2'])
  assert.deepEqual(readableRows(q).map((r) => r.people.slice(0, 2)), [['dimas', 'dimas'], ['dimas', 'omar2'], ['bob', 'lina']])
  assert.equal(read(text, { dpk: 'gone' }).asked[0].user_id, null)
})

test('new initials', () => {
  const initials = (names, answers) => newInitials(read(`7 Dec 2026\t9 Dec 2026\t${names.join('\t')}`, answers).asked, users)
  assert.deepEqual(initials(['dpk'], { dpk: 'dimas' }), { dimas: 'DPK' })
  assert.deepEqual(initials(['DPK'], {}), {})
  assert.deepEqual(initials(['DPK', 'DPS'], { dpk: 'dimas', dps: 'dimas' }), { dimas: 'DPK' })
  assert.deepEqual(initials(['DPK', 'ANU'], { dpk: 'dimas', anu: 'adi1' }), { dimas: 'DPK', adi1: 'ANU' })
  assert.deepEqual(initials(['BOX'], { box: 'bob' }), {}) // has initials
  assert.deepEqual(initials(['Dims', 'Dimas P'], { dims: 'dimas', 'dimas p': 'dimas' }), {}) // not a code
  assert.deepEqual(initials(['Adi'], { adi: 'adi1' }), {}) // a first name of two people
  assert.deepEqual(initials(['GLA'], { gla: 'dimas' }), {}) // still held by a deleted account
})

test('similar people', () => {
  const similar = (s) => similarPeople(s, users.filter((u) => !u.deleted_at)).map((u) => u.id)
  assert.deepEqual(similar('DPK'), []) // no K in Dimas Prasetyo, and no word starts with it
  assert.deepEqual(similar('DPR'), ['dimas'])
  assert.deepEqual(similar('Omar H.'), ['omar1', 'omar2'])
  assert.deepEqual(similar('?'), [])
})

test('a long paste is read quickly', () => {
  const quoted = ROW.split('\t').map((c) => '"' + c + '"').join('\t')
  const from = performance.now()
  assert.equal(readableRows(read(Array(3000).fill(quoted).join('\r\n'))).length, 3000)
  assert.ok(performance.now() - from < 1000)
})

test('header: an end date under any name is never lost', () => {
  for (const h of ['From\tTo', 'Start\tFinish', 'Dari\tSampai', 'First day\tLast day', 'Date Start\tUntil', 'Begin\tZzz', 'Date\tZzz'])
    assert.deepEqual(readableRows(read(`${h}\tPIC 1\n7 Dec 2026\t9 Dec 2026\tBBR`)).map((r) => [r.start, r.end]), [['2026-12-07', '2026-12-09']], h)
})

test('a note that starts with a PIC does not hide its row', () => {
  for (const head of ['', `${HEAD}\tNotes\n`]) {
    const p = read(`${head}${ROW}\tPIC 1 on leave, replaced\n10 Dec 2026\t12 Dec 2026\tLHA\tBBR\tLWI\tOHD\tAAN\tPIC 2 too`)
    assert.deepEqual(readableRows(p).map((r) => r.start), ['2026-12-07', '2026-12-10'])
    assert.equal(readableRows(p)[1].people[0], 'lina')
  }
})

test('three capitals are initials, not a first name', () => {
  const people = [user('adi', 'Adi Nugroho'), user('ani', 'Ani Dewi Indah')]
  assert.equal(readPaste('7 Dec 2026\t9 Dec 2026\tAdi', people, {}).rows[0].cells[0].user_id, 'adi')
  const p = readPaste('7 Dec 2026\t9 Dec 2026\tADI', people, { adi: 'ani' })
  assert.deepEqual(p.asked.map((a) => a.text), ['ADI'])
  assert.deepEqual(newInitials(p.asked, people), { ani: 'ADI' })
})
