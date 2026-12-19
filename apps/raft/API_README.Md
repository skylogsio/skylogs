# Raft Service API

This document describes the current HTTP API, Mongo persistence, snapshot recovery, and operational behavior.

Examples use the default HTTP port, `8000`. Replace it with your configured `--http-port`, such as `7001`. The HTTP port is independent of `--raft-port`.

## Endpoints

| Operation | Method and path | Execution / data source |
| --- | --- | --- |
| Set or replace a value | `POST /set` | Leader only; replicated through Raft and applied to the FSM |
| Get one value | `GET /get?key=...` | Local node's in-memory FSM |
| Get all values | `GET /get` | Local node's in-memory FSM |
| Count keys | `GET /count` | Local node's in-memory FSM |
| Delete a key | `POST /` | Leader only; replicated through Raft and applied to the FSM |
| List changes | `GET /change?index=...&limit=...` | Retained local Raft log in BoltDB |
| Get one change | `GET /change/:index` | Retained local Raft log in BoltDB |
| Get node status | `GET /status` | Local Raft state |
| Get the known leader | `GET /leader` | Local node's view of leadership |
| Inspect cluster status | `GET /cluster/status` | Known membership and TCP reachability |
| Add a cluster member | `POST /join` | Leader only; registers the member's Raft address |

There are no registered `/health` or `/restore` routes, and deletion does not use HTTP `DELETE`. Snapshot restoration is an internal Raft operation, not a public API.

## Common behavior

- Send JSON request bodies with `Content-Type: application/json`.
- Send set, delete, and join requests to the leader. Requests are not automatically redirected or proxied. A follower currently returns HTTP `500` with `{"error":"not the leader"}`.
- Reads, counts, and history describe the receiving node. Followers can lag behind the leader; these endpoints do not provide linearizable reads.
- Errors are JSON objects with an `error` field. Validation and infrastructure error messages can vary.
- Successful set and delete responses include `status`, `index`, and `term`. The metadata identifies that specific applied command.
- A failed request or disconnected client does not prove the command was never applied. There is no request idempotency key or command deduplication; retrying a set can create another Raft log entry.
- The current router does not configure HTTP authentication. Restrict network access to the API, particularly writes and `/join`, according to your deployment.

## Set or replace a value

**Endpoint:** `POST /set`

| Field | Type | Requirement |
| --- | --- | --- |
| `key` | String | Required and nonempty |
| `value` | JSON value | Required; string, number, object, array, boolean, or `null` |

Setting an existing key replaces its value. Setting `null` stores a value; it does not delete the key.

```bash
curl -i -X POST 'http://localhost:8000/set' \
  -H 'Content-Type: application/json' \
  -d '{"key":"user:12","value":{"name":"Mobin","active":true}}'
```

Example HTTP `200` response:

```json
{"status":"ok","index":102,"term":7}
```

| HTTP status | Cause |
| --- | --- |
| `400` | Invalid JSON, invalid key, or a missing required field |
| `500` | The node is not the leader or command execution failed |

When Mongo is enabled, success is returned only after Mongo acknowledges the write and the local FSM updates its memory. This does not mean every follower has applied the command.

## Get one value

**Endpoint:** `GET /get?key=<key>`

```bash
curl -i --get 'http://localhost:8000/get' \
  --data-urlencode 'key=user:12'
```

Example HTTP `200` response:

```json
{"key":"user:12","value":"{\"name\":\"Mobin\",\"active\":true}"}
```

**Value representation:** `/get` returns the stored JSON text as a **string**, not as a nested JSON value. For example, an input value of `"hello"` is returned as `"\"hello\""`, and an input value of `25` is returned as `"25"`. This differs from the history endpoints.

HTTP `404` response for a missing key:

```json
{"error":"key not found"}
```

## Get all values

**Endpoint:** `GET /get`

An absent or empty `key` query parameter selects all values.

```bash
curl 'http://localhost:8000/get'
```

Example HTTP `200` response:

```json
{"user:12":"{\"name\":\"Mobin\",\"active\":true}","counter":"25"}
```

An empty FSM returns `{}`. This endpoint copies the entire map and has no pagination. Use `/count` when you only need the number of keys.

## Count keys

**Endpoint:** `GET /count`

```bash
curl 'http://localhost:8000/count'
```

Example HTTP `200` response:

```json
{"count":42}
```

