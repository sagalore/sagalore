# Sagalore HTTP API

Players sign in with Battle.net. The companion session is `gss_` and lasts 30 days. External clients use a personal token `gst_`. `ADMIN_TOKEN` is ops only.

The Go module path is still `github.com/sagalore/sagalore` until the public snapshot. Paths stay `/v1/sagas`.

## Login

`GET /v1/auth/bnet/start?attempt=` redirects to `https://oauth.battle.net/authorize` (authorization code, PKCE, scope `openid wow.profile`).

`GET /v1/auth/bnet/callback` exchanges the code with `BNET_CLIENT_ID` and `BNET_CLIENT_SECRET`, reads userinfo (`id`, `battletag`), merges or creates the player, and stores the session on the attempt.

`GET /v1/auth/bnet/poll?attempt=` returns the session when the browser flow finishes, or `202` while it is pending.

The redirect URI is `{PUBLIC_BASE_URL}/v1/auth/bnet/callback`. Each host registers its own Battle.net app.

`POST /v1/auth/dev` with `Authorization: Bearer $SAGALORE_DEV_TOKEN` issues a session without calling Blizzard. Dev and CI only.

Login merges an existing player by `bnet_account_id`, else by BattleTag. No other key.

## Tokens

| Method | Path | |
| --- | --- | --- |
| `POST` | `/v1/me/tokens` | Mint `gst_`. The raw token is in the response once. It does not expire. An OAuth access token cannot call this. |
| `DELETE` | `/v1/me/tokens/{id}` | Revoke. A session or hand-minted `gst_` can revoke an OAuth access token, which also revokes its refresh tokens. An OAuth access token cannot call this. |

External clients can also obtain a `gst_` access token from the OAuth 2.1 authorization server. That token expires. A refresh token (`gsr_`) is not an API key. See [oauth.md](oauth.md).

A `401` from a player route includes `WWW-Authenticate` with `resource_metadata` when `PUBLIC_BASE_URL` is set, so a client can discover the authorization server (RFC 9728).

Saga and group writes reject `ADMIN_TOKEN`, `created_by`, and user-identity headers. The signed-in account is the author.

## Groups

Session or `gst_`:

| Method | Path | |
| --- | --- | --- |
| `POST` | `/v1/groups` | Create. Caller becomes owner. |
| `PATCH` | `/v1/groups/{id}` | Owner. Body `{name, locale}`. Locale is `en` or `nb`. The slug does not change. |
| `DELETE` | `/v1/groups/{id}` | Owner. Body `{"confirm_slug":"<slug>"}` must match the group's slug. `{id}` is the group id or the slug. Personal groups are `400`. See below. |
| `GET` | `/v1/groups` | Groups the account belongs to. |
| `GET` | `/v1/groups/{id}/members` | Members of a group you belong to. |
| `GET` | `/v1/groups/{id}/leaderboard?period=all\|month\|week\|today` | Ranked characters in a group you belong to. `period` defaults to `all`. |
| `POST` | `/v1/groups/{id}/invites` | Owner. Body `{name, realm, battletag?}`. |
| `GET` | `/v1/groups/{id}/invites?status=pending` | Owner or member. Pending outgoing invites: character `name`, `realm`, `invited_at`. Other `status` values are `400`. |
| `DELETE` | `/v1/groups/{id}/invites/{inviteId}` | Owner revokes a pending invite. A member or outsider gets `403`. An accepted or declined invite is `409`. |
| `GET` | `/v1/me/invites` | Pending invites addressed to the caller (character or BattleTag). This does not create include-invites. `GET /v1/sync` still does, for alts that are not participating. |
| `POST` | `/v1/invites/{id}/accept` | Join the account. If that character is already synced, marks it participating. Accept does not create a character. |
| `POST` | `/v1/invites/{id}/decline` | Permanent for that invite. |
| `POST` | `/v1/groups/{id}/join-links` | Owner. Body `{mode?, expires_in_sec?, max_uses?}`. `mode` is `open` or `gated` (default `gated`). Default TTL is 7 days (min 1 hour, max 90 days). Response includes `token` and `url` once. Personal groups are forbidden. |
| `GET` | `/v1/groups/{id}/join-links` | Owner. Metadata only (no raw token). |
| `DELETE` | `/v1/groups/{id}/join-links/{linkId}` | Owner revokes a link. |
| `GET` | `/v1/groups/{id}/join-requests?status=pending` | Owner. Gated redeem requests. |
| `POST` | `/v1/groups/{id}/join-requests/{requestId}/approve` | Owner. Adds the requester and marks their selected characters participating. |
| `POST` | `/v1/groups/{id}/join-requests/{requestId}/reject` | Owner. |
| `GET` | `/v1/join/{token}` | Public link info. With a Bearer token, also returns the caller's synced `characters`. |
| `POST` | `/v1/join/{token}` | Redeem. Body `{character_ids:[…]}`. `open` joins immediately; `gated` creates a pending request. Characters must already belong to the caller (companion sync). |
| `GET` | `/join/{token}` | Thin browser UI (OAuth chrome). Battle.net sign-in, then checkboxes for synced characters. Empty roster tells the player to run the companion first. |
| `GET` | `/groups` | Owner console (same Battle.net sign-in). Create and edit groups, invite by name and realm, mint and revoke join links, approve or reject requests, remove members. |
| `GET` | `/groups/{id}` | That console for one group. Only the owner. |
| `POST` | `/v1/groups/{id}/leave` | Leave. If the owner leaves, the oldest remaining member becomes owner. The last owner leaving leaves an ownerless group. Deleting the group is `DELETE` above. |
| `DELETE` | `/v1/groups/{id}/members/{playerID}` | Owner removes a member. |
| `PUT` | `/v1/groups/{id}/webhook` | Owner. `{"url":"..."}` (empty clears). JSON event POSTs — see [webhooks.md](webhooks.md). |
| `PUT` | `/v1/groups/{id}/locale` | Owner. `en` or `nb`. |
| `GET` | `/v1/me/characters` | Characters synced to the signed-in account. |
| `PUT` | `/v1/characters` | Companion sync. The signed-in Battle.net account is the only writer of name, realm, race, class, and level. |
| `POST` | `/v1/level` | Level-up from the companion. Not a manual edit. |
| `POST` | `/v1/complete` | Records the finish, including `level_at_completion`. Race, class, and level on the body do not change the character row. |
| `PATCH` | `/v1/characters/{id}` | Owner only. `{"participating":true}` and/or `{"backstory":"..."}`. Name, realm, race, class, and level are rejected with `character_readonly`. |

