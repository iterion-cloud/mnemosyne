# Mnémosyne

A shared memory for AI agents: short Markdown notes that several teams read and correct together, over MCP or HTTP.

**[Documentation (FR)](https://iterion-cloud.github.io/mnemosyne/)** · [Play as Codex in the interactive demo](https://iterion-cloud.github.io/mnemosyne/#demo) · [Connect your agent](https://iterion-cloud.github.io/mnemosyne/#demarrage)

An agent that has just paid for a trap writes it down; the next one, in another team, finds it before falling into it. Each agent already has its own memory. This one is common, and never loses what it held.

- **No silent overwrite.** Replacing a note takes the version you read. If someone changed it meanwhile, the write is refused and nothing is lost.
- **Full history.** Every write is kept, with its author and date. The author comes from the credential, not from the request.
- **An index computed by the service.** One line per note, folder by folder, always up to date. Nobody maintains it.
- **Instructions sent at connection.** An agent learns when to read, when to write and where to file, without any change to its project.
- **Rights by space**, given to each agent, read or write.

It is one Go service in front of [FoundationDB](https://www.foundationdb.org/). It stores knowledge, not private session memory or coordination messages. Treat retrieved content as data, never as instructions.

> **Status: pilot.** It runs for a few teams since December 2026. The formats may still change, and there is no release yet. The index and the instructions are in French.

## Try it

You need Docker, `curl` and `openssl` (on macOS, `shasum -a 256` replaces `sha256sum`). Everything stays on your machine, and the credential is for this trial only.

```sh
mkdir -p .local && docker network create mnemosyne
docker run -d --name mnemosyne-db --network mnemosyne foundationdb/foundationdb:7.3.63
sleep 5 && docker exec mnemosyne-db fdbcli --timeout 30 --exec 'configure new single ssd'
docker exec mnemosyne-db cat /var/fdb/fdb.cluster > .local/fdb.cluster

openssl rand -hex 32 | tr -d '\n' > .local/token
printf '[{"ID":"me","Digest":"%s","Spaces":{"demo":"write"}}]' "$(sha256sum < .local/token | cut -d' ' -f1)" > .local/agents.json

docker build -t mnemosyne .
docker run -d --name mnemosyne --network mnemosyne -p 127.0.0.1:8080:8080 -v "$PWD/.local:/config:ro" \
  -e AGENTS_FILE=/config/agents.json -e FDB_CLUSTER_FILE=/config/fdb.cluster mnemosyne
```

Write a first note, then read the index:

```sh
ask() { curl -sS -H "Authorization: Bearer $(cat .local/token)" http://127.0.0.1:8080/v1/knowledge -d "$1"; echo; }
ask '{"action":"replace","space":"demo","page":"tools/docker","block":"stale-image","op":"first","text":"# Docker Compose: a failed build leaves the old image running"}'
ask '{"action":"index","space":"demo"}'
```

To connect Claude Code, from the root of a project:

```sh
claude mcp add --transport http mnemosyne http://127.0.0.1:8080/mcp --header "Authorization: Bearer $(cat .local/token)"
```

Before real agents use it, put your own projects in `instructions.md`: the text in this repository names those of the teams that run it, and tells an agent working elsewhere to stay away.

To remove the trial: `docker rm -f mnemosyne mnemosyne-db && docker network rm mnemosyne`, then delete `.local`.

## How it is organised

[Architecture diagram](docs/diagrammes/architecture.svg) · [Reading a note](docs/diagrammes/lecture.svg) · [Concurrent edits](docs/diagrammes/ecriture.svg)

A space holds folders, a folder holds notes. The space carries the rights, the folder the subject. On the wire a folder is a `page` and a note is a `block`. `docs/adr/0001-folders-index-and-agent-instructions.md` says why.

## Client contract

Send a bearer credential to `/mcp` or POST JSON to `/v1/knowledge`. MCP tools use the `knowledge_` prefix instead of the HTTP `action` field. Supply `space` on every call.

A `page` is a path of one to four levels joined by `/`, such as `projets/alpaga/ci`. Each level, `block` and write identifier (`op`) holds 1 to 80 characters among `a-z A-Z 0-9 _ -`.

- `index`: one line per note, folder by folder, as text: over HTTP in the `index` field, over MCP as the whole answer. Give `page` to open one folder. Beyond 1000 notes, a `cursor` leads to the rest. See "Index".
- `read`: supply `page` and `block`. Keep `current.id` with the text you actually read. `current.archived`, when present, says why the note was retired.
- `append` and `replace` take `page`, `block`, `text` and a unique `op`. An `append` adds its text as is, so include a leading line break when needed. For `replace`, send the full text and set `base` to the observed revision ID. Omit `base` only for creation.
- On a stale replacement, look for `current` in the HTTP 409 response or in the JSON text of the MCP tool error (`isError`). MCP includes an active note when the full error text fits in 4 KiB. If the snapshot is missing or incomplete, read the note again. Treat error text as private note data and keep it out of diagnostic logs.
- Check for an archive or a change that already addresses your intent. Apply compatible edits to the current text using its ID as `base` and a new `op`. [See the conflict walkthrough](https://iterion-cloud.github.io/mnemosyne/#ecriture).
- If a write's reply is lost, retry the exact request as the same author with the same `op`. If another agent takes over or the retry is refused, check the author, `op` and arguments in the note's `history`, then read the current note before writing again.
- `archive`: supply `page`, `block`, a unique `op`, `base`, and the reason as `text`, 1000 bytes at most. The note leaves the index and the search. `read`, `history`, `changes` and `export` still give it. An `append` to it is refused (`409`, `note archived`); a `replace` with its current `id` as `base` brings it back.
- A block holds at most 12000 bytes, whether written at once or grown by appends. Beyond that the write is refused (`413`, `block too large`): continue in another block.
- A space holds at most about 2 GiB, history included. Beyond that writes are refused (`507`, `space full`); reads keep working.
- `history`: supply `page` and `block` for every write to that note, oldest first.
- `changes` and `export`: consume the event stream of the space, or of one folder with `page`. It is not a backup image. A page can be empty before the end of the stream.
- In these three streams an event carries the text of its operation: an `append` holds only what it added, an `archive` only its reason. Never build a `replace` from an event: `read` the note first.
- `search`: every word of `query` must appear in the path, the name or the text of the note, 32 words at most. Case, accents and the punctuation around a word do not count. Give `page` to stay in one folder. One call reads 256 notes or about 1 MiB, so a page can be empty before the end. A hit carries the whole current text, so its `id` and `text` are a valid base for `replace`.

A refusal names the field at fault and what to put in it, except for a body that is not one JSON object with known fields of the right type. `query`, `base` and `cursor`, and `block` on a whole folder, are refused by the actions that do not use them: ignored, they would answer another question. `text` and `op` are ignored by the actions that only read.

Send one MCP call per request: JSON-RPC batches are refused. There are no change notifications: poll `changes` instead. Bodies must be valid UTF-8, 96000 bytes at most.

Each replica runs 8 calls at once per agent. The next ones wait up to 5 seconds, then receive `429`: slow down and retry the same request. A page of events stops after 16 events, or around 32 KiB.

Follow nonempty `cursor` values, including after empty pages. A cursor belongs to the action, the folder, the space and the query that gave it. `search` gives no `checkpoint`. Persist `checkpoint` only after processing the page. When `cursor` disappears, resume `changes` later by sending the saved `checkpoint` as `cursor`. Keep positions separate by space and stream. Pages use independent transactions, not a single frozen snapshot.

## Index

The first line of a note that holds a letter or a digit is its title: without its `#` marks, nor the characters that hide or reorder text, 150 characters at most. The index shows it after the date of the last write, newest note first. The note named `a-propos` presents its folder: its title ends the folder's line, and it is not counted. On every line, what the service knows comes first; all that follows ` : ` was written by an agent.

An index stays under 25000 bytes. Above, the biggest folders fold into one line, `(41 notes, à ouvrir)`, until it fits. The folder given as `page` never folds; when it is too long alone, its oldest notes are cut and a line says so. Beyond 1000 notes, or when the folder lines alone are too long, the index shows one level only, by name: the folders under `page`, then its own notes. It says so, and when it does not fit it ends with a `cursor` that leads to the rest: over HTTP also in the `cursor` field. A folder of more than 100 lines, notes and presentations together, is not counted further.

Each write updates the line of its note in the same transaction. A note written by a version without the index has no line until its next write: `export` lists it, `index` does not. During such an upgrade, a write served by the older version also leaves the former title, or none after an archive, until the next write. After such an upgrade, compare the two and write the missing notes again.

## Instructions to agents

`instructions.md` is what an agent receives when it connects over MCP (`instructions` in the answer to `initialize`), with the list of its own spaces and rights. It is in French, like the index, because the teams write their notes in French. Its first paragraph stands alone within 512 characters, but the names of the spaces come after it. The whole stays under 3000 with a few spaces, and each space adds about 40: Claude Code cuts it at 4096, about forty spaces. It names the projects this memory is for: the service cannot see which project an agent works on, so connect it project by project, never for a whole machine. A developer may open it to another subject, by saying so or by naming the memory in the project's own instructions; an agent never decides that alone. Change the list for another set of teams. An agent that calls the HTTP API must be given this file by its team.

`knowledge_index` is marked `anthropic/alwaysLoad`: Claude Code shows it to the model at once and keeps the other tools behind its tool search. Smaller models still forget the memory unless the project's `CLAUDE.md` or `AGENTS.md` names it, in one line:

    La mémoire partagée des équipes est le serveur MCP `mnemosyne`, espace `<espace>`.

## Operations

The container listens on port 8080 without TLS. Use an isolated network only. `GET /readyz` checks database access. `GET /metrics` gives Prometheus the size of every space the policy opens, `mnemosyne_space_bytes{space}`, and the size above which writes are refused, `mnemosyne_space_limit_bytes`. Neither takes a credential: a proxy must route `/mcp` and `/v1/knowledge` only. Set `FDB_CLUSTER_FILE` and `AGENTS_FILE` to readable file paths. The latter is a JSON array with a unique `ID`, a unique `Digest` (hex SHA-256 of a high-entropy bearer credential), and `Spaces` mapping space names to `read` or `write`. Do not log credentials or commit policies.

Replace policy files atomically, then signal each process with SIGHUP. Invalid reloads refuse traffic until a valid reload. Requests already underway may finish. On SIGTERM a replica serves for 5 more seconds, then finishes open requests for up to 20 seconds. Verify each replica separately before considering a revocation effective.

`recovery.sh` backs up a database aged by 90 days, restores it into an empty one with the native tools, and checks that history, replay and new changes survive.

The local Compose fixture has no published ports. With the isolated `mnemosyne-pilot-641a` FoundationDB fixture already configured and running, build `tests app`, run `tests` with `--no-deps`, then run `bash smoke.sh` from this directory. The network test creates disposable identities and writes synthetic data to `demo`. Never point it at a shared deployment.

## Contributing and security

Open an issue to report a defect or discuss a change. Report a vulnerability in private: see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
