# 01: Give the API reply shapes one Go owner

Delivers: none
Tests: acceptance/01

Move the request and reply types, header names and fixed values into one package that the server uses and a Go client can import. No reply changes by a byte.

## Acceptance

1. Same requests to a build of 02641da and to the current build, on identical repositories (rename, binary, generated, vendored, seeded steps, diagram, interface change), covering every route at HEAD plus refusals 400, 401, 404, 409, 412 and 428 - HTTP API; catches: a renamed, dropped, reordered or retyped JSON member, or a changed status; expected: characterisation, same status and body bytes as 02641da after masking the token, port and times, ignoring only the added `draft` and `arrangement` members of /api/status and the value of `status_interval_ms` in /api/session; doubles: fake `open`; reuse: `world`/`proc` model in cmd/rvw/harness_test.go

## Out of scope

New routes or fields.
