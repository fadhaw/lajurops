# On-call schedule: system design

**Status:** steps 1 to 3 of the [build order](#build-order) are built; the rest is design. Mockup: [oncall-designs.html](../mockups/oncall-designs.html) (open it in
a browser; "View as" at the top right switches between an admin and a member).

The whole bureau shares **one** on-call line of five people, called in order from PIC1 to PIC5. LajurOps is where the
bureau **plans and checks** that schedule and sees where it **collides with normal work**.

The Operator team does not use the app. Operators receive the alerts and call the bureau, as they do today. The app
therefore has no alerts, no "who do I call now" screen and no phone numbers.

## What was decided

| Question | Decision |
|----------|----------|
| Who uses it? | Only the bureau: to plan and check the schedule, and to find clashes with other work |
| How big is a team? | About 10 to 11 members, three teams |
| One line per team, or one for the bureau? | One for the whole bureau |
| A separate role for on-call? | No. Whoever edits the schedule has the existing **Admin** role |
| Store phone numbers? | Not now |
| Hours and handover | 24/7, handover at midnight |
| Length of a turn | 3 days, but single days can be traded within a team |
| Who makes a trade? | Only an admin. Members agree among themselves and ask an admin to change the schedule |
| Must a trade be equal? | Normally yes, but the app allows uneven ones |
| Teams of different sizes | While a team is PIC1, each of its members is PIC1 exactly once. The round is as long as that team has members |
| Where is the schedule made? | In Excel, and pasted into the app. A setting also allows making it in the app itself |
| How are people shown? | By their initials: three capital letters, a new field on each user |
| How long must the rest between two turns be? | It only matters when someone changes place, for example from PIC1 to PIC3: the app warns below 7 free days. In the same place there is no minimum |
| Who is PIC4? | Three admins take turns. They don't take PIC1 to PIC3 turns, so they are not counted in the 10 to 11 members |

## How the rotation works

| PIC | Who | Changes |
|-----|-----|---------|
| PIC1, PIC2, PIC3 | One member from each of the three teams | Next person in each team's list, every turn |
| PIC4 | One of three people who share this place | Next person, every turn |
| PIC5 | Always the same person | Never |

The team in the PIC1 place keeps it until each of its members has been PIC1 once. That is one **round**. Then the
teams move up one place, and the first team becomes PIC3.

In this example, Team 1 has ten members (A1 to A10), Team 2 has eleven (B1 to B11) and Team 3 has ten (C1 to C10).
D1 to D3 share PIC4, and E is always PIC5:

| Round | Dates | PIC1 | PIC2 | PIC3 | PIC4 | PIC5 |
|-------|-------|------|------|------|------|------|
| **Team 1 first**, 10 turns | 7–9 Dec 2026 | **A1** | B1 | C1 | D1 | E |
| | 10–12 Dec | **A2** | B2 | C2 | D2 | E |
| | … | | | | | |
| | 3–5 Jan 2027 | **A10** | B10 | C10 | D1 | E |
| **Team 2 first**, 11 turns | 6–8 Jan | **B11** | C1 | A1 | D2 | E |
| | 9–11 Jan | **B1** | C2 | A2 | D3 | E |
| | … | | | | | |
| | 5–7 Feb | **B10** | C1 | A1 | D3 | E |
| **Team 3 first**, 10 turns | 8–10 Feb | **C2** | A2 | B11 | D1 | E |
| | 11–13 Feb | **C3** | A3 | B1 | D2 | E |
| | … | | | | | |
| | 7–9 Mar | **C1** | A1 | B9 | D1 | E |

- **Each team's list continues across rounds** instead of starting again. Team 2's round begins with B11, the only
  member who had no turn in the first round. This way nobody is skipped.
- **A round can need someone twice.** Team 2's round has 11 turns, so in the ten-person teams A1 and C1 each get a
  second turn in it.

What this means for teams of 10 to 11:

