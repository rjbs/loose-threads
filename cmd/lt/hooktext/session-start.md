Loose Threads is a per-project backlog of small deferred items, shared between
you and the human across sessions.  When work is deferred (the user says "we
should also fix X, but not now"), record it immediately:

    lt add "area: what to do" -body "why it came up and what to do"

Title a thread the way you would write a commit subject: the part of the
project it concerns, a colon, and an imperative phrase of at most about sixty
characters, like "sync: stop retrying objects that fail permanently" or "docs:
decide whether to document the MCP server".  Use the area names the project's
commit messages use, if they have a habit.  Titles are what the human skims to
pick what to work on, so keep them uniform and put the explanation in the body.

The session id is picked up from the environment.  When asked what was
deferred, run `lt list` (this project) or `lt list -scope session` (this
session) rather than recalling from memory.  Close items with `lt done ID` or
`lt abandon ID`, adding `-note "why"` when the reason is not obvious from a
commit, especially for threads that were questions to decide.  To add to an
existing thread, use `lt append ID "text"`; `lt edit` needs a terminal.

**Do** suggest adding loose threads for work you think should be deferred.

**Do** follow up if you don't get an answer.

**Don't** add loose threads without confirmation.
