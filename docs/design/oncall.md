# On-call schedule: system design

**Status:** fourth draft. Nothing is built yet. Mockup: [oncall-designs.html](../mockups/oncall-designs.html) (open it in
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

## The On-Call page

One page in the menu, above the workspaces, with four tabs. All of them show the same data. A line under the title
tells each person when their next two turns are.

| Tab | What it is for |
|-----|----------------|
| **Schedule** | The spreadsheet: one row per turn, one column per PIC. Only the current round is open; the others fold up to one line each. A person filter shows just one member's turns |
| **Month** | The same turns on a month calendar, with your own outlined. Prints on one page |
| **Clashes** | A to-do list of turns that fall on important work, each with swaps that solve it. The number on the tab shows how many are left |
| **People** | One team at a time, one line per member, with turns and important work on the same time axis. Admins can drag a turn to a teammate |

**Planning** is a dialog for admins: tick who takes part, put each team in order, choose the first day and the number of
rounds. Before saving, it shows the dates of each round, how many days each member gets, how many clashes there are with
the work planned so far, and which hand-made changes would be overwritten. It never touches days that have passed or the
turn in progress, and it continues each team's list from where the last plan stopped.

## Finding and solving clashes

**A clash** is an hourly task with high or urgent priority, assigned to someone on one of their on-call days. Done and
canceled tasks don't count, and PIC5 is never marked because that person is always on call. A task that runs past
midnight counts for both days.

The demo data has 31 people in three teams, with 124 turns of PIC1 to PIC4 over three months. This rule marks 11 of
them. Marking any hourly task would give 22, and any task at all 35, which is too many to act on.

Clashes show up in four places, so they are found early:

1. **While creating a task:** the form says if the person is on call that day, and who on the team is free.
2. **In the calendars:** the task and the on-call row both carry a mark.
3. **On the On-Call page:** in the Clashes tab, and next to the turn in the other tabs.
4. **While planning a rotation,** before it is saved.

**Suggested swaps.** With ten teammates to choose from, an admin shouldn't have to compare calendars. The app ranks the
teammates, and puts a swap first when:

- the teammate has no important work on the days they would take over,
- the first person has no important work on the days they would take back,
- neither of them would have two turns in a row, and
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

- **Week and Day:** one thin row above the all-day tasks, with the PICs of each turn side by side.
- **Month:** a band behind the day numbers with the first PIC.
- **Agenda:** one line at the start of each day.
- **Clashes:** the task gets an amber edge and says who is on call, for example "Arif: PIC2".
- **Clicking** the row opens the turn in the side panel, with a link to the On-Call page.

The row follows the calendar's own filters. With everyone selected it shows PIC1 to PIC4; with one person selected, only
that person's turns; in a workspace, only that team's. An **On call** switch next to the filters hides it.

Two alternatives are in the mockup. A separate row for each PIC takes three to four times the height every week.
Ordinary all-day events are less work to build, but only three all-day rows fit, so on-call would disappear into
"+N more" in a busy week.

## Who can do what

| | Admins | Members |
|---|---|---|
| See the whole schedule | yes | yes |
| Plan the rotation | yes | no |
| Change who is on call on a day | yes | no, they ask an admin |
| See clashes with tasks | everyone's | their own |

**Admin rights cover more than on-call:** admins can open and edit every workspace, and create, disable or delete user
accounts. They can also change any team's on-call days. If that becomes too much, a separate permission can be added
later without changing the on-call tables.

## Data model

One migration (`021`). The schedule belongs to the bureau, so it has no workspace of its own. A team is one of the
existing workspaces.

```sql
-- Settings: one row for the whole bureau.
CREATE TABLE oncall_settings (
    only_row  boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    tz        text NOT NULL,                        -- whose midnight, e.g. Asia/Jakarta
    turn_days integer NOT NULL DEFAULT 3 CHECK (turn_days BETWEEN 1 AND 14),
    pic5_id   uuid REFERENCES users(id) ON DELETE SET NULL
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
| `GET /api/oncall/swaps?turn=&pic=` | Teammates who could take over, best first | admins: any turn; others: their own |
| `GET /api/oncall/rotation` | Teams, member order, PIC4 and PIC5 | signed in |
| `PUT /api/oncall/rotation` | Change them | admin |
| `POST /api/oncall/plan?dry_run=` | Preview or save a plan for a period | admin |
| `PATCH /api/oncall/days` | Change who is on call on one or more days; all or nothing | admin |

The swap list is made on the server, because members may not see each other's tasks. It tells them which teammates
could swap, but not why the others can't.

**Notifications** use the existing bell:

| Type | Sent to | When |
|------|---------|------|
| `oncall_assigned` | Everyone in the plan | A plan is saved (one summary each, not one per turn) |
| `oncall_changed` | Everyone whose days change | An admin saves a change |
| `oncall_soon` | The person on call | The day before their turn |

## Changes to existing code

- **Permissions:** no new role. On-call editing uses the existing admin check.
- **New page** `/oncall`: the route and menu in `web/src/App.tsx`, and the list of known pages in `web/embed.go`,
  which otherwise answers with status 404.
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
  the four admins that the mockup shows. It gets a rotation and a few changed days once the tables exist.

## Edge cases

| Case | What happens |
|------|--------------|
| Someone joins a team | They are added to the list and take part from the next plan, starting at the next handover |
| Someone is away for a long time | They are unticked in the plan dialog and keep their place in the list |
| Someone leaves | They are removed from the list and the order continues with the next person. If the account is deleted before a new plan is saved, their days show "Nobody assigned" |
| PIC5 is away | An admin hands those days to someone else, who can't hold another place on the same day |
| A team has exactly 7 or 14 members | With 3-day turns, each person would always be on call on the same weekdays. The plan dialog warns about this |
| The plan runs out | The page shows the last planned day, and admins are warned beforehand (phase 3) |

Two limits to know about:

- The clash marks are only as good as the priorities. An important task left at normal priority is not marked.
- The app doesn't know about holidays or sick leave. A simple "time off" entry would be a good follow-up.

## Build order

1. **Schedule and clashes.** Tables, On-Call page with the Schedule and Clashes tabs, plan rotation, suggested swaps and
   single-day changes, notifications, phone menu, demo data.
2. **Calendars.** The on-call row and clash marks in all four calendar views, the warning while creating a task, and the
   Month tab with printing.
3. **Extras.** People tab, reminder before a turn, warning when the plan is about to run out.

Each phase can be released on its own.

**Not included:** phone numbers, receiving alerts, calling or messaging people automatically (SMS, Slack, PagerDuty), an
incident log, on-call pay, and calendar feeds for Google or Outlook.

## What has been tested

- **Rotation:** the "each member is PIC1 exactly once per round" rule holds for all 1,728 combinations of three teams
  with one to twelve members. With 10 to 11 members per team, there are always 10 or 11 turns from one of a person's
  turns to the next.
- **Suggested swaps:** all 769 that the mockup offers for the demo plan were applied one by one. None leaves either
  person with a clash in the traded turns, two places on one day or a different number of days. Taking the first
  suggestion for each of the 11 clashes solves all of them.
- **Tables:** created on a throwaway copy of the demo database and filled with the three-month plan, with a trade, a
  double booking (refused), deleting a workspace in the rotation (refused) and deleting a person. The clash rule finds
  the same number of turns there as in the mockup.

The API and the real screens don't exist yet.
