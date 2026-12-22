package store

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests' bureau: teams A, B and C with a1 to a4 and so on, d1 to d3 share
// PIC4, and e is always PIC5. The turns start on Mon, Dec 7 2026 and last
// three days; turn 1 has a1, b1, c1, d1 and e. After four turns the teams move
// on, so the a's go from PIC1 to PIC3. Today is the 8th.
func testOnCall(turns int) onCallData {
	d := onCallData{today: "2026-12-08", users: map[string]User{}, tasks: map[string][]importantTask{}}
	d.loc, _ = time.LoadLocation("Asia/Jakarta")
	add := func(id string) OnCallMember {
		initial := strings.ToUpper(id + "xx")[:3]
		d.users[id] = User{ID: id, DisplayName: strings.ToUpper(id) + " Person", Initial: &initial, Active: true}
		return OnCallMember{UserID: id, Active: true}
	}
	d.settings = OnCallSettings{Configured: true, MinRest: 7, PIC5ID: ptr("e")}
	for _, team := range []string{"a", "b", "c"} {
		t := OnCallTeam{OnCallTeamName: OnCallTeamName{WorkspaceID: "ws-" + team, Name: "Team " + strings.ToUpper(team)}}
		for i := 1; i <= 4; i++ {
			t.Members = append(t.Members, add(fmt.Sprint(team, i)))
		}
		d.settings.Teams = append(d.settings.Teams, t)
	}
	for i := 1; i <= 3; i++ {
		d.settings.PIC4 = append(d.settings.PIC4, add(fmt.Sprint("d", i)))
	}
	add("e")
	add("x") // in no list
	for t := range turns {
		n := t%4 + 1
		team := func(k int) string { return fmt.Sprint([]string{"a", "b", "c"}[(k+t/4)%3], n) }
		d.put(addDays("2026-12-07", t*3), 3, team(0), team(1), team(2), fmt.Sprint("d", t%3+1), "e")
	}
	return d
}