The count uses `len` on the local FSM map under a read lock. It does not copy the data or query Mongo. Each key is counted once; replacing a value does not increase the count. Deleting an existing key decreases it. A key containing JSON `null` still counts as one key.

## Delete a key

**Endpoint:** `POST /`

The deletion route is the service root, not `/delete`.

```bash
curl -i -X POST 'http://localhost:8000/' \
  -H 'Content-Type: application/json' \
  -d '{"key":"user:12"}'
```

Example HTTP `200` response:

```json
{"status":"ok","index":105,"term":7}
```

The key must be a nonempty string. Invalid input returns HTTP `400`; command execution errors return HTTP `500`. Deleting a nonexistent key also succeeds.

When Mongo is enabled, deletion uses `DeleteOne` to physically remove the document with that `_id`. It no longer stores a document with `deleted: true`. The FSM removes its key only after Mongo acknowledges the deletion. Tombstones left by earlier versions are not automatically removed in bulk by this change.

## List changes after an index

**Endpoint:** `GET /change?index=100&limit=100`

| Parameter | Default | Meaning |
| --- | --- | --- |
| `index` | `0` | Unsigned integer cursor; returns only changes with a **strictly greater** index |
| `limit` | `100` | Integer from `1` through `1000` |

```bash
curl --get 'http://localhost:8000/change' \
  --data-urlencode 'index=100' \
  --data-urlencode 'limit=100'
```

Example HTTP `200` response:

```json
{
  "changes": [
    {"index":102,"term":7,"key":"user:12","value":{"name":"Mobin","active":true}},
    {"index":105,"term":7,"key":"user:12","value":null,"deleted":true}
  ],
  "next_index":105,
  "has_more":false
}
```

- Results are ordered by increasing index. Indexes can have gaps because internal Raft entries are excluded.
- For the next page, pass `next_index` as `index`. There is no `after` parameter.
- `has_more` describes additional visible changes during that read, not whether future changes will occur.
- An empty page contains `changes: []`, `has_more: false`, and preserves the input cursor in `next_index`.
- History values retain their JSON types. Deletion produces `deleted: true` and `value: null`. Setting JSON `null` does not produce a `deleted` field.
- The history deletion marker is independent of Mongo's document format. Physically deleting a Mongo document does not remove its command from the retained Raft log.

| HTTP status | Response |
| --- | --- |
| `400`, invalid cursor | `{"error":"index must be a non-negative integer"}` |
| `400`, invalid limit | `{"error":"limit must be between 1 and 1000"}` |
| `500`, log read failure | `{"error":"failed to read change log"}` |

## Get one recorded change

**Endpoint:** `GET /change/:index`

```bash
curl -i 'http://localhost:8000/change/102'
```

Example HTTP `200` response:

```json
{"index":102,"term":7,"key":"user:12","value":{"name":"Mobin","active":true}}
```

This retrieves **one command**, not the entire database state at that index.

| HTTP status | Response |
| --- | --- |
| `400`, zero or invalid index | `{"error":"index must be a positive integer"}` |
| `404`, unavailable change | `{"error":"change not found"}` |
| `500`, log read failure | `{"error":"failed to read change log"}` |

### History retention and scope

History is read from the local BoltDB log and stops at the local FSM's completed apply boundary. Being committed is not sufficient. After successful restoration, Raft's completed snapshot metadata supplies the initial boundary. Internal entries, unsupported commands, and invalid records are excluded.

Snapshot compaction can remove old log entries. Exact lookups of compacted, internal, or not-yet-applied indexes return HTTP `404`. A list request with an old cursor starts with the earliest remaining command; it does not reconstruct removed records from snapshots. An empty page does not prove that no earlier changes existed.

A single-page cache retains the latest page within an approximate `4 MiB` budget for keys, values, and estimated overhead. Larger pages are served without caching. This is not an HTTP response size limit. History is not a permanent archive or a consistent snapshot of the full past; concurrent compaction can remove entries during a read.

## Get local node status

**Endpoint:** `GET /status`

```bash
curl 'http://localhost:8000/status'
```

Example HTTP `200` response:

```json
{"is_leader":false,"leader":"192.168.1.10:7000","node_id":"node2","state":"Follower"}
```

This endpoint does not probe other members or check Mongo health. The `leader` address contains the **Raft port**, not the HTTP port.

## Get the known leader

**Endpoint:** `GET /leader`

```bash
curl -i 'http://localhost:8000/leader'
```

Example response from the leader, HTTP `200`:

