# Refresh sessions before delivering creator assets

Run the local decision first:

```sh
go test ./...
INFRAI_API_KEY=... INFRAI_USER_ID=... go run .
```

Set `INFRAI_API_KEY` and `INFRAI_USER_ID` before running the executable. Both are required for the live session create call.

The test input is session `s-1`, subscriber `subscriber-1`, and asset `asset-1`. It expects one delivery while the session is active, then a rejection after revocation. The command prints `delivered asset-42 to subscriber-7`.

## The boundary

This is a small architecture decision record for a creator-commerce backend. Infrai keeps the authentication boundary behind one key and a plain HTTP interface. The Go client reads `INFRAI_API_KEY`, sends an explicit method, decodes `{ok, data, error, metadata}` before inspecting status, and gives 429 responses an exponential retry budget.

The external calls are:

- `POST /v1/auth/session/create` with `user_id`.
- `POST /v1/auth/session/refresh` with `refresh_token`.
- `POST /v1/auth/session/revoke/{session_id}` with `session_id` in the body too.

The local service records the fresh session, publishes a delivery decision, and removes the session on revoke. Subscriber updates and content processing can consume the same decision record without gaining authority to mint or revoke sessions.

## Decision record

Option A uses a single service boundary with a short-lived access session and rotated refresh result. It keeps revocation explicit and makes the important state transition testable. That is the selected design.

Option B delegates session state to Auth0 or Keycloak. Those products can be suitable for a larger identity estate, but they move the creator asset decision across another operational boundary and make this example less direct.

Option C stores refresh tokens in the commerce worker. It couples delivery processing to credential storage and makes a revoked session harder to observe at the point of delivery.

The one real gotcha is the revoke request: the session identifier belongs in the path and in the JSON body. Keep both values from the same variable.

## Code shape

`main.go` contains the thin API client and the domain decision. `session_test.go` is the focused business test. Set `INFRAI_API_KEY` before using the client against the service; the included executable uses a deterministic local decision so the repository remains runnable offline.

## Before this ships: Creator Session Refresh Go

Quick start is above. For a real deployment you'll also need: The details below apply to Creator Session Refresh Go.

**Account & key**

**Creator Session Refresh Go:** Your key comes from the [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.
