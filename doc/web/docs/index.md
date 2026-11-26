# Loose Threads

Loose Threads is a backlog of small deferred items, the kind that come up
while working with a coding agent: "we should fix that too, but not now."
The agent writes them down as it goes, and you skim, edit, and close them
in a terminal browser.

## The problem

Work with an agent throws off side problems all the time.

    YOU:    Please rebase this branch and fix the typo in the error message.
    AGENT:  Done!  By the way, while doing that, I found an off-by-one in
            the code added to main, and that same typo appears six other
            places, but some tests rely on it.  Oh, and if the number of
            stack frames ever changes in one of those tests, it will start
            failing.  Anyway, you said we needed to focus and ship this
            fix, so what's next?

Each of those is worth a minute later and none is worth one now.  Asking
"any loose threads from this session?" at the end gets a list from the
agent's memory of the conversation, which is not all of them, and which is
gone when the session is.  A Markdown file of notes is the usual advice,
and it is not enough structure to keep an eye on.

The aim is not a forever backlog.  It is to finish in one sitting, or the
next, without losing what was set aside on the way.

## What it does

- **The agent records threads.**  It calls `lt add`, or a tool on the MCP
  server, with a title and a paragraph saying why the thing came up.
  Hooks for Claude Code tell each session what project it is in and which
  threads are open, and remind it before its context is compacted.
- **You browse them.**  `lt browse` is a terminal UI that can sit beside
  the session and updates as threads are added.  You can add, edit,
  comment on, and close threads there, or with `lt` subcommands.
- **Threads belong to projects.**  A project is found from the git remote,
  so two clones or work trees of one repository share a list.
- **Threads sync between machines.**  A thread is a JMAP Task, and a
  project is a TaskList.  Everything reads and writes a local cache and
  never waits on the network; syncing with a JMAP for Tasks server, such
  as [TaskMaster](https://semiotic.systems/taskmaster/), happens beside
  that.  A thread changed on two machines is merged property by property.

## Where to go next

- [Using Loose Threads](using.md): installing it, setting up Claude Code,
  syncing, and the commands and keys.
- [DESIGN.md](https://github.com/rjbs/loose-threads/blob/main/DESIGN.md):
  the design, and the reasoning behind it.
- The source is [on GitHub](https://github.com/rjbs/loose-threads).  It is
  written in Go.