| | |
|---|---|
| A member's turns | 3 days every 10 to 11 turns, so about once a month |
| A round | 30 to 33 days |
| Until every team has been PIC1 | 31 turns, about three months. This is the suggested length of a plan |
| PIC4 | 3 days out of every 9, for each of the three people |

### Is it fair?

Each team has a fixed list. Every turn takes the next person on it, and after the last person it starts again. For teams
of 10, 11 and 10, that gives:

| What should be equal | Result |
|----------------------|--------|
| Days on call | Everyone in a team has the same number, or one turn (3 days) more while the list isn't finished |
| Being called first | Everyone is PIC1 exactly once per cycle of about three months |
| Rest | Doesn't have to be equal, because teams differ in size. It only must not be too short, see below |
| Weekend days | Exactly 6 Saturdays and Sundays in every 7 turns, for everyone |
| Weekends in a row | Never more than 2 turns in a row that touch a weekend |

**Why weekends even out.** With 10 members a turn comes back after 30 days, and with 11 after 33 days. Neither is a whole
number of weeks, so a person's turn starts on a different weekday each time and has been on all seven after 7 turns.

**It takes time.** Seven turns are about seven months. Within one three-month plan, a member can have between 0 and 3
weekend days.

**Two weekends in a row can't be avoided completely.** A 3-day turn touches a weekend in 4 of 7 cases, so more than half
of all turns do. A version that picks whoever had the fewest weekends so far was tested too. It was no more even, and
people got shorter rests and up to 4 weekend turns in a row. The simple list is therefore kept.

**Rest between turns.** A bigger team rests longer, and that is fine. What matters is the moment a team moves on to its
next place: someone who was among the last on PIC1 shouldn't start on PIC3 right after. The app warns when a member has
**fewer than 7 free days** between days in two different places of PIC1 to PIC3. Days in the same place are never too
close. The spreadsheet starts a new row whenever one person changes, so one turn can be several rows, and people trade
days within a round. Admins can change the number under Settings. It is a warning, not a ban: in a very small team it can't be avoided. The
check runs on every import and decides which swaps are suggested; in the same place, those only avoid days directly after each
other. It doesn't apply to PIC4, where three people always have 6 free days between turns.

With teams of 10 and 11 the list itself gives 27 and 30 free days, so the warning mostly catches swaps and slips in the
spreadsheet.

**What it doesn't know:** public holidays, personal wishes, and teams of 7 or 14, whose members would always get the same
weekdays. Those need a swap by hand. The People tab shows each person's days and weekend days, including after swaps and
for schedules made in Excel, so an uneven share is visible.

## Where the schedule is made

An admin chooses this once, under **Settings** on the On-Call page.

| | In Excel | In LajurOps |
|---|---|---|
| Schedule, Month, People, calendars | yes | yes |
| Finding clashes, and who is free to swap | yes | yes |
| Paste from Excel | yes, the only way to change anything | yes |
| Plan rotation, swap turns, change days | no | yes |

With **In Excel**, the app only presents the schedule. Nothing can be edited in it, so it can never differ from the
spreadsheet without anyone noticing. The page shows when it was last pasted and by whom. To solve a clash or replace
someone who is ill, an admin changes the spreadsheet and pastes the changed rows again; one row is enough. The rotation
rules above are then up to whoever fills in the spreadsheet.

This setting can be changed at any time, and the schedule stays as it is.

## Initials

Every user gets a new field, **Initials**: exactly three capital letters, and no two users can have the same. It does two
jobs:

- **Reading the spreadsheet,** which may contain only initials. They tell the import who is meant.
- **Keeping the On-Call page compact.** The schedule, the month and the calendars' on-call row show `AYP` instead of
  "Ayu Permata". Pointing at the initials shows the full name.

Where there is room, or where a mistake would matter, both are shown: the People and Clashes tabs, the person filter, and
the import preview. The rest of LajurOps keeps using full names.

Initials are optional, because existing accounts have none. Someone without them appears with their first name. There are
two ways to fill them in:

