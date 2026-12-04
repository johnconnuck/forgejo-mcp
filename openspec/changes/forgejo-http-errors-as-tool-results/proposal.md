<!-- SPDX-License-Identifier: GPL-3.0-or-later -->

# Proposal: answer a Forgejo HTTP error with a tool result

## Why

A tool whose request to Forgejo failed with an HTTP error answered with the JSON-RPC protocol error `-32603` (#785). The MCP specification puts API failures under tool execution errors, reported in the tool result with `isError: true`. Clients that treat a protocol error as a server or transport failure hide "not found" or "forbidden" from the model.

`stateless-http-auth` pins the old answer for one case: after a `403` to the per-request credential "the call SHALL fail as it does today". That wording has to change with the behaviour.

## What Changes

- A tool call that fails on a Forgejo HTTP error response other than `401` yields a result with `isError: true`, carrying the status and Forgejo's message. **Client-visible:** clients that matched on the JSON-RPC error now receive a result.
- Invalid or missing arguments, internal faults and requests without any response stay JSON-RPC protocol errors.
- **Unchanged:** every `401` (`-32004` and the challenge in `passthrough`, the server-side message in `resource-server` mode, the protocol error on `stdio`), and resource reads.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `stateless-http-auth`: a `403` to the per-request credential is a tool result with `isError: true`, still never `-32004` and never a challenge.

## Impact

- **Code:** `pkg/to` marks errors reported through `ErrorResult`; `pkg/forgejo` records the SDK's error responses per call and builds an SDK client per call for the operator's token; `operation/toolerror.go` converts.
- **No new flags, no extra Forgejo request per call.** Related: #785, #701, #712.
