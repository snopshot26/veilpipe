![Veilpipe passes service, status and duration through a field allowlist. Customer and cookie fields stay behind.](docs/cover.png)

# Veilpipe

You need response times from a stream of JSON logs. The same logs also carry customer details, request paths and cookies. **Veilpipe copies only the scalar fields you name** into a new JSON Lines stream.

**Need every field?** Use `-require-all`. Paths are case-sensitive. By default, missing fields are omitted and a record with no matches produces `{}` without an error.

## Try it with two events

From the repository root with Go 1.22 or newer, run

```sh
go build -o veilpipe .
./veilpipe -keep service,http.status,duration_ms < examples/events.jsonl
```

Compare the [input events](examples/events.jsonl) with the [expected output](examples/output.jsonl).

```jsonl
{"duration_ms":84,"http.status":201,"service":"orders"}
{"duration_ms":17,"http.status":304,"service":"web"}
```

The summary `emitted=2 rejected=0` goes to standard error. Redirect standard output to a file to keep it machine-readable.

## Check a Go test stream

After the build above, require the `Action` field on each event. In Bash, use `pipefail` so a failed test also fails the pipeline.

```sh
set -o pipefail
go test -count=1 -json ./... | ./veilpipe -require-all -keep Action
```

For example, the package start event becomes `{"Action":"start"}`. Using lowercase `action` instead rejects events that only have `Action`. Package events can omit `Test`, so requiring `Action,Test` rejects those events and Veilpipe exits with code 1.

## Require every selected field

By default, Veilpipe emits a partial record when a selected path is missing. Add `-require-all` to skip the entire record if any selected path is missing, including a parent key. Repeating a path in `-keep` has no effect.

```sh
./veilpipe -require-all -keep service,http.status <<'EOF'
{"service":"orders","http":{}}
{"service":"web","http":{"status":null}}
EOF
```

The first event lacks `http.status`. The second has an explicit JSON `null`, which counts as present. Only the second event reaches standard output.

```jsonl
{"http.status":null,"service":"web"}
```

Veilpipe writes `emitted=1 rejected=1` to standard error and exits with code **1**. Rejected records never appear in diagnostics.

## What happens at the boundary

| Input | Decision |
| --- | --- |
| An unlisted field or a new nested object | Omit it. |
| A missing field | Omit the key by default. With `-require-all`, reject the record. |
| A dotted selector such as `http.status` | Traverse nested keys and emit a flat key. Literal dots in field names cannot be selected. |
| An object or array at a selected leaf, or a non-object parent | Reject the record to avoid copying a subtree. |
| Duplicate keys anywhere, invalid UTF-8, malformed JSON or nesting beyond 64 levels | Reject the record and continue. |

The [decoder](main.go) walks tokens to catch duplicate names before a map can overwrite them. It keeps JSON numbers in their original representation. Processing holds one record at a time, with a 1 MiB line limit.

**Choose fields carefully.** Values pass through unchanged. A free-text message can still contain personal information even if its field name looks harmless. Veilpipe does no content classification.

## Pipeline behavior

Exit code **0** means a clean run. **1** means at least one rejected record. **2** means a usage, size or I/O error. Earlier output can already have been written. Use a temporary file and promote it only on success when partial exports are unacceptable.

```sh
go test ./...
go vet ./...
```

[Tests](main_test.go) cover large integers, ambiguous records, rejected input, stream limits and both examples.