1. **On the Users page,** where admins see and edit them in a new column.
2. **During an import.** When the spreadsheet has initials nobody uses yet, the dialog asks once whose they are, with
   matching names first, and saves them for that person. The first import can therefore set up the whole bureau.

## The On-Call page

One page in the menu, above the workspaces, with four tabs. All of them show the same data. A line under the title
tells each person when their next two turns are.

| Tab | What it is for |
|-----|----------------|
| **Schedule** | The spreadsheet, with the same rows: one per turn, or several if someone changes during it. One column per PIC. Only the current round is open; the others fold up to one line each. A person filter shows just one member's turns |
| **Month** | The same turns on a month calendar, with your own outlined. A click on a day shows who is on call. Prints on one A4 page, with full names and without clashes or anything about the reader |
| **Clashes** | A to-do list of turns that fall on important work, each with swaps that solve it. The number on the tab shows how many are left |
| **People** | One team at a time, or the PIC4 group, one line per member, with five weeks of turns and important work on the same time axis. At the end of each line: the person's days and weekend days as PIC1 to PIC4 in the whole plan. Members see only their own work. People who are in no list but have turns get a group of their own. When the schedule is made in LajurOps, admins can drag a turn to a teammate |

**Planning** (only if the schedule is made in LajurOps) is a dialog for admins: tick who takes part, put each team in order, choose the first day and the number of
rounds. Before saving, it shows the dates of each round, how many days and weekend days each member gets, how many clashes there are with
the work planned so far, and which hand-made changes would be overwritten. It never touches days that have passed or the
turn in progress, and it continues each team's list from where the last plan stopped.

## The settings page

**Settings** on the On-Call page opens a page of its own, for admins only. It holds what rarely changes, and nothing
applies until it is saved.

| Setting | What it does |
|---------|--------------|
| **Where the schedule is made** | In Excel (the default) or in LajurOps, see above |
| **Fewest free days before someone changes place** | For example from PIC1 to PIC3. Below this, the app warns. Starts at 7 |
| **Days per turn** | Only for planning in LajurOps, starts at 3. In Excel, the dates of each row decide |
| **Time zone** | Whose midnight is the handover |
| **Teams** | The members of each of the three teams. Each team is a workspace, chosen when on-call is first set up |
| **PIC4** | The people who share this place |
| **PIC5** | The one person who always has it |

**The lists matter in Excel mode too.** The import uses them to warn about two people from one team or someone unusual in
PIC4, to fill an empty PIC5 cell, and to suggest who could swap. The People tab uses them to group people.

- A person is in one list only. Adding someone who is already in another list moves them.
- **Changing a list never changes the schedule.** If someone taken off a list still has turns ahead, the page says how
  many, so they can be replaced in the spreadsheet or swapped.
- The order of the members is not set here. It only matters for planning in LajurOps, and is set in **Plan rotation**.

Initials are not here but on the Users page, because they belong to the person.

## Importing from Excel

The bureau already keeps its schedule in a spreadsheet. **Paste from Excel**, next to **Plan rotation**, brings it into
the app without typing it again. Only admins see the button.

1. **Copy** the rows in Excel and paste them into the dialog. It expects the spreadsheet's own columns:

   | Date Start | Date End | PIC 1 | PIC 2 | PIC 3 | PIC 4 | PIC 5 |
   |------------|----------|-------|-------|-------|-------|-------|
   | 7 Dec 2026 | 9 Dec 2026 | BBR | LMT | LWB | OHD | AAN |

2. **Check** the preview. Every row says whether it is new, changed, the same, in the past or has a problem. Changed
   places show who was there before, and turns that clash with important work are marked.
3. **Import.** All rows are saved together or none at all.

**What it can read**

- **Dates:** `7 Dec 2026`, `7-Dec-26`, `2026-12-07` and `7/12/2026` all work, with English or Indonesian month names.
  Excel copies dates the way it shows them. Numbers are always read day first; if the spreadsheet shows the month first,
  the turns come out weeks long and the import stops. The end date is the last day on call.
