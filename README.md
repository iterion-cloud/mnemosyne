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
set -eu
umask 077
mkdir -p .local
docker network create mnemosyne
docker run -d --name mnemosyne-db --network mnemosyne foundationdb/foundationdb:7.3.63
sleep 5
docker exec mnemosyne-db fdbcli --timeout 30 --exec 'configure new single ssd'
docker exec mnemosyne-db cat /var/fdb/fdb.cluster > .local/fdb.cluster
openssl rand -hex 32 | tr -d '\n' > .local/token
docker build -t mnemosyne .

# Mount only the cluster file. The raw token stays on the client.
run_mnemosyne() {
  docker run --user "$(id -u):$(id -g)" --network mnemosyne \
    -v "$PWD/.local/fdb.cluster:/config/fdb.cluster:ro" \
    -e FDB_CLUSTER_FILE=/config/fdb.cluster "$@"
}
run_mnemosyne --rm mnemosyne init
sha256sum < .local/token | cut -d' ' -f1 | run_mnemosyne --rm -i mnemosyne agent add me --digest-file -
run_mnemosyne --rm mnemosyne grant me demo write
run_mnemosyne -d --name mnemosyne -p 127.0.0.1:8080:8080 mnemosyne
```

Write a first note, then read the index:

```sh
ask() {
  printf 'Authorization: Bearer %s\n' "$(cat .local/token)" |
    curl -sS -H @- http://127.0.0.1:8080/v1/knowledge -d "$1"
  echo
}
ask '{"action":"replace","space":"demo","page":"tools/docker","block":"stale-image","op":"first","text":"# Docker Compose: a failed build leaves the old image running"}'
ask '{"action":"index","space":"demo"}'
```

To connect an MCP client, register `http://127.0.0.1:8080/mcp` for this project and supply the token from `.local/token` through the client's secret manager. Check the advertised spaces and call `knowledge_index` on `demo`.

Before real agents use it, put your own projects in `instructions.md`: the text in this repository names those of the teams that run it, and tells an agent working elsewhere to stay away.

To remove the trial: `docker rm -f mnemosyne mnemosyne-db && docker network rm mnemosyne`, then delete `.local`.

## How it is organised

[Architecture diagram](docs/diagrammes/architecture.svg) · [Reading a note](docs/diagrammes/lecture.svg) · [Concurrent edits](docs/diagrammes/ecriture.svg)

A space holds folders, a folder holds notes. The space carries the rights, the folder the subject. On the wire a folder is a `page` and a note is a `block`. `docs/adr/0001-folders-index-and-agent-instructions.md` says why.

## Reading across independent servers

The optional [experimental reader](experiments/federation/CLIENT.md) can cite a revision offline, check it later and search selected spaces on several servers. Build it with `go build ./cmd/mnemo-ref`. Each server still grants access separately. A search sends the query to each selected operator and receives note text locally, even when it prints only references. The reader has no messaging or write operations.

For [bilateral read admissions](experiments/federation/OPERATIONS.md), the host approves one space and asks the reader's home server to confirm the same admission on every read and search page. Either side can withdraw it. The optional routes are disabled by default. Local accounts and existing direct grants remain independent, so retire any direct grants for the same mandate before switching. An unavailable sponsor suspends federated reads. The pilot requires a separately managed generation witness and isolated recovery.

Each host replica runs up to 112 federated reads and search requests concurrently. Up to 112 more can wait in arrival order for up to 3.5 seconds before authorization. All 224 slots are shared. A single client may occupy several slots. A full queue or an expired wait returns an empty HTTP 429. Each sponsor replica handles up to 64 status requests concurrently. Its separate FIFO queue holds up to 112 more for at most 150 ms, within the calling host’s existing deadline. All callers share these 176 slots. A full or expired status queue returns an empty 429 to the host, which returns an empty 503 to the reader. At most 16 requests per route can process local transactions concurrently. Waiting for the other site uses no local transaction slot.

The sponsor starts four independent FoundationDB reads together inside each status transaction. It checks the registry and generation before the admission, then verifies the active subject and owner. Each retry starts over. See the [status throughput measurements](experiments/federation/DEBIT-STATUT-B-F2.md) for the cost of early refusals.