```json
{"address":"192.168.1.10:7000","leader":true,"leaderNode":"node1"}
```

Example response from a follower, HTTP `503`:

```json
{"address":"192.168.1.10:7000","leader":false,"leaderNode":"node1"}
```

The `leader` boolean indicates whether **the responding node** is leader. A follower's `503` does not necessarily mean the cluster has no leader. When no leader is known, the address and ID can be empty. Use your deployment configuration to find the leader's HTTP address; the returned Raft address is not an HTTP API address.

## Inspect cluster status

**Endpoint:** `GET /cluster/status`

```bash
curl -i 'http://localhost:8000/cluster/status'
```

Example response:

```json
{
  "reporter_id":"node1",
  "timestamp":"2026-12-15T12:00:00Z",
  "local_state":"Leader",
  "known_leader_id":"node1",
  "known_leader_address":"192.168.1.10:7000",
  "peers":[
    {"id":"node1","address":"192.168.1.10:7000","suffrage":"Voter","tcp_reachable":true},
    {"id":"node2","address":"192.168.1.11:7000","suffrage":"Voter","tcp_reachable":true}
  ]
}
```

Members come from the local Raft configuration. Other members' Raft TCP ports are checked sequentially, with a `300ms` dial timeout per member. The local node marks itself reachable without probing. TCP reachability does not prove Mongo health, command progress, or replication catch-up.

The handler creates a `5s` request context. If it expires, the response is HTTP `503`:

```json
{"error":"cluster status collection timed out"}
```

Waiting for the Raft configuration is not directly context-aware, so this is not a strict upper bound on total response time.

A membership lookup error without context expiration can return HTTP `200` with `membership_error`; clients should inspect that field. The model has an optional `changes` field, but this endpoint normally does not populate periodic changes. Internal cluster alert monitoring calls the collection function directly rather than making an HTTP request.

## Join a cluster member

**Endpoint:** `POST /join`

```bash
curl -i -X POST 'http://192.168.1.10:8000/join' \
  -H 'Content-Type: application/json' \
  -d '{"node_id":"node2","raft_address":"192.168.1.11:7000"}'
```

Both `node_id` and `raft_address` must be nonempty strings. The request URL targets the leader's HTTP server. The address in the body is the joining member's **Raft** address and must be reachable by other members. It is not inferred from the HTTP client's source address.

Example HTTP `200` response:

```json
{"status":"ok"}
```

Invalid input returns HTTP `400`. A nonleader or an `AddVoter` error returns HTTP `500`. Success means adding the voter completed; it does not guarantee that the new member has applied all data. A join client's timeout does not automatically cancel the server-side `AddVoter` operation.

### Automatic startup join

The application joins automatically when bootstrap is disabled and a join address is configured. Each HTTP attempt has a `5s` timeout, and the complete join operation has a `30s` timeout. There are at most five attempts, with delays of `1s`, `2s`, `4s`, and `4s`; the overall timeout can expire sooner. Network failures and HTTP `5xx`, `408`, and `429` are retryable. Final failure exits startup and triggers normal node shutdown.

When recognized Raft files exist in the data directory, bootstrap is disabled and the join address becomes `http://<VIP>:<http-port>`. Changing the HTTP port must be coordinated with the VIP destination and manually configured join addresses.

## Direct Mongo persistence

Mongo settings are loaded through the application's configuration layer. One client is created and checked during startup, before Raft starts.

| Environment variable | Default | Purpose |
| --- | --- | --- |
| `MONGO_URI` | Empty | Enables Mongo; includes the address and authentication if required |
| `MONGO_DATABASE` | `raft_service` | Data database |
| `MONGO_COLLECTION` | `state_<node-id>` | Dedicated collection for this node |
| `MONGO_STOP_ON_FAILURE` | `true` | Stops the node after a sustained Apply failure |
| `MONGO_FAILURE_TIMEOUT` | `30s` | Overall deadline for bounded writes and snapshot restoration |

Each node must use its own dedicated collection, with no independent writers modifying that state. There are no default credentials in source. An empty URI preserves the RAM/notifier path. Mongo mode does not use Notifier. `/get` and `/count` still read memory.

### Apply behavior

A successful set atomically writes one document, then updates memory and the applied boundary:

```json
{"_id":"user:12","value_json":"{\"name\":\"Mobin\",\"active\":true}","index":102,"term":7,"deleted":false}
```