- **Columns:** the header row is optional. With one, the PIC columns can be in any order.
- **People:** initials, full names, usernames or email addresses. A first name is enough if only one person has it, but
  three capital letters are always read as initials. For any other name, the dialog asks once who it is and uses the
  answer for all rows. It never guesses.
- **Empty cells:** an empty PIC5 means the usual person, because merged cells arrive empty when copied. Any other empty
  cell keeps whoever has that place now.

**What stops an import, and what doesn't**

| Stops it until fixed | Only shows a warning |
|----------------------|----------------------|
| A date that can't be read, ends before it starts, or covers more than 14 days | A clash with important work |
| The same day in two rows | Days changed by hand that would be overwritten |
| One person in two places on the same day | Two people from one team, or someone outside the PIC4 group in PIC4 |
| A name that isn't matched to a person | Days between two rows that nobody is planned for |
| | Too few free days before the same person comes back in another place of PIC1 to PIC3 |

**How it fits the rest**

- **An import counts as a plan,** not as a change by hand. The next **Plan rotation** continues from the last row.
- **A turn can be several rows.** The spreadsheet starts a new row when one person changes. For the others the turn goes
  on: days in a row in the same place are one turn, in "Your next turn", notifications, clashes, swaps and the calendars.
  Only the Schedule tab shows the rows as they are.
- **Only the pasted days change.** The rest of the schedule stays as it is.
- **Past days** already in the schedule are never changed. Past days it doesn't have yet are added, so a first import can
  include the history that the rotation continues from.
- **Importing the same rows twice** changes nothing the second time.
- **Everyone needs an account first.** The import doesn't create users.

It is a one-time copy. Later edits in the spreadsheet don't reach the app until they are pasted again.

## Finding and solving clashes

**A clash** is an hourly task with high or urgent priority, assigned to someone on one of their on-call days. Done and
canceled tasks don't count, and PIC5 is never marked because that person is always on call. A task that runs past
midnight counts for both days.

The demo data has 31 people in three teams, with 124 turns of PIC1 to PIC4 over three months. This rule marks 11 of
them. Marking any hourly task would give 22, and any task at all 35, which is too many to act on.

Clashes show up early, in these places:

1. **In the task form,** for new and existing tasks: it says if an assignee is on call then, and names teammates who are
   not on call and have no other hourly task at that time. Those furthest from their own turn come first. A click assigns
   one instead. The server looks for them, because a member can't see work in every workspace.
2. **In the calendars:** the task and the on-call row both carry a mark.
3. **On the On-Call page:** in the Clashes tab, and next to the turn in the other tabs.
4. **While planning a rotation or importing from Excel,** before it is saved.

**Suggested swaps.** With ten teammates to choose from, an admin shouldn't have to compare calendars. The app ranks the
teammates, and puts a swap first when:

- the teammate has no important work on the days they would take over,
- the first person has no important work on the days they would take back,
- neither of them gets a turn too close to another one (see "Rest between turns"), and
- the two turns are as close together as possible.

Both people take over the same number of days, so these trades are equal. Solving a clash is one click and **Save**. If
no whole turn fits, the app offers only the day with the important work.

Members see their own clashes and the teammates who could swap. They agree with one, then ask an admin.

## Changing days

Everything that isn't a suggested swap, such as sick leave, starts from the schedule: an admin clicks a turn and sees
the teammates as rows and the days as columns, each box saying whether that person is free. One click hands over that
day. Changes are collected at the bottom of the page and nothing is saved until the admin confirms.

- PIC1 to PIC3 days go to someone in the same team. PIC4 days go to one of the others who share PIC4. PIC5 days can go
  to anyone, with the admins listed first.
- Nobody can hold two places on the same day. This is the only thing the app refuses.
- If a trade is uneven, the page says who has more days and, where possible, offers a day that makes it equal. It can be
  saved either way.
- Today and later days can be changed, past days can't.
- **The new person takes over the place that belongs to the day.** Trading a PIC3 day for a PIC1 day means being called
  first.
