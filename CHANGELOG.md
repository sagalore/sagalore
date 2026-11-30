# Changelog

## Unreleased

### Owner can delete a group

`DELETE /v1/groups/{id}` lets the owner permanently delete a group. The body must be `{"confirm_slug":"<group slug>"}` and that value must match the stored slug. The path accepts the group id or the slug. A non-owner gets `403`. A missing group is `404`. Personal groups are `400`. Memberships, invites, join links and requests, sagas, progress, and the group's webhook URL and `webhook_meta` (Discord alert config) are removed with the group. `DELETE /v1/admin/groups/{id}` uses the same cleanup. The reference MCP tool is `delete_group` (group id or slug, plus `confirm_slug`). See [docs/API.md](docs/API.md).

## Character rows stay on the Battle.net sync

`POST /v1/complete` still stores `level_at_completion` and may send race, class, and level on the webhook, but it no longer writes those fields onto the character. `POST /v1/invites/{id}/accept` still joins the account and, when that character is already synced, marks it participating. Accept does not insert a character. The next `PUT /v1/characters` for that name and realm opts the new row in. A later sync does not turn `participating` back on after the owner switches it off. Name, realm, race, class, and level are still written only by `PUT /v1/characters` and `POST /v1/level`.

## Protocol 3 for hidden item counts

`show_count: false` is protocol 3, shared by the API, the companion, and the addon. The companion writes that number into `SagaloreData.lua`. An older protocol-aware addon shows the update line once in chat, and keeps it in the saga log, instead of drawing the count suffix. A companion below the server's current protocol gets a desktop notice to update, then `/reload`, and still syncs while it is inside the server's min–max range. A missing `X-Sagalore-Protocol` header stays protocol 1 so companions from before the handshake keep working.

## Saga edits without a changes note

`PATCH /v1/sagas/{id}` still stores `changes` on the new version. When the field is omitted, the server writes one short line per changed field (`Updated title`, `Updated steps`, `Retired saga`, and the same kind of line for the other edited fields). Send `changes` when those words should be the author's. A cover-only patch still does not bump the version. See [docs/API.md](docs/API.md).

## Cover from an image URL

`POST /v1/sagas` and `PATCH /v1/sagas/{id}` accept `image_url`, an https URL the API fetches itself. The host must be public, the port is 443, and the body must be a png, jpeg, gif, or webp of at most 8 MiB. A cover-only `image_url` does not bump the version. The response field `image_url` remains the stored cover path. A presigned upload URL is separate: the chat client in use may need that host allowed before the PUT succeeds. See [docs/sagas-api.md](docs/sagas-api.md).

## Item steps can hide the count

An item step still defaults `count` to 1, and that count is what the addon tracks. `show_count: false` hides the in-game `(have/need)` suffix and does not append the item name after the step text. Omit the flag to keep the suffix. The companion writes `show_count = false` into `SagaloreData.lua`. Older addons ignore the flag until they are updated.

## MCP guide

`create_saga` states that item steps require `item_id` and default to memory `hold`, and that `show_count: false` hides the count suffix. `create_saga` and `update_saga` accept `image_url`. `update_saga` describes `changes` as optional. `get_saga` returns the saga JSON and does not build an HTML view.

## Group admin console

Owners manage groups in the browser at `/groups` on the API host (Battle.net sign-in, same chrome as `/join/{token}`). The page creates a group, edits its name and locale (`PATCH /v1/groups/{id}`), invites a character by name and realm, mints and revokes join links, approves or rejects gated requests, and removes members. Only the owner can open a group's management page. Personal groups stay invite-free. Characters are not created or edited here. See [docs/API.md](docs/API.md).

## MCP feedback

`submit_feedback` on `cmd/sagalore-mcp` opens a GitHub issue labelled `feedback` using `SAGALORE_GITHUB_TOKEN` (repo `SAGALORE_FEEDBACK_REPO`, default `sagalore/sagalore`). Reports are rate-limited. The issue contains the text the user wrote, not their BattleTag or email, unless they typed those themselves.

