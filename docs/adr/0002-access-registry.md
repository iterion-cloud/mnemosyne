# 0002. Agent identities and grants in FoundationDB

## Context

A file shared by all agents made each grant a change to the whole policy. A replica could still authorize a revoked agent until it loaded the new file. Registering a complete MCP server per identity also made startup cost grow with the number of registered agents.

## Decision

Use the same FoundationDB cluster for access and notes. The CLI has direct database access on the private network. The public server exposes only the existing client operations. Trust in administrators depends on isolation of the database and control of the hosts and pods that can reach it.

Keep the existing opaque bearer tokens. Import each stored SHA-256 digest directly. The former agent ID remains the author and owner of its operations. Reserve old IDs and digests permanently so a later agent cannot take over that history.

The registry uses keys under `access/`, outside the `kb2/` note trees. Every change to an identity or grant and its audit record commit together.

| Key under `access/` | Purpose |
| --- | --- |
| `version` | Readiness and schema compatibility |
| `migration` | SHA-384 of the original file, for recognizing an identical import |
| `agent/<id>` | Active digest or retirement marker |
| `token/<digest>` | Agent ID or retirement marker |
| `grant/<id>/<space>` | Role for one operation, grouped by agent for discovery |
| `member/<space>/<id>` | Reverse index for metrics, allowing a seek to the next space |
| `audit/<operation>` | Time, optional operator label, action and target, with no credential data |

The CLI generates one operation ID before entering a retriable transaction. An automatic retry can find the audit record even if a different command has since changed the role. A new CLI invocation issues a new operation. Import and initialization share a check for an empty registry. Repeating the same import leaves later changes intact.

## Request path

1. Check the bearer against the registry before reading the HTTP body. Use the resulting identity to enforce per-agent concurrency. A single stateless MCP server takes the principal from the request context. No tool argument can supply it.
2. In the note transaction, read the token binding again and look up the specific grant. A rotation, disable or permission change that commits before a conflicting write forces the write to retry with the new state. Reads already in progress may complete against their earlier snapshot.
3. Build the private MCP guide from the requesting agent’s grants on discovery. Read the same list when explaining a denied space. Ordinary successful operations do not scan agents or grants.

## Consequences

There is an extra database round trip for admission. Authentication fails closed on storage failure. Disable retires the identity and token before cleaning up memberships in bounded batches. If cleanup is interrupted, metrics may still include a retired agent’s former spaces until the command is repeated.

Native restores also restore the access registry to the backup date. Follow the [migration and recovery procedure](https://github.com/iterion-cloud/mnemosyne/blob/main/README.md#operations) before reopening traffic. Keep an independent protected record of administrative changes for reconciliation.
