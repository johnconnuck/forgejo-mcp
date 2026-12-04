<!-- SPDX-License-Identifier: GPL-3.0-or-later -->

## 1. Recognise Forgejo's answer

- [x] 1.1 Build the operator-token SDK client per call when the call collects answers.
- [x] 1.2 Record the SDK transport's error responses, `401` excepted, also with TLS settings configured.
- [x] 1.3 Convert, in a tool middleware inside the rejection middleware, errors reported through `to.ErrorResult` that are a `*forgejo.HTTPError` or match a recorded answer.

## 2. Verify

- [x] 2.1 Cover `404` and `403` on the SDK and raw-HTTP paths, for the operator's and a per-request token.
- [x] 2.2 Cover the errors that stay protocol errors, among them an internal fault after a tolerated `404`.
- [x] 2.3 Update the "Insufficient scope is not a rejection" test to the modified scenario.

## 3. Document

- [x] 3.1 Describe error handling for tool authors in `DEVELOPER.md`.
