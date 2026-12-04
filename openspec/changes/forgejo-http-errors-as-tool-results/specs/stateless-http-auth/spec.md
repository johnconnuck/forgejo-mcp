<!-- SPDX-License-Identifier: GPL-3.0-or-later -->

## MODIFIED Requirements

### Requirement: A rejected per-request credential has a dedicated JSON-RPC error code

In `passthrough` mode on `http` and `sse`, a tool call or resource read during which Forgejo answered `401` to the caller's per-request credential SHALL fail with JSON-RPC error code `-32004` and the message `Forgejo rejected the access token`, whatever error the handler itself returned. A tool call that fails on any other Forgejo HTTP error response SHALL NOT use that code, and SHALL be answered with a tool result that has `isError: true` and names the status. Every other failure SHALL keep its current code.

#### Scenario: A revoked token fails with -32004

- **WHEN** a `tools/call` request carries `Authorization: token T` and Forgejo answers `401` to `T`
- **THEN** the JSON-RPC response SHALL be an error with code `-32004`
- **AND** its message SHALL be `Forgejo rejected the access token`

#### Scenario: A resource read with a revoked token fails with -32004

- **WHEN** a `resources/read` request carries a credential that Forgejo answers with `401`
- **THEN** the JSON-RPC response SHALL be an error with code `-32004`

#### Scenario: Insufficient scope is not a rejection

- **WHEN** Forgejo answers `403` to a tool call made with the per-request credential
- **THEN** the HTTP response SHALL have status `200` and SHALL NOT carry a `WWW-Authenticate` challenge
- **AND** the response SHALL be a tool result with `isError: true` whose text names the `403`
- **AND** it SHALL NOT be a JSON-RPC error, with code `-32004` or any other

#### Scenario: The SSE transport reports the code

- **WHEN** the server runs on `sse` in `passthrough` mode and Forgejo answers `401` to the caller's credential during a tool call
- **THEN** the result delivered on the event stream SHALL be an error with code `-32004`