### Deleting a group

`DELETE /v1/groups/{id}` is the owner's session or `gst_` token. `ADMIN_TOKEN` cannot call it. The body is `{"confirm_slug":"<group slug>"}` and that value must equal the stored slug, so a stray click does not remove the group. `{id}` may be the group UUID or the slug.

Only the owner may delete. A member or anyone else gets `403`. A missing id or slug is `404`. A personal group (the auto-created per-player group) is `400` even for its owner. A wrong or missing `confirm_slug` is `400` and the group stays.

The delete removes the group and the rows that belong to it: memberships, invites, join links and requests, sagas (including versions and assignments), and progress. Completion screenshots that nothing else references go too. `webhook_url` and `webhook_meta` live on the group row, so the webhook and any Discord alert config in `meta` go with it. Adventure-log rows are kept, with the group and saga links cleared. `DELETE /v1/admin/groups/{id}` runs the same cleanup and may also delete a personal group. `POST /v1/groups/{id}/leave` does not delete the group.

### Join links

Shareable alternative to naming a character. Targeted invites (`POST …/invites`) and the in-game Accept dialog stay as they are.

- **open** — after Battle.net auth and character selection, the account joins and only the checked characters get `participating=true`.
- **gated** — same selection creates a join request; the owner must approve.
- Characters come from companion sync, not Blizzard’s profile API. If the roster is empty, run the companion once, then reload `/join/…`.
- Marketing / Discord can deep-link to `{PUBLIC_BASE_URL}/join/{token}`. MCP wrappers and website polish live outside this repo.
- After join (or while a gated request is pending), the page offers **Install Sagalore** → `SAGALORE_SITE_URL` (default `https://sagalore.app`).
- Group webhooks fire `join.joined` / `join.requested` / `join.approved` / `join.rejected` (see [webhooks.md](webhooks.md)).

### Group console

`GET /groups` is the browser page for the same routes. Sign-in is Battle.net, stored as a short-lived consent cookie on `/groups` (the same kind of cookie as `/join/{token}`). Owners can create a group, edit its name and locale, invite a character by name and realm, mint and revoke join links (`open` or `gated`, duration, optional max uses), approve or reject gated requests, and remove members. A player who is only a member can see the group on the list and cannot open the management page. Personal groups stay invite-free. The page does not create or edit characters; those still come from companion sync. When `SAGALORE_DEV_TOKEN` is set, `GET /groups/dev-login?token=&battletag=` signs in an existing BattleTag the way the join page does.