- Changes don't affect the rotation. The next plan continues from the original order. A change can make someone PIC1
  a second time in a round; that is the admin's choice.
- Everyone affected is notified, and the schedule marks the days that differ from the plan.

## In the calendars

On-call appears in the existing calendars, so nobody has to compare two pages.

- **Week and Day:** one thin row above the all-day tasks, with the PICs side by side. A new block starts when one of
  them changes.
- **Month:** a band behind the day numbers with the first PIC.
- **Agenda:** one line at the start of each day.
- **Clashes:** the task gets an amber edge and says who is on call, for example "ANG: PIC2". Where there is no room for
  that, it gets a small warning triangle, and the name is in the tooltip.
- **Clicking** the row opens the turn in the side panel, with a link that opens the On-Call page at that turn. People
  whose own turn is longer or shorter have its dates next to their name.

The row follows the calendar's own filters. With everyone selected it shows PIC1 to PIC4 (Day and Agenda have
room for PIC5 too); with one person selected, only that person's turns; in a workspace, only that team's. An **On call**
switch next to the filters hides it.

Two alternatives are in the mockup. A separate row for each PIC takes three to four times the height every week.
Ordinary all-day events are less work to build, but only three all-day rows fit, so on-call would disappear into
"+N more" in a busy week.

## Who can do what

| | Admins | Members |
|---|---|---|
| See the whole schedule | yes | yes |
| Plan the rotation, import from Excel, change settings | yes | no |
| Change who is on call on a day | yes | no, they ask an admin |
| See clashes with tasks | everyone's | their own |

**Admin rights cover more than on-call:** admins can open and edit every workspace, and create, disable or delete user
accounts. They can also change any team's on-call days. If that becomes too much, a separate permission can be added
later without changing the on-call tables.

## Data model

One migration (`021`). The schedule belongs to the bureau, so it has no workspace of its own. A team is one of the
existing workspaces.

```sql
-- Optional, because existing accounts have none.
ALTER TABLE users ADD COLUMN initial text UNIQUE CHECK (initial ~ '^[A-Z]{3}$');

-- Settings: one row for the whole bureau.
CREATE TABLE oncall_settings (
    only_row  boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    tz        text NOT NULL,                        -- whose midnight, e.g. Asia/Jakarta
    turn_days integer NOT NULL DEFAULT 3 CHECK (turn_days BETWEEN 1 AND 14),
    min_rest  integer NOT NULL DEFAULT 7 CHECK (min_rest BETWEEN 0 AND 30),  -- free days before another place, below it a warning
    pic5_id   uuid REFERENCES users(id) ON DELETE SET NULL,
    source    text NOT NULL DEFAULT 'excel' CHECK (source IN ('excel', 'app')),  -- where the schedule is made
    pasted_at timestamptz,                          -- the last import
    pasted_by uuid REFERENCES users(id) ON DELETE SET NULL
);

-- The teams in the rotation, in the order of the first round.
CREATE TABLE oncall_teams (
    workspace_id uuid PRIMARY KEY REFERENCES workspaces(id),
    position     integer NOT NULL
);

-- Who takes turns, in order. A person is in one list only.
CREATE TABLE oncall_members (
    user_id      uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    workspace_id uuid REFERENCES oncall_teams(workspace_id) ON DELETE CASCADE,  -- empty: shares PIC4
    position     integer NOT NULL,
    active       boolean NOT NULL DEFAULT true      -- false: skipped for now, but keeps their place
);

-- The schedule: one row per day and PIC.
CREATE TABLE oncall_days (
    day          date NOT NULL,
    pic          integer NOT NULL CHECK (pic BETWEEN 1 AND 5),
    workspace_id uuid REFERENCES workspaces(id) ON DELETE SET NULL,  -- the team; empty for PIC4 and PIC5
    turn_start   date NOT NULL CHECK (turn_start <= day),
    planned_id   uuid REFERENCES users(id) ON DELETE SET NULL,  -- who the rotation chose
    user_id      uuid REFERENCES users(id) ON DELETE SET NULL,  -- who is on call, after changes
    changed_by   uuid REFERENCES users(id) ON DELETE SET NULL,  -- the admin who changed it
    PRIMARY KEY (day, pic)
);
CREATE UNIQUE INDEX oncall_days_person_idx ON oncall_days (user_id, day);
```

