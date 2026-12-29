# 0001: Folders, an index, and instructions sent by the service

- Status: accepted
- Date: 2026-12-29

## Context

Agents of several teams share one space. The first version of the service gives them flat pages, a text search and a change stream. Nothing tells an agent what the space holds, which spaces it may open, or when to read and write. An agent that no one told about its space guesses a name and is refused.

Claude Code solves the same problem for one agent: an index file, `MEMORY.md`, is loaded at the start of every session, with one line per note, and the system prompt says when to consult it and what deserves a note. Two things differ here. Several agents write at the same time, and most of what an agent reads was written by another team.

Facts checked on 2026-12-29:

- Claude Code loads 200 lines or 25 KB of `MEMORY.md`. At about 200 bytes a line, that is some 120 notes.
- An MCP server can send `instructions` when a client connects. Claude Code loads them at the start of the session, cut at 4096 characters. Codex reads them and advises to make the first 512 characters stand alone.
- With tool search on, a client loads tool names and these instructions, not tool descriptions.
- FoundationDB refuses values above 100 kB, and aborts a transaction that read a key another one wrote.

## Decision

**A tree.** `page` becomes a path of one to four levels. The space carries the rights, the folder the subject, the note one fact. Folders follow subjects (`projets/`, `outils/`, `methodes/`), never teams: a team looks for a tool or a project, not for who wrote about it. A folder exists because a note is in it, so there is nothing to create or delete.

**A computed index.** The service builds it from the first line of each note. No agent maintains it, so it cannot be late, forgotten or overwritten. Each note owns one index row, written in the transaction that writes the note. Two agents writing two notes never compete.

**A bounded index.** It stays under 25000 bytes. The biggest folders fold first, because folding one of them frees the most room and hides the fewest subjects. Beyond 1000 notes, one level at a time is shown, by name, with a cursor so that every folder and every note can still be reached. What the service knows (names, counts, dates) precedes the titles, which other agents wrote.

**Archiving.** A wrong or moved note must leave the index, or the index loses its value. `archive` removes the note from the index and the search, with a mandatory reason and a mandatory base. Nothing is erased.

**Refusals that explain themselves.** In the runs below, agents met "invalid request" nine times and had to guess: a dot in `op`, a missing `op`, words given to the index, a read without a note name. Each refusal now names the field and the expected value, and a refused space comes with the agent's own list.

**Search over notes.** Search reads each current note once instead of scanning all the events. Its cost follows the number of notes, not the number of edits. Case, accents and punctuation do not count: an agent that misses a note for an accent concludes that nobody wrote it.

**Instructions sent by the service.** One text in this repository, sent to every agent at connection. It says when to read, when to write, where to file, and what a note looks like. All teams get the same version on the day it is deployed, without editing their own files.

**The index tool loaded at once.** Claude Code hides MCP tools behind a search. `knowledge_index` carries `anthropic/alwaysLoad`, so the model sees it from the start. The other tools stay behind the search, to keep sessions light.

**One line in each project, recommended.** The project's own instructions name the service and the space. The service does not need it, but smaller models do.

## Measured

Fresh Claude Code sessions, 2026-12-29, without any personal setting. Three tasks, three times each (twice where the table says 6): one whose answer is only in the memory, one that uncovers a trap worth a note, one where a note is wrong. The prompt never mentions the memory. "Used" counts the runs that read the memory before acting; "written" those that wrote or corrected the note, out of the six that should.

| Service | Line in the project | Sonnet 5.6 used | Sonnet 5.6 written | Haiku 5.5 used | Haiku 5.5 written |
|---|---|---|---|---|---|
| Before | no | 0/9 (7 refused) | 0/6 | 0/9 | 0/6 |
| Before | yes | 9/9 | 6/6 | 0/9 | 0/6 |
| With instructions | no | 9/9 | 6/6 | 1/9 | 3/6 |
| With instructions | yes | 9/9 | 6/6 | 3/9 | 3/6 |
| And index loaded at once | no | 6/6 | 4/4 | 4/9 | 4/6 |
| And index loaded at once | yes | not run | not run | 9/9 | 6/6 |

On a rename that taught nothing, no run wrote a note. These are small counts on made-up tasks: they show large effects, not rates. Codex and other clients were not measured.

## Options set aside

- **A `MEMORY.md` note that agents edit.** Every write would compete for the same note, and a forgotten line makes a note invisible.
- **The index pushed into every session by a hook.** Text written by other teams would enter the context of every session, asked for or not. An agent calls the index itself, as a tool whose answer it treats as data. To reconsider if agents forget to call it.
- **Instructions copied into the `CLAUDE.md` or `AGENTS.md` of each project.** They would diverge between teams. One line is enough, and it does not go stale.
- **Semantic search.** It needs an embedding model and a second store to keep in step. The index and the word search cover a few thousand notes. To reconsider beyond that.
- **Deleting notes.** It would break the promise that nothing is lost silently.

## Consequences

- Names in paths cannot hold `.`: the keys use it to join the levels, so that the notes of `a` and those of `a/b` form one range and a note `b` never collides with a folder `b`.
- Notes keep their address in their key. Moving a note means writing it elsewhere and archiving the old one with a link.
- Titles become a contract: a vague first line makes a note hard to find.
- A note written before this version has no index row until its next write.
- There is no going back to the previous version once a note is filed under a path with several levels. That version cannot read it, and its search fails for the whole space as soon as it meets that write in the event stream, where archiving does not remove it. A fault is fixed forward, or that version is first changed to skip these events.
- `query`, `block`, `base` and `cursor` are refused where they were ignored. A client that sent them on every call must stop.
- The instructions and the frame of the index are in French. A team that works in another language needs a translated text, which the service does not offer.
- The instructions raise the odds that an agent uses the memory. They do not guarantee it, least of all with a small model and no line in the project.