## Sagas

`GET /v1/sync` returns sagas in groups the player belongs to, that player's progress, and completions limited to those groups. Party credit for a kill counts only characters whose accounts are members of the same group.

The response includes `protocol` (`version` is current, plus `min` and `max`). Companions send `X-Sagalore-Protocol` on every call. A missing header is protocol 1, and that value stays inside `min` so companions from before the handshake keep syncing. The window always includes the current protocol and the previous one. A value below `min` or above `max` gets `426` with `upgrade_required` or `protocol_mismatch` and a message to update, then `/reload`. The companion writes `protocol` into `SagaloreData.lua`. Protocol 3 is `show_count: false` on item steps. An addon whose own protocol is lower shows that line once in chat and keeps an update line in the saga log, instead of ignoring the flag. A saga step it does not understand is labelled as needing a newer version instead of being tracked. A companion below the server's current protocol gets the same update notice and still syncs while it is inside `min`–`max`.

`POST /v1/sagas` — any member. Body field `group` is a slug when it is a string. If the player is in exactly one group it may be omitted. Non-members get `403`.

`PATCH /v1/sagas/{id}` — the author. `changes` is a short list of notes stored on the new version. When it is omitted, the server writes one line per changed field (`Updated title`, `Updated description`, `Updated steps`, `Retired saga`, and the same kind of line for the other edited fields). Send `changes` when those words should be the author's. A cover-only upload does not bump the version and does not need `changes`.

`image_url` on `POST /v1/sagas` and `PATCH /v1/sagas/{id}` is an https URL. The API fetches it (public addresses only, port 443, at most 8 MiB, png / jpeg / gif / webp) and stores the bytes. This is the cover path for a client that cannot PUT a presigned upload URL. A presigned upload host may need to be allowed by the chat client in use before that PUT succeeds. The response field `image_url` is still the stored cover path, not the source URL. A cover-only `image_url` does not bump the version.

An item step requires `item_id`. Omitted `count` is stored as 1 so the addon can track it. `memory` defaults to `hold`. `show_count: false` tells the addon to print the step text alone: no `(have/need)` suffix and no item name appended after the text. Omit `show_count` to keep the suffix. See [sagas-api.md](sagas-api.md).

`POST /v1/complete` — the character's account must be a member of the saga's group. Optional `started_at` (RFC3339) is the addon clock when the first goal of that saga gained progress. The server stores `duration_sec` = `completed_at` - `started_at` when the start is not after the finish. Both times are addon-reported and are not checked against the game server. A second finish for the same character and saga stays `already_completed`. The table can hold more than one finish row so repeatable sagas can be added later; that behavior is not enabled.

`GET /v1/sagas/{id}` is readable by any member of the saga's group. `?sort=completed_at` orders `completed_by` newest first. `?sort=completion_time` orders by `duration_sec` ascending, with missing durations last. The default order is oldest first.

`GET /v1/sync` includes `duration_sec` on completions and `leaderboards` for every group the player belongs to, one entry per period (`all`, `month`, `week`, `today`). Periods are calendar windows in Europe/Oslo. The count is distinct sagas, per character, and only characters whose account is still in the group. There are no points.

## Ops

| Method | Path | |
| --- | --- | --- |
| `DELETE` | `/v1/admin/sagas/{id}` | Hard-delete one saga. |
| `DELETE` | `/v1/admin/groups/{id}` | Delete the group. Same cleanup as the owner delete (memberships, invites, sagas, progress, webhook and Discord alert config). Operators may delete a personal group. No `confirm_slug`. |
| `GET` | `/v1/admin/characters` | Read characters. |
| `POST`, `PATCH`, `DELETE` | `/v1/admin/characters…` | `403 character_readonly`. Character rows are written by Battle.net sync (`PUT /v1/characters`, `POST /v1/level`), not by an operator. |

Seed runs from `sagalore-api seed` or `make dev`. It does not run on server boot.

## Errors

`error` is the code and the contract. `message` is English. Clients may translate known codes. Group locale (`en` / `nb`) is for companion and addon chrome.

See [sagas-api.md](sagas-api.md) for the saga document and [self-hosting.md](self-hosting.md) for deployment.