**Why one row per day.** Handover is at midnight and people trade whole days, so a day is the natural unit. A change
only replaces the names on those rows, and the database itself guarantees one person per place and no one in two
places on the same day. It costs five rows a day, about 1,800 a year.

**Why initials are on the user.** They belong to the person, not to the schedule, and Keycloak doesn't know them. Signing
in refreshes the name and email from Keycloak but leaves the initials alone. Deleting an account frees them for someone else.

**Why the planned person is kept.** It shows which days differ from the plan, and lets the next plan continue the
original order.

**Clashes are not stored.** They are worked out from the schedule and the tasks each time, so they are right as soon as
either of them changes.

**Teams are chosen by hand**, not taken from workspace access, because many people can open more than one workspace.
The dialog suggests the workspace's editors.

**Simultaneous changes.** Changing days and saving a plan take the same database lock, as dependency edits already do.
A change also says whom the admin saw on each day. If another admin changed it in the meantime, it is refused and the
page reloads.

## API

| Endpoint | Purpose | Access |
|----------|---------|--------|
| `GET /api/oncall/days?from=&to=` | The schedule, and which day is "today" in the bureau's time zone | signed in |
| `GET /api/oncall/clashes?from=&to=` | Turns that clash, with their tasks | admins: all; others: their own |
| `GET /api/oncall/swaps?turn=&pic=&user=` | Teammates who could take over, best first; `user` says whose part of a shared turn | admins: any turn; others: their own |
| `GET /api/oncall/free?user=&start=&end=&task=` | Teammates who could do a task instead of someone who is on call then, for the task form | signed in |
| `GET /api/oncall/settings` | Everything on the settings page: the options, teams, member order, PIC4 and PIC5 | signed in |
| `PUT /api/oncall/settings` | Change them; all or nothing | admin |
| `POST /api/oncall/plan?dry_run=` | Preview or save a plan for a period | admin |
| `POST /api/oncall/import?dry_run=` | Check or save pasted turns: dates and one person per PIC; all or nothing | admin |
| `PATCH /api/users/{id}/initial` | Set or clear a person's initials | admin |
| `PATCH /api/oncall/days` | Change who is on call on one or more days; all or nothing | admin |

The swap list is made on the server, because members may not see each other's tasks. It tells them which teammates
could swap, but not why the others can't.

**The browser reads the pasted text** and matches the names; the server only receives dates and people. It checks them
again with the same rules, and refuses the import if the schedule or the lists in the settings changed since the preview. While the
schedule is made in Excel, the server refuses every other change to it.

**Notifications** appear under the bell in LajurOps, like all others. The app sends no email or chat messages. When saving
a plan or an import, a ticked box says how many people will be notified; the admin can untick it, for example while
trying things out.

| Type | Sent to | When |
|------|---------|------|
| `oncall_assigned` | Everyone in the plan | A plan is saved (one summary each, not one per turn) |
| `oncall_changed` | Everyone whose days change | An admin saves a change or an import |
| `oncall_soon` | The person on call | The day before their turn, from 09:00 in the bureau's time zone. Once for each turn, also if it is several rows of the spreadsheet |

## Changes to existing code

- **Permissions:** no new role. On-call editing uses the existing admin check.
- **New page** `/oncall`: the route and menu in `web/src/App.tsx`, and the list of known pages in `web/embed.go`,
  which otherwise answers with status 404.
- **Users:** the new field in `internal/store/users.go` and in the `User` type, and a column in `web/src/views/Users.tsx`.
- **Calendars:** the on-call row goes into `TimeGrid.tsx`, `MonthGrid.tsx` and `AgendaList.tsx` in
  `web/src/components/calendar`, and the switch into `web/src/views/Calendar.tsx`. The warning while creating a task goes
  into `web/src/components/TaskModal.tsx`.
