# Instructions for agents

The user works with more than one agent in this repository. Four files keep the shared state. A new session must be
able to continue the work from these files alone.

| File | What it contains |
|---|---|
| `.claude/tboard.md` | The task board: the status of each task, one row for each task |
| `.claude/qboard.md` | The question board: only the open questions for the user |
| `.claude/qboard-archive.md` | The answered questions, word for word |
| `.claude/backlog.md` | The user's decisions, and the details of each task |

Write each fact in one place only. The task board gives the status and the backlog gives the details. They refer to
each other by ID.

If the four files do not exist in your copy, Git ignores them on the user's computer. Ask the user before you make new
ones.

## Start of a session

- Read the task board, then the question board, then the decisions in the backlog. Look for new answers from the user.

## Tasks

- Claim a task before you start it: move its row to *In progress*, with your session name and the date. If another
  agent has the task, select another one.
- Update the board immediately when the status changes.
- If you stop before the end, write in Notes what is done and what is left.
- When you finish: make sure that "Done when" is true, run the tests, write the proof in the backlog, mark the task
  `[x]`, and move the row to *Done* with the commit. If the row is part of that same commit, write "this commit".
- Add the work that is left, and each new problem that you find, as a new task.

## Questions

- Write each question, confirmation and uncertainty on the question board, not only in chat. In chat, refer to its
  number.
- Do not make a decision that belongs to the user. Ask, and recommend one option.
- Before you ask, look in the code, the decisions and the archive.
- If an open question covers the subject, add your point to that question.
- Move a task that needs the answer to *Blocked*, and name the question. Then continue with other work.
- A recommendation is not a decision until the user answers.

## When the user answers a question

The session that wrote the question does these steps. If that session has ended, the first session that sees the
answer does them.

1. If the answer is not clear, write a follow-up below it, and leave the question open. Do not guess.
2. Record the decision in the backlog, with the date.
3. Copy the question and the answer, word for word, to the archive. Copy from the working copy, not from `HEAD`,
   because the user does not commit the answers. Add a row to the index.
4. Remove the question from the board, and unblock its tasks.
5. If the decision changes a rule in these instructions, change that rule.
6. Commit all of this in one commit.

## Numbers

- Questions are `Q1`, decisions are `D1`, tasks are `T-01`, and tasks for the user are `U-01`. Never use a number
  again. Search all four files for the highest number before you take the next one.

## Shared files and commits

- Other agents and the user edit these files too. Make small edits. Never write a whole file again from a copy that
  you read earlier.
- Before each commit, read the diff. Make sure that you remove no lines of another person, and that there are no
  secrets.
- Commit only your own paths: `git commit -m "..." -- <paths>`. Run `git add` with the exact path for a new file. Do
  not use `git add -A` or `git commit -a`.
- Commit each finished task without waiting for the user, one task in one commit. Never push.
- If `git check-ignore -v .claude/tboard.md` shows that Git ignores the four files, never use `git add -f` for them.
  Save the files, commit only the other paths, and write the commit hash in *Done*.

## Text

- Use short sentences, the active voice and simple words. Use one term for one thing. Write for a person who is new to
  the project.