func cell(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// put adds a turn; "" leaves a place empty.
func (d *onCallData) put(start string, days int, people ...string) {
	for i := range days {
		for k, p := range people {
			if p == "" {
				continue
			}
			x := OnCallDay{Day: addDays(start, i), PIC: k + 1, TurnStart: start, PlannedID: &p, UserID: &p}
			if k < 3 {
				x.WorkspaceID = d.settings.teamOf(p)
			}
			d.days = append(d.days, x)
		}
	}
}

// work gives someone an important task; times are in Jakarta.
func (d *onCallData) work(who, title, start, end string) {
	at := func(s string) time.Time {
		t, err := time.ParseInLocation("2006-01-02 15:04", s, d.loc)
		if err != nil {
			panic(err)
		}
		return t.UTC()
	}
	t := importantTask{ClashTask: ClashTask{ID: title, Title: title, StartAt: at(start), EndAt: at(end)}, workspaceID: "ws-a"}
	t.first, t.last = taskDays(t.StartAt, t.EndAt, d.loc)
	d.tasks[who] = append(d.tasks[who], t)
}

func importRowOf(line int, start, end string, people ...string) OnCallImportRow {
	r := OnCallImportRow{Line: line, Start: start, End: end}
	for _, p := range people {
		r.People = append(r.People, cell(p))
	}
	return r
}

func check(t *testing.T, d onCallData, rows ...OnCallImportRow) *importPlan {
	t.Helper()
	plan, err := checkImport(d, rows)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// issues prints issues as "code/pic: message".
func issues(list []OnCallImportIssue) string {
	var out []string
	for _, i := range list {
		pic := 0
		if i.PIC != nil {
			pic = *i.PIC
		}
		out = append(out, fmt.Sprintf("%s/%d: %s", i.Code, pic, i.Message))
	}
	return strings.Join(out, "\n")
}

func TestImportErrors(t *testing.T) {
	d := testOnCall(4) // 7 to 18 Dec
	gone := d.users["a4"]
	gone.DeletedAt = &time.Time{}
	d.users["a4"] = gone
	for name, c := range map[string]struct {
		rows []OnCallImportRow
		want []string // per row
	}{
		"bad_range": {[]OnCallImportRow{importRowOf(1, "2026-12-22", "2026-12-20", "a1", "b1", "c1", "d1", "")},
			[]string{"bad_range/0: The end date is before the start date."}},
		"too_long": {[]OnCallImportRow{importRowOf(1, "2026-12-22", "2027-01-05", "a1", "b1", "c1", "d1", "")},
			[]string{"too_long/0: This turn is 15 days long, but the most is 14. Is the month written first?"}},
		"14 days are fine": {[]OnCallImportRow{importRowOf(1, "2026-12-26", "2027-01-08", "a1", "b1", "c1", "d1", "")}, []string{""}},
		"same_day": {[]OnCallImportRow{importRowOf(3, "2026-12-26", "2026-12-28", "a1", "b1", "c1", "d1", ""), importRowOf(4, "2026-12-28", "2026-12-30", "a2", "b2", "c2", "d2", "")},
			[]string{"same_day/0: Mon, Dec 28 is also in row 4.", "same_day/0: Mon, Dec 28 is also in row 3."}},
		"two_places": {[]OnCallImportRow{importRowOf(1, "2026-12-26", "2026-12-28", "a1", "b1", "a1", "d1", "")},
			[]string{"two_places/3: A1X is both PIC1 and PIC3."}},
		"two_places with the usual PIC5": {[]OnCallImportRow{importRowOf(1, "2026-12-26", "2026-12-28", "a1", "b1", "c1", "e", "")},
			[]string{"two_places/5: EXX is both PIC4 and PIC5."}},
		"two_places with a kept person": {[]OnCallImportRow{importRowOf(1, "2026-12-10", "2026-12-12", "b2", "", "", "", "")},
			[]string{"two_places/2: B2X is both PIC1 and PIC2."}},
		"unknown_person": {[]OnCallImportRow{importRowOf(1, "2026-12-26", "2026-12-28", "nobody", "a4", "c1", "d1", "")},
			[]string{"unknown_person/1: The person in PIC1 has no account any more.\nunknown_person/2: The person in PIC2 has no account any more."}},
		"nobody": {[]OnCallImportRow{importRowOf(1, "2026-12-26", "2026-12-28", "", "", "", "", "")},
			[]string{"nobody/0: Nobody is named in this row."}},
	} {
		plan := check(t, d, c.rows...)
		for i, r := range plan.rows {
			if got := issues(r.Errors); got != c.want[i] {
				t.Errorf("%s, row %d:\n%s\nwant\n%s", name, i, got, c.want[i])
			}
			if len(r.People) != 5 {
				t.Errorf("%s: %d people", name, len(r.People))
			}
			if c.want[i] != "" && len(r.Warnings) > 0 {
				t.Errorf("%s: a row with errors has warnings: %s", name, issues(r.Warnings))
			}
		}
		if c.want[0] != "" && (len(plan.write) > 0 || plan.changedDays > 0 || len(plan.people) > 0) {
			t.Errorf("%s: rows with errors would be written", name)
		}
	}

	// The usual PIC5 left.
	d.settings.PIC5ID = ptr("a4")
	if got := issues(check(t, d, importRowOf(1, "2026-12-26", "2026-12-28", "a1", "", "", "", "")).rows[0].Errors); !strings.Contains(got, "under Settings") {
		t.Errorf("deleted usual PIC5: %s", got)
	}

	for _, r := range []OnCallImportRow{importRowOf(1, "2026-02-30", "2026-03-01", "a1", "", "", "", ""), importRowOf(1, "26-12-07", "2026-12-07", "a1", "", "", "", ""), importRowOf(1, "2026-12-26", "2026-12-28", "a1")} {
		if _, err := checkImport(d, []OnCallImportRow{r}); err == nil {
			t.Errorf("unreadable row accepted: %+v", r)
		}
	}
}

func TestImportWarnings(t *testing.T) {
	all := func(p *importPlan) string {
		var out []string
		for _, r := range p.rows {
			out = append(out, issues(r.Warnings))
		}
		return strings.Join(out, "|")
	}
	for name, c := range map[string]struct {
		setup func(*onCallData)
		rows  []OnCallImportRow
		want  string
	}{
		"clash": {func(d *onCallData) { d.work("a1", "Core switch upgrade", "2026-12-20 09:00", "2026-12-20 11:00") },
			[]OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d2", "")},
			"clash/1: A1X has Core switch upgrade on Sun, Dec 20, 09:00"},
		"no clash for PIC5": {func(d *onCallData) { d.work("e", "Drill", "2026-12-20 09:00", "2026-12-20 11:00") },
			[]OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d2", "")}, ""},
		"overwrites_change": {func(d *onCallData) {
			for i, x := range d.days {
				if x.Day == "2026-12-11" && x.PIC == 1 {
					d.days[i].UserID, d.days[i].ChangedBy = ptr("a4"), ptr("d1")
				}
			}
		}, []OnCallImportRow{importRowOf(1, "2026-12-10", "2026-12-12", "a2", "b2", "c2", "d2", "")},
			"overwrites_change/1: A4X was put on Fri, Dec 11 by hand and will be replaced by A2X."},
		"same_team": {nil, []OnCallImportRow{importRowOf(1, "2026-12-20", "2026-12-22", "a1", "b1", "b2", "d2", "")},
			"same_team/3: B1X and B2X are both from Team B."},
		"not_pic4": {nil, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "x", "")},
			"not_pic4/4: XXX is not in the PIC4 list."},
		"gap": {nil, []OnCallImportRow{importRowOf(1, "2026-12-25", "2026-12-27", "a3", "b3", "c3", "d2", ""), importRowOf(2, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d1", "")},
			"gap/0: Tue, Dec 22 to Thu, Dec 24 are missing before this row.|"},
		"no gap for planned days": {func(d *onCallData) { d.put("2026-12-22", 3, "a2", "b2", "c2", "d2", "e") }, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d1", ""), importRowOf(2, "2026-12-25", "2026-12-27", "a3", "b3", "c3", "d2", "")},
			"|"},
		"gap partly planned": {func(d *onCallData) { d.put("2026-12-23", 1, "a2", "b2", "c2", "d2", "e") }, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d1", ""), importRowOf(2, "2026-12-25", "2026-12-27", "a3", "b3", "c3", "d3", "")},
			"|gap/0: 2 days between Tue, Dec 22 and Thu, Dec 24 are missing before this row."},
		"gap of one day": {nil, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d1", ""), importRowOf(2, "2026-12-23", "2026-12-25", "a2", "b2", "c2", "d2", "")},
			"|gap/0: Tue, Dec 22 is missing before this row."},
		// a3 is PIC1 from 13 to 15 Dec in the schedule.
		"short_rest in another place": {nil, []OnCallImportRow{importRowOf(1, "2026-12-22", "2026-12-24", "b1", "c1", "a3", "d2", "")},
			"short_rest/3: A3X has only 6 free days after being PIC1 until Tue, Dec 15."},
		"seven free days are enough": {nil, []OnCallImportRow{importRowOf(1, "2026-12-23", "2026-12-25", "b1", "c1", "a3", "d2", "")}, ""},
		"short_rest before a turn that stays": {nil, []OnCallImportRow{importRowOf(1, "2026-12-10", "2026-12-12", "b2", "c2", "a4", "d2", "")},
			"short_rest/3: A4X has only 3 free days before being PIC1 on Wed, Dec 16."},
		"no minimum in the same place": {nil, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a4", "b3", "c2", "d2", "")}, ""},
		// The spreadsheet starts a new row when one person changes.
		"a turn over several rows": {nil, []OnCallImportRow{
			importRowOf(1, "2026-12-27", "2026-12-28", "a1", "b1", "c1", "d1", ""), importRowOf(2, "2026-12-29", "2026-12-29", "a2", "b1", "c1", "d1", ""),
			importRowOf(3, "2026-12-30", "2026-12-31", "a3", "b2", "c2", "d2", ""), importRowOf(4, "2027-01-01", "2027-01-01", "a4", "b2", "c3", "d2", ""),
			importRowOf(5, "2027-01-02", "2027-01-02", "a1", "b3", "c4", "d3", ""), importRowOf(6, "2027-01-03", "2027-01-04", "a2", "b3", "c4", "d1", "")}, "|||||"},
		"back-to-back turns, even without a minimum": {func(d *onCallData) { d.settings.MinRest = 0 },
			[]OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "b1", "c1", "a4", "d2", "")},
			"short_rest/3: A4X has no free day after being PIC1 until Fri, Dec 18."},
		"PIC4 has no minimum": {nil, []OnCallImportRow{importRowOf(1, "2026-12-19", "2026-12-21", "a1", "b1", "c1", "d1", "")}, ""},
	} {
		d := testOnCall(4)
		if c.setup != nil {
			c.setup(&d)
		}
		plan := check(t, d, c.rows...)
		if got := all(plan); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
		for _, r := range plan.rows {
			if len(r.Errors) > 0 {
				t.Errorf("%s: %s", name, issues(r.Errors))
			}
		}
	}
}

// people prints a row's result as "status a1 b1(was b2) …".
func people(r OnCallImportRowResult) string {
	out := r.Status
	for _, p := range r.People {
		out += " " + orDefault(str(p.UserID), "-")
		if p.WasID != nil {
			out += "(was " + *p.WasID + ")"
		}
	}
	return out
}

func TestImportStatus(t *testing.T) {
	d := testOnCall(4)
	d.put("2026-12-01", 3, "a1", "b1", "c1", "d1", "e")
	left := d.users["a1"]
	left.DeletedAt = &time.Time{}
	noInitials := d.users["b3"]
	noInitials.Initial = nil
	d.users["b3"] = noInitials

	for _, c := range []struct {
		row     OnCallImportRow
		want    string
		changed int
		writes  int
	}{
		{importRowOf(1, "2026-12-10", "2026-12-12", "a2", "b2", "c2", "d2", "e"), "same a2 b2 c2 d2 e", 0, 0},
		{importRowOf(1, "2026-12-10", "2026-12-12", "a2", "b2", "c2", "d2", ""), "same a2 b2 c2 d2 e", 0, 0},
		{importRowOf(1, "2026-12-10", "2026-12-12", "a4", "", "", "", ""), "changed a4(was a2) b2 c2 d2 e", 3, 3},
		{importRowOf(1, "2026-12-19", "2026-12-20", "a1", "", "c1", "d2", ""), "new a1 - c1 d2 e", 2, 8},
		// Past and in the schedule: left alone, whatever the row says.
		{importRowOf(1, "2026-12-01", "2026-12-03", "a4", "b1", "c1", "d1", ""), "past a4 b1 c1 d1 e", 0, 0},
		{importRowOf(1, "2026-12-01", "2026-12-03", "someone who left", "b1", "c1", "d1", ""), "past someone who left b1 c1 d1 e", 0, 0},
		// Past days that are missing are added: the 4th, not the 3rd.
		{importRowOf(1, "2026-12-03", "2026-12-04", "a4", "b4", "c4", "d1", ""), "new a4 b4 c4 d1 e", 1, 5},
		// The turn in progress: the 7th has passed, the 8th and 9th change.
		{importRowOf(1, "2026-12-07", "2026-12-09", "a4", "b1", "c1", "d1", ""), "changed a4(was a1) b1 c1 d1 e", 2, 2},
		// The same people, but the turn is cut differently.
		{importRowOf(1, "2026-12-11", "2026-12-12", "a2", "b2", "c2", "d2", ""), "new a2 b2 c2 d2 e", 0, 10},
	} {
		plan := check(t, d, c.row)
		r := plan.rows[0]
		if got := people(r); got != c.want || plan.changedDays != c.changed || len(plan.write) != c.writes || len(r.Errors) > 0 {
			t.Errorf("%s to %s: %s, %d changed days, %d writes, errors %q; want %s, %d, %d", c.row.Start, c.row.End, got, plan.changedDays, len(plan.write), issues(r.Errors), c.want, c.changed, c.writes)
		}
		if r.Status == "past" && len(r.Warnings) > 0 {
			t.Errorf("a past row has warnings: %s", issues(r.Warnings))
		}
	}

	// Two people trade turns: both are affected on all six days.
	plan := check(t, d, importRowOf(1, "2026-12-10", "2026-12-12", "a3", "", "", "", ""), importRowOf(2, "2026-12-13", "2026-12-15", "a2", "", "", "", ""))
	if len(plan.people) != 2 || len(plan.people["a2"]) != 6 || len(plan.people["a3"]) != 6 {
		t.Errorf("affected by a trade: %v", plan.people)
	}
	if got := plan.changedPeople(d, "a2"); len(got) != 1 || got["a3"] != 6 {
		t.Errorf("to notify = %v, want only a3", got)
	}
	if d.shortName("b3") != "B3" {
		t.Errorf("without initials: %q, want the first name", d.shortName("b3"))
	}
}

func TestTaskDays(t *testing.T) {
	jakarta, _ := time.LoadLocation("Asia/Jakarta") // UTC+7
	for _, c := range []struct{ start, end, want string }{
		{"2026-12-08T02:00:00Z", "2026-12-08T04:00:00Z", "2026-12-08 2026-12-08"},
		{"2026-12-08T17:00:00Z", "2026-12-08T18:00:00Z", "2026-12-09 2026-12-09"}, // midnight in Jakarta
		{"2026-12-08T16:00:00Z", "2026-12-08T18:00:00Z", "2026-12-08 2026-12-09"}, // past midnight
		{"2026-12-08T15:00:00Z", "2026-12-08T17:00:00Z", "2026-12-08 2026-12-08"}, // ends at midnight
		{"2026-12-08T17:00:00Z", "2026-12-08T17:00:00Z", "2026-12-09 2026-12-09"}, // no length
	} {
		start, _ := time.Parse(time.RFC3339, c.start)
		end, _ := time.Parse(time.RFC3339, c.end)
		first, last := taskDays(start, end, jakarta)
		if got := first + " " + last; got != c.want {
			t.Errorf("%s to %s touches %s, want %s", c.start, c.end, got, c.want)
		}
	}
}

func TestClashes(t *testing.T) {
	d := testOnCall(8)
	d.work("a2", "Upgrade", "2026-12-11 09:00", "2026-12-11 10:00")
	d.work("a2", "Night work", "2026-12-12 23:00", "2026-12-13 01:00")
	d.work("a3", "Until midnight", "2026-12-12 20:00", "2026-12-13 00:00") // their turn starts on the 13th
	d.work("a1", "Yesterday", "2026-12-07 09:00", "2026-12-07 10:00")
	d.work("d2", "Drill", "2026-12-10 09:00", "2026-12-10 10:00")
	d.work("e", "Usual", "2026-12-10 09:00", "2026-12-10 10:00")

	show := func(list []OnCallClash) string {
		var out []string
		for _, c := range list {
			var titles []string
			for _, x := range c.Tasks {
				titles = append(titles, x.Title)
			}
			out = append(out, fmt.Sprintf("%s/%d %s %d days: %s", c.TurnStart, c.PIC, c.UserID, len(c.Days), strings.Join(titles, ", ")))
		}
		return strings.Join(out, "; ")
	}
	for _, c := range []struct{ user, from, to, want string }{
		{"", "", "", "2026-12-10/1 a2 3 days: Upgrade, Night work; 2026-12-10/4 d2 3 days: Drill"},
		{"d2", "", "", "2026-12-10/4 d2 3 days: Drill"},
		{"a3", "", "", ""},
		{"", "2026-12-12", "2026-12-12", "2026-12-10/1 a2 3 days: Night work"},
		{"", "2026-12-13", "", ""},
	} {
		if got := show(findClashes(d, c.user, c.from, c.to)); got != c.want {
			t.Errorf("clashes of %q from %q to %q = %q, want %q", c.user, c.from, c.to, got, c.want)
		}
	}
	d.only([]string{"ws-b"}) // all the work is in ws-a
	if got := findClashes(d, "a2", "", ""); len(got) != 0 || got == nil {
		t.Errorf("clashes with hidden work = %v, want an empty list", got)
	}
}

// Applies every swap that is offered and checks what it leaves behind.
func TestSwaps(t *testing.T) {
	testSwaps(t, 7)
	testSwaps(t, 3)
}

func testSwaps(t *testing.T, minRest int) {
	d := testOnCall(24)
	d.settings.MinRest = minRest
	for i, who := range []string{"a1", "a2", "a3", "b1", "b4", "c2", "d1", "d3"} {
		for n := range 5 {
			day := addDays("2026-12-08", i+n*11)
			d.work(who, fmt.Sprintf("%s-%d", who, n), day+" 09:00", day+" 10:00")
		}
	}
	offered := 0
	for turn := 0; turn < 24; turn++ {
		start := addDays("2026-12-07", turn*3)
		for pic := 1; pic <= 4; pic++ {
			list, err := findSwaps(d, "", nil, start, pic)
			if err != nil {
				t.Fatal(err)
			}
			if len(list) > maxSwaps {
				t.Errorf("%d swaps offered", len(list))
			}
			last := 0
			for _, s := range list {
				offered++
				if s.Gives != nil {
					n := distance(s.Takes.Days, s.Gives.Days)
					if n < last {
						t.Errorf("%s PIC%d: swaps are not closest first", start, pic)
					}
					last = n
				}
				checkSwap(t, d, s)
			}
		}
	}
	if offered < 30 {
		t.Errorf("only %d swaps offered with %d days of rest; the test checks too little", offered, minRest)
	}
}

func checkSwap(t *testing.T, d onCallData, s OnCallSwap) {
	t.Helper()
	after := slices.Clone(d.days)
	holder := ""
	give := func(span SwapSpan, to string) {
		for i, x := range after {
			if x.PIC == span.PIC && slices.Contains(span.Days, x.Day) {
				if to != holder {
					holder = *x.UserID
				}
				after[i].UserID = &to
			}
		}
	}
	give(s.Takes, s.UserID)
	who := holder
	if s.Gives != nil {
		give(*s.Gives, who)
		if len(s.Gives.Days) != len(s.Takes.Days) {
			t.Errorf("%+v: not the same number of days", s)
		}
		if s.Gives.Days[0] <= "2026-12-09" {
			t.Errorf("%+v: gives back days of today's turn", s)
		}
		if d.clashOn(who, s.Gives.Days...) {
			t.Errorf("%+v: a clash for the holder", s)
		}
	}
	if s.Takes.Days[0] < d.today || d.clashOn(s.UserID, s.Takes.Days...) {
		t.Errorf("%+v: past days or a clash for the teammate", s)
	}
	for _, p := range []string{who, s.UserID} {
		moved := s.Takes
		if p == who {
			if s.Gives == nil {
				continue
			}
			moved = *s.Gives
		}
		for _, x := range after {
			if str(x.UserID) != p || (x.PIC == moved.PIC && slices.Contains(moved.Days, x.Day)) {
				continue
			}
			least := d.settings.MinRest
			if moved.PIC == 4 || moved.PIC == x.PIC {
				least = 1
			}
			for _, day := range moved.Days {
				if free := distance([]string{day}, []string{x.Day}) - 1; free < least {
					t.Errorf("%+v: %s has %d free days between %s and %s", s, p, free, day, x.Day)
				}
			}
		}
	}
}

func TestSwapRules(t *testing.T) {
	d := testOnCall(0)
	d.put("2026-12-07", 3, "a1", "b1", "c1", "d1", "e") // today's turn
	d.put("2026-12-10", 3, "a2", "b2", "c2", "d2", "e")
	d.put("2026-12-25", 3, "a3", "b3", "c3", "d3", "e")
	d.put("2027-01-10", 3, "a4", "b4", "c4", "d1", "e")
	d.work("a2", "Upgrade", "2026-12-11 09:00", "2026-12-11 10:00")
	show := func(user string, visible []string, turn string, pic int) string {
		list, err := findSwaps(d, user, visible, turn, pic)
		if err != nil {
			return err.Error()
		}
		out := []string{}
		for _, s := range list {
			gives := "nothing"
			if s.Gives != nil {
				gives = strings.Join(s.Gives.Days, ",")
			}
			out = append(out, fmt.Sprintf("%s takes %s for %s", s.UserID, strings.Join(s.Takes.Days, ","), gives))
		}
		return strings.Join(out, "; ")
	}
	expect := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	turn := "2026-12-10,2026-12-11,2026-12-12"
	both := "a3 takes " + turn + " for 2026-12-25,2026-12-26,2026-12-27; a4 takes " + turn + " for 2027-01-10,2027-01-11,2027-01-12"
	expect("closest first", show("", nil, "2026-12-10", 1), both)
	expect("own turn", show("a2", []string{}, "2026-12-10", 1), both)
	expect("someone else's turn", show("a1", nil, "2026-12-10", 1), ErrNotYourTurn.Error())
	expect("a member asks about an unknown turn", show("a1", nil, "2028-12-10", 1), ErrNotYourTurn.Error())
	expect("an admin asks about an unknown turn", show("", nil, "2028-12-10", 1), ErrNotFound.Error())
	// Only two days are left of today's turn. In the same place, a2's own turn may be close.
	expect("turn in progress", show("a1", nil, "2026-12-07", 1),
		"a2 takes 2026-12-08,2026-12-09 for 2026-12-10,2026-12-11; a3 takes 2026-12-08,2026-12-09 for 2026-12-25,2026-12-26; a4 takes 2026-12-08,2026-12-09 for 2027-01-10,2027-01-11")

	// No whole turn fits: a3 is busy, a4 has nothing to give back. a1 was on
	// call until the 9th, but in the same place.
	d.work("a3", "Drill", "2026-12-12 09:00", "2026-12-12 10:00")
	d.days = slices.DeleteFunc(d.days, func(x OnCallDay) bool { return str(x.UserID) == "a4" })
	expect("only the clashing day", show("", nil, "2026-12-10", 1), "a1 takes 2026-12-11 for nothing; a3 takes 2026-12-11 for nothing; a4 takes 2026-12-11 for nothing")
	expect("hidden work isn't revealed", show("a2", []string{"ws-b"}, "2026-12-10", 1), "")
	d.settings.Teams[0].Members[3].Active = false
	expect("skipped members", show("", nil, "2026-12-10", 1), "a1 takes 2026-12-11 for nothing; a3 takes 2026-12-11 for nothing")
	u := d.users["a3"]
	u.Active = false
	d.users["a3"] = u
	expect("disabled accounts", show("", nil, "2026-12-10", 1), "a1 takes 2026-12-11 for nothing")
	expect("no clash, no one to trade with", show("", nil, "2026-12-25", 1), "")
}

// The spreadsheet starts a new row when one person changes; for the others the
// turn goes on.
func TestTurnOverSeveralRows(t *testing.T) {
	d := testOnCall(0)
	d.put("2026-12-10", 2, "a1", "b1", "c1", "d1", "e")
	d.put("2026-12-12", 1, "a2", "b1", "c1", "d1", "e")
	d.put("2026-12-13", 3, "a3", "b2", "c2", "d2", "e")
	d.put("2026-12-25", 2, "a1", "b3", "c3", "d3", "e")
	d.put("2026-12-27", 1, "a1", "b3", "c4", "d3", "e")
	d.work("b1", "Upgrade", "2026-12-10 09:00", "2026-12-10 10:00")
	d.work("b1", "Release", "2026-12-12 09:00", "2026-12-12 10:00")

	list := findClashes(d, "", "", "")
	days := []string{"2026-12-10", "2026-12-11", "2026-12-12"}
	if len(list) != 1 || list[0].TurnStart != "2026-12-10" || !slices.Equal(list[0].Days, days) || len(list[0].Tasks) != 2 {
		t.Fatalf("clashes = %+v, want one turn of three days", list)
	}
	swaps, err := findSwaps(d, "b1", nil, "2026-12-10", 2)
	if err != nil || len(swaps) != 2 {
		t.Fatalf("swaps = %+v, %v, want b2 and b3", swaps, err)
	}
	for i, gives := range [][]string{{"2026-12-13", "2026-12-14", "2026-12-15"}, {"2026-12-25", "2026-12-26", "2026-12-27"}} {
		if s := swaps[i]; !slices.Equal(s.Takes.Days, days) || !slices.Equal(s.Gives.Days, gives) {
			t.Errorf("swap %d: takes %v, gives %v", i+1, s.Takes.Days, s.Gives.Days)
		}
	}
	if n := onCallNotice(d.days, d.today, "b1", 3); n["next_start"] != "2026-12-10" || n["next_end"] != "2026-12-12" {
		t.Errorf("notice = %v", n)
	}
	// Someone who has the first and the last day of a row still has one turn.
	d.days[slices.IndexFunc(d.days, func(x OnCallDay) bool { return x.Day == "2026-12-14" && x.PIC == 1 })].UserID = ptr("a4")
	starts := map[string]bool{}
	for _, x := range ownTurns(d.days) {
		if str(x.UserID) == "a3" {
			starts[x.TurnStart] = true
		}
	}
	if len(starts) != 1 {
		t.Errorf("a3's turns start on %v, want one", starts)
	}
}

func TestFree(t *testing.T) {
	d := testOnCall(4) // a1 to a4 are PIC1 from the 7th, 10th, 13th and 16th
	d.put("2026-12-25", 1, "", "", "", "d2", "")
	for name, c := range map[string]struct {
		user, first, last string
		busy              []string
		want              string
	}{
		"furthest from their turn first": {"a2", "2026-12-10", "2026-12-10", nil, "a4 a3 a1"},
		"busy people are left out":       {"a2", "2026-12-10", "2026-12-10", []string{"a4", "b1"}, "a3 a1"},
		"past midnight, into a3's turn":  {"a2", "2026-12-12", "2026-12-13", nil, "a1 a4"},
		"not on call":                    {"a2", "2026-12-13", "2026-12-13", nil, ""},
		"PIC4 asks PIC4":                 {"d2", "2026-12-25", "2026-12-25", nil, "d3 d1"},
		"PIC5 is always on call":         {"e", "2026-12-10", "2026-12-10", nil, ""},
		"unknown":                        {"nobody", "2026-12-10", "2026-12-10", nil, ""},
	} {
		if got := strings.Join(findFree(d, c.user, c.first, c.last, c.busy), " "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	d.settings.Teams[0].Members[3].Active = false
	if got := findFree(d, "a2", "2026-12-10", "2026-12-10", nil); slices.Contains(got, "a4") {
		t.Errorf("an inactive member is offered: %v", got)
	}
}

func TestSwapsOfSharedTurn(t *testing.T) {
	d := testOnCall(0)
	d.put("2026-12-10", 3, "a1", "b1", "c1", "d1", "e")
	d.put("2026-12-25", 3, "a3", "b3", "c3", "d3", "e")
	for i, x := range d.days {
		if x.Day == "2026-12-10" && x.PIC == 1 {
			d.days[i].UserID = ptr("a2")
		}
	}
	for user, days := range map[string][]string{"a1": {"2026-12-11", "2026-12-12"}, "a2": {"2026-12-10"}} {
		list, err := findSwaps(d, user, nil, "2026-12-10", 1)
		if err != nil || len(list) == 0 || !slices.Equal(list[0].Takes.Days, days) {
			t.Errorf("swaps of %s = %+v, %v", user, list, err)
		}
	}
}

func TestOnCallVersion(t *testing.T) {
	d := testOnCall(0)
	before := onCallVersion(d.days, d.settings)
	pic5 := d.settings
	pic5.PIC5ID = ptr("a1")
	teams := d.settings
	teams.Teams = slices.Clone(d.settings.Teams)
	teams.Teams[0].Members = teams.Teams[0].Members[1:]
	for what, st := range map[string]OnCallSettings{"PIC5": pic5, "a team": teams} {
		if onCallVersion(d.days, st) == before {
			t.Errorf("a preview stays valid after changing %s", what)
		}
	}
}

func TestOnCallSettingsRules(t *testing.T) {
	d := testOnCall(0)
	off := d.users["x"]
	off.Active = false
	d.users["x"] = off
	workspaces := set("ws-a", "ws-b", "ws-c", "ws-d")
	valid := func() OnCallSettingsInput {
		in := OnCallSettingsInput{Source: "excel", TZ: "Asia/Jakarta", TurnDays: 3, MinRest: 7, PIC4: slices.Clone(d.settings.PIC4), PIC5ID: ptr("e")}
		for _, team := range d.settings.Teams {
			in.Teams = append(in.Teams, struct {
				WorkspaceID string         `json:"workspace_id"`
				Members     []OnCallMember `json:"members"`
			}{team.WorkspaceID, slices.Clone(team.Members)})
		}
		return in
	}
	if err := checkOnCallSettings(valid(), d.settings, d.users, workspaces); err != nil {
		t.Errorf("valid settings: %v", err)
	}
	for want, change := range map[string]func(*OnCallSettingsInput){
		"not available yet":       func(in *OnCallSettingsInput) { in.Source = "app" },
		"where the schedule":      func(in *OnCallSettingsInput) { in.Source = "" },
		`time zone "Mars/Base"`:   func(in *OnCallSettingsInput) { in.TZ = "Mars/Base" },
		`time zone ""`:            func(in *OnCallSettingsInput) { in.TZ = "" },
		`time zone "Local"`:       func(in *OnCallSettingsInput) { in.TZ = "Local" },
		"must be 1 to 14":         func(in *OnCallSettingsInput) { in.TurnDays = 15 },
		"must be 0 to 30":         func(in *OnCallSettingsInput) { in.MinRest = -1 },
		"three different":         func(in *OnCallSettingsInput) { in.Teams = in.Teams[:2] },
		"three different ":        func(in *OnCallSettingsInput) { in.Teams[1].WorkspaceID = "ws-a" },
		"not a workspace":         func(in *OnCallSettingsInput) { in.Teams[1].WorkspaceID = "ws-x" },
		"A1 Person can only":      func(in *OnCallSettingsInput) { in.PIC4[0].UserID = "a1" },
		"B1 Person can only":      func(in *OnCallSettingsInput) { in.PIC5ID = ptr("b1") },
		"doesn't exist":           func(in *OnCallSettingsInput) { in.PIC4[0].UserID = "y" },
		"X Person no longer has ": func(in *OnCallSettingsInput) { in.PIC4[0].UserID = "x" },
	} {
		in := valid()
		change(&in)
		if err := checkOnCallSettings(in, d.settings, d.users, workspaces); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// Someone who was already listed may stay after their account is disabled.
	d.settings.PIC4 = append(d.settings.PIC4, OnCallMember{UserID: "x", Active: true})
	if err := checkOnCallSettings(valid(), d.settings, d.users, workspaces); err != nil {
		t.Errorf("a disabled person who was listed before: %v", err)
	}
}