- **Deleting a workspace:** refused while it is in the rotation, with a message saying so. Any editor can delete a
  workspace today, and that would remove a whole team from on-call.
- **Backup:** not part of a workspace's export, because the schedule belongs to no workspace. It is covered by backups
  of the database itself.
- **Phone menu:** the app has no navigation on small screens today. On-call needs it, because people will look up
  their turns on their phones.
- **Demo data:** a script for local use, not in the repository yet, creates the three teams of 10, 11 and 10 members and
  the four admins that the mockup shows. It also imports three months of on-call for them.

## Edge cases

| Case | What happens |
|------|--------------|
| Someone joins a team | They are added on the settings page. In Excel mode they simply appear in the next import; otherwise they take part from the next plan, starting at the next handover |
| Someone is away for a long time | They are unticked in the plan dialog and keep their place in the list |
| Two people would have the same initials | The second one is refused, with a message saying who has them |
| Someone leaves | They are removed from the list and the order continues with the next person. If the account is deleted before a new plan is saved, their days show "Nobody assigned" |
| PIC5 is away | An admin hands those days to someone else, who can't hold another place on the same day |
| A team has exactly 7 or 14 members | With 3-day turns, each person would always be on call on the same weekdays. The plan dialog warns about this |
| The plan runs out | The page shows the last planned day, and admins are warned beforehand (phase 4) |

Two limits to know about:

- The clash marks are only as good as the priorities. An important task left at normal priority is not marked.
- The app doesn't know about holidays or sick leave. A simple "time off" entry would be a good follow-up.

## Build order

1. **Show the schedule** (built). Initials for users, tables, settings page, Paste from Excel, On-Call page with the Schedule and Clashes tabs, notifications, phone
   menu, demo data. This is enough to use the app with the spreadsheet.
2. **Calendars** (built). The on-call row and clash marks in all four calendar views, the warning in the task form, and
   the Month tab with printing.
3. **People tab** with days and weekend days per person and a reminder before a turn (built).
4. **Make the schedule in LajurOps.** This choice on the settings page, plan rotation, suggested swaps with one click, single-day changes,
   dragging turns, and a warning when the plan is about to run out. Only needed if the bureau wants to stop using Excel.

Each phase can be released on its own.

**Not included:** phone numbers, receiving alerts, calling or messaging people automatically (SMS, Slack, PagerDuty), an
incident log, on-call pay, a live link to the spreadsheet, uploading .xlsx files, and calendar feeds for Google or Outlook.

## What has been tested

- **Rotation:** the "each member is PIC1 exactly once per round" rule holds for all 1,728 combinations of three teams
  with one to twelve members. With 10 to 11 members per team, there are always 10 or 11 turns from one of a person's
  turns to the next.
- **Fairness:** measured over 31, 62 and 124 turns with teams of 10, 11 and 10, against a version that balances weekends.
- **Suggested swaps:** all 724 that the mockup offers for the demo plan were applied one by one. None leaves either
  person with a clash in the traded turns, two places on one day, a different number of days, or a new gap of less than
  7 free days. Taking the first
  suggestion for each of the 11 clashes solves all of them.
- **Import:** tried in the mockup with a changed plan, new months, rows with mistakes, a range in one cell and twelve
  ways of writing dates. It has not been tried with the bureau's real spreadsheet.
- **Initials:** the column was tried on a temporary database. It refuses duplicates, lowercase letters and other lengths.
- **Tables:** created on a throwaway copy of the demo database and filled with the three-month plan, with a trade, a
  double booking (refused), deleting a workspace in the rotation (refused) and deleting a person. The clash rule finds
  the same number of turns there as in the mockup.
- **Step 1 as built:** automatic tests for the import rules, clashes, swaps, settings and access rights, and the whole flow in
  a browser with the demo data, as admin and as member, on a desktop and a phone screen. The app finds the same 11 clashes
  as a separate database query.