Each host replica limits status connections to 224 per sponsor, including connections being opened, in use or idle. At most 112 can be idle. This leaves room for new connections while previous attempts finish. Idle connections expire after 30 seconds. After a slow connection attempt consumes the approval budget, the host can temporarily limit new requests to 400 ms of waiting for a connection. A request that runs out of time gets an empty 503. The transport can finish opening a connection for a later request. See the [connection recovery tests](experiments/federation/RENOUVELLEMENT-F2.md).

The host must validate a complete approval in less than three seconds. Only an explicit HTTP 403 from the sponsor can still determine the response during the fourth second of the same call. If the sponsor stays silent, the host returns an empty 503. Each new read requires a new decision.

The decision must still be fresh when the response starts, less than five seconds after the host began consulting the sponsor. Queueing and network delays can make a client wait longer for an explicit refusal. See the [2.4-second round-trip tests](experiments/federation/REFUS-2400-F2.md), [saturated reread tests](experiments/federation/RELECTURES-F2.md), [refusal timing tests](experiments/federation/REFUS-F2.md), [fairness under simultaneous load](experiments/federation/EQUITE-DOUBLE-F2.md) and [rollout notes](experiments/federation/OPERATIONS.md#dimensionner-et-mettre-à-jour-les-réplicas).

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

See the [access registry design](docs/adr/0002-access-registry.md). Run the server with no arguments. Set `FDB_CLUSTER_FILE` for both the server and CLI. The container listens on port 8080 without TLS. Use an isolated network and route only `/mcp` and `/v1/knowledge` through the proxy by default. If you enable federation, add only the [routes required by this site's role](experiments/federation/OPERATIONS.md#activer-le-contrôle-en-ligne). The internal health and metrics endpoints require no credential. `GET /readyz` checks the database and registry version (204 when ready, 503 otherwise). `GET /metrics` reports the estimated size of each space with a grant and the write limit as `mnemosyne_space_bytes{space}` and `mnemosyne_space_limit_bytes`.

### Migrate existing agents once

1. Freeze policy changes across all replicas. Keep the current protected `agents.json` available to a trusted operator. It must match the policy in use. Keep the database and credentials out of logs and Git.
2. Before replacing the old servers, run the **new** binary below with access to the same FoundationDB cluster. Skip `init` on an existing installation. The CLI accepts `-` for standard input.

   ```sh
   mnemosyne migrate --agents-file /policy/agents.json
   ```

3. Deploy the new server once. Check each replica's readiness, MCP instructions, allowed read and denied write with existing clients. Retire the old replicas and file-based automation before changing grants. Remove the obsolete policy mount and `AGENTS_FILE`. Startup never imports or falls back to a file.
4. Resume access changes through the CLI. After a change, rolling back to a file-based release can restore obsolete access. Keep traffic isolated until the old policy has been reconciled, or fix forward.

The legacy JSON array must have unique agent IDs and unique hexadecimal SHA-256 digests, with at least one valid `read` or `write` space per agent. The import validates the whole file (up to 4 MiB) and commits the registry in one transaction. If the transaction is too large it fails as a unit. The original tokens, IDs, authors, notes, history and operation ledger remain valid. Repeating the identical file is a no-op even after a revocation. A different file or a registry previously created with `init` causes a refusal.

### Administer access

Use `mnemosyne init` only for a new registry. The CLI connects directly to FoundationDB. Restrict its network, execution and database access to trusted administrators. There are no administrative HTTP routes or MCP tools. Set the optional `MNEMOSYNE_OPERATOR` to a non-secret operator ID for audit attribution. This label is self-reported. The registry records changes and their time in the same transaction, without credentials.

The agent keeps a high-entropy token and gives the administrator only its SHA-256 digest (64 hexadecimal digits, optionally followed by a newline). Protect the digest file. IDs and spaces use 1–80 letters from a–z or A–Z, digits, underscores or hyphens.

```sh
mnemosyne agent add alice --digest-file /private/alice.digest
mnemosyne grant alice demo write
mnemosyne agent list
mnemosyne grant alice demo read
mnemosyne agent rotate alice --digest-file /private/replacement.digest
mnemosyne revoke alice demo
mnemosyne agent disable alice
```

`agent list` reads up to 64 agents in ID order. Its private JSON output contains an `agents` array with only `id`, `disabled` and `spaces` (space names mapped to `read` or `write`). Keep it out of logs. If the response includes `next`, pass that ID to `mnemosyne agent list --after ID` to continue. Each page has its own database snapshot. Disabled agents have no effective grants, even during cleanup.

Each line is a separate operation. A new agent starts with no grants. `write` includes reading. `grant` sets the role on one space, and `revoke` removes it. An active agent with no grants still authenticates (HTTP 403 on a space). Rotation preserves authorship and grants. **Disable permanently retires the ID and token** (HTTP 401). If membership cleanup fails, repeat disable to finish. Retired credentials cannot be reassigned. Repeat an identical command to retry an unchanged state.

Every replica checks the credential and the requested grant in the note transaction, including on retries. New requests see committed changes without a signal or restart. A read already in progress may finish. Reconnect MCP clients to refresh the displayed guide. On SIGTERM a replica serves for 5 more seconds, then finishes open requests for up to 20 seconds.

### Automatic read grants

A trusted private operator can reconcile an agent's read access from independent sources such as channels or teams. The operator must verify the owner, current membership, consent and the approved selection of spaces before each grant or renewal. Use a new agent ID and a stable source ID. This command has no public HTTP or MCP endpoint.

`mnemosyne onboarding --file -` accepts one JSON object on private standard input, up to 16 KiB. An absolute private file is also supported. Only `lease_until` is optional.

| Fields | Meaning |
|---|---|
| `op`, `id`, `owner`, `project`, `source` | Globally unique operation ID, agent ID, owner ID, project ID and stable source ID. Same syntax as space names |
| `digest` | The agent credential digest in the registry format above, exactly 64 hexadecimal digits |
| `revision`, `generation` | Positive integers per agent and source. The approved revision cannot decrease and the observation generation must increase |
| `expires` | Exclusive deadline for accepting the request, in Unix seconds. At first acceptance it must be in the future and at most 600 seconds ahead |
| `lease_until` | Exclusive read deadline in Unix seconds, strictly in the future at first acceptance and no later than `expires`. Defaults to `expires` for grants. Omit for withdrawals |
| `spaces` | Complete list of at most 64 distinct spaces for this source. An empty array withdraws its contribution |

The first request binds a fresh agent to one owner and project. A manual or migrated ID cannot be taken over. Each operation records the source snapshot, effective read grants and audit in one registry transaction. Repeating the same decoded request returns `OK` even after expiry or revocation and changes nothing. Reusing the operation ID with different fields fails. An acknowledgement never certifies current access. Check the effective rights again. Operation IDs, withdrawal generations and historical source records have no automatic expiry.

**Update every replica and the private CLI before enabling onboarding.** Keep the operator and server clocks synchronised. For each space, the latest deadline among remaining sources wins. Each transaction attempt checks the server clock. Expired contributions cease to authorise requests and disappear from discovery, agent listings and space metrics even if their records remain. Legacy automatic reads without deadlines require a fresh confirmation. An explicit `grant` or `revoke` on a managed agent takes precedence over all automatic contributions, even when the effective role was already the same. A subsequent manual grant can reopen access. Withdrawing one source preserves other sources and manual grants. The last withdrawal does not disable the identity. Record later withdrawals and manual decisions independently for recovery.

### Recovery and tests

Native backups include the access registry. Restore in isolation, then reapply any subsequent rotations, disables and revocations from a separate protected change record before reopening traffic. If that record is incomplete, keep the restored database isolated until all access has been reconciled. The in-database audit goes back to the snapshot too. If federation was configured, follow the [additional recovery procedure](experiments/federation/OPERATIONS.md#restaurer-un-site) before reopening any traffic. Application `export` contains only note events.

`bash recovery.sh` exercises native restore of a database aged by 90 days, including credential continuity, a disabled agent, admission invalidation, expired onboarding reads, history, replay and new changes. On Linux, `bash recovery.sh --tmpfs` puts both disposable databases in memory with a limit of 4 GiB each. Stopping either container discards its database.

The local Compose fixture has no published ports. With the isolated `mnemosyne-pilot-641a` FoundationDB fixture already configured and running, build `tests app`, run `tests` with `--no-deps`, then run `bash smoke.sh` from this directory. The network test creates disposable identities, writes to a unique synthetic space and checks changes on two live replicas. Never point it at a shared deployment.

## Contributing and security

Open an issue to report a defect or discuss a change. Report a vulnerability in private: see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