## MCP guide

`cmd/sagalore-mcp` is a stdio MCP server. Every tool description includes an example. `how_it_works` explains the addon, the companion, Battle.net sync, objective types, and `/reload`. `SAGALORE_TOKEN` is a personal token; `SAGALORE_API_URL` defaults to `https://api.sagalore.app`.

## Character data is sync-only

Admin create, patch, and delete of characters return `403 character_readonly`. Name, realm, race, class, and level are written by the signed-in companion (`PUT /v1/characters` and `POST /v1/level`). The owner may still set `backstory` with `PATCH /v1/characters/{id}`.

## Protocol handshake

The API, companion, and addon share an integer protocol (`X-Sagalore-Protocol`, advertised on `GET /v1/sync` as `protocol.version` / `min` / `max`). The server accepts the current value and the previous one. A companion below that range gets `426 upgrade_required` and is asked to update, then `/reload`. The addon shows the same update message when saved data is newer than its code, and labels unknown saga steps as needing a newer version.

## Webhook delivery retries

Outbound group webhooks retry on HTTP `429`/`5xx` and transport errors (honour `Retry-After`, exponential backoff). Deliveries are spaced ~750ms on a single worker so Discord rate limits are less likely during multi-saga creates. See [docs/webhooks.md](docs/webhooks.md).

## Group webhook enrichment

Saga webhook events include structured `objectives` and optional signed `image_url`. Groups may store opaque `webhook_meta` (JSON) via `PUT /v1/groups/{id}/webhook` (`meta`); it is copied onto each event. Owners can `GET /v1/groups/{id}/webhook`. See [docs/webhooks.md](docs/webhooks.md). The Smia Sagalore MCP adds `webhook_guide`, `set_group_webhook`, Discord helpers, and a Discord format relay.

## Join group links

Owners can mint time-limited shareable join URLs (`open` or `gated`) via `POST /v1/groups/{id}/join-links`. Redeem is `POST /v1/join/{token}` (JSON) or the thin browser page at `/join/{token}` (Battle.net sign-in + character checkboxes from companion sync). After join (and on empty roster) the page links **Install Sagalore** to `SAGALORE_SITE_URL` (default `https://sagalore.app`). Gated requests need owner approve/reject. Personal groups stay link-free. Group webhooks get `join.joined`, `join.requested`, `join.approved`, and `join.rejected`. See [docs/API.md](docs/API.md) and [docs/webhooks.md](docs/webhooks.md).

## Open-source cleanup

Go module and update feed are `github.com/sagalore/sagalore` / `sagalore/sagalore`. Environment variables are `SAGALORE_*` only. Release assets are `sagalore-*` and `Sagalore-addon.zip`. Realtime Postgres notify uses the `sagalore_events` channel. The marketing site lives in [sagalore/website](https://github.com/sagalore/website); this repo no longer serves a landing page or ships host-vendor config.

## Leaderboards

Group members can read `GET /v1/groups/{id}/leaderboard?period=all|month|week|today`. The rank is how many distinct sagas a character has completed in that Oslo calendar window. There are no points. `GET /v1/sync` includes the same boards so the addon can show them. Any member of the saga's group can read `GET /v1/sagas/{id}`. Saga activity accepts `sort=completion_time` (fastest first) or `sort=completed_at` (newest first) and includes `duration_sec`. The addon records `started_at` when the first goal gains progress. Repeatable sagas are not enabled; the progress table can already store more than one finish per character and saga.

## OAuth 2.1 authorization server

External clients can register, send the player through Battle.net and a consent page, and call the API with a `gst_` access token. Refresh tokens rotate. Reusing an old refresh token revokes that client. The consent cookie is a short-lived sign-in for that page, not an API session. See [docs/oauth.md](docs/oauth.md).

## Group invites

Groups gained `GET /v1/groups/{id}/invites?status=pending` (owner or member), `DELETE /v1/groups/{id}/invites/{inviteId}` (owner), and `GET /v1/me/invites`.