The `value_json` field stores JSON text. Delete uses `DeleteOne`, leaving no tombstone document. Writes request majority acknowledgment and journaling. This is not a transaction spanning Mongo and memory or all Raft members.

Commands apply sequentially. Mongo failures retry the same command after `1s`, with a `5s` timeout per attempt. Later commands cannot overtake it, and memory does not advance. Apply holds the FSM lock, so reads can wait during a Mongo outage.

By default, attempts and delays are bounded by `MONGO_FAILURE_TIMEOUT`. On exhaustion, Mongo signals failure and normal shutdown stops HTTP and Raft. Cleanup can take additional time. Shutdown does not remove cluster membership or delete Raft files.

With `MONGO_STOP_ON_FAILURE=false`, Apply retries indefinitely instead of stopping. It does not skip commands or update memory without Mongo. Startup still requires a working Mongo connection. Independent periodic Mongo health checks are not implemented; an idle connection failure is not necessarily detected immediately.

### Restore behavior

Snapshots retain their key-to-value map format. Restore can run during startup or when a running, lagging follower receives a snapshot.

1. Read and validate the snapshot.
2. Create `<collection>_restore_<ObjectID>` in the **same database**.
3. Insert acknowledged batches of up to `500` keys, leaving the current collection untouched.
4. Publish with `renameCollection` and `dropTarget: true`, replacing the original collection. The rename requests majority acknowledgment and journaling.
5. After acknowledgment, replace the FSM map under a short lock and return success. Raft then applies subsequent commands after the snapshot.

The FSM lock is not held while writing Mongo; reads can observe the previous in-memory state. No separate readiness or recovery-time read gate has been added. Publishing Mongo and replacing memory are not one shared atomic operation.

Old keys and tombstones absent from the snapshot do not survive collection replacement. Restored documents have no `index` or `term`, because snapshots do not retain per-key metadata. Subsequent Apply operations write those fields again.

This implementation does not use multi-document transactions. It requires permissions to create, insert, rename within the database, and drop the destination. It replaces the collection with a fresh one; custom indexes, validators, and other collection options are **not copied**. It is intended for the service's ordinary dedicated collection; deployments with custom collection settings or sharding require separate review.

Renaming can invalidate open Mongo cursors and change streams. Failed recovery attempts rebuild the snapshot again. Restore remains bounded by `MONGO_FAILURE_TIMEOUT` even when `MONGO_STOP_ON_FAILURE=false`; sustained recovery failure stops the node. An ambiguous rename result can leave the old collection or the complete snapshot published; partially built temporary data is not published.

Temporary collection cleanup is attempted after each recovery attempt. Abrupt process termination or cleanup failure can leave temporary collections behind. Restore is not general reconciliation for external Mongo modifications: deleting or changing Mongo independently, without a subsequent Restore, is not guaranteed to trigger a full rebuild.

## Relevant logs

| Message / output | Meaning |
| --- | --- |
| `raft set applied` | Set successfully applied on this node; includes `key`, `index`, and `term`, without the value |
| `[GIN]` for set | HTTP request completion, including the parsed `key`; not evidence of a separate Apply |
| `snapshot restore started` | Entry into Restore; includes `mongo_enabled` |
| `snapshot restore completed` | Mongo publication, when enabled, and FSM replacement succeeded; includes `keys`, `duration`, and `mongo_enabled` |
| `Mongo restore failed; retrying snapshot` | A recovery attempt failed and will be retried |
| `failed to clean up Mongo snapshot collection` | Temporary collection cleanup failed |

With the current zerolog settings, `duration` is recorded in milliseconds. Snapshot keys do not individually produce `raft set applied`; that message comes from set commands processed through Apply.

Gin access logs skip `/leader`, `/health`, `/status`, and `/cluster/status`. This skip list does not register a `/health` route. The exact `Rollback failed: tx closed` message is filtered from Go's standard logger; other errors and library behavior remain unchanged.

## Tests

Application tests live separately under `tests/`. Real Mongo tests require `RAFT_TEST_MONGO_URI`. `RAFT_TEST_MONGO_DATABASE` optionally selects the test database, defaulting to `raft_service_tests`. Without a test URI, real Mongo tests are skipped, not executed successfully against Mongo.

Tests use unique collections and clean up their own data. Restore tests also require collection creation, rename, and drop permissions. Connection-failure tests interrupt their own connections through a local TCP proxy without stopping a shared Mongo server.
