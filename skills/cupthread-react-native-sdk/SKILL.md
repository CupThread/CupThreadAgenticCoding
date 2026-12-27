---
name: cupthread-react-native-sdk
description: Guide for integrating and using the CupThread React Native and Expo SDK in TypeScript applications.
---

# CupThread React Native SDK Guide

The **CupThread React Native SDK** (`@cupthread/react-native`) provides cross-platform UI components and client APIs for integrating user feedback, feature requests, roadmaps, and changelogs into React Native and Expo applications (iOS, Android, and Web).

## Documentation & Repository
- **GitHub Repository**: [https://github.com/CupThread/CupThreadReactNativeSDK](https://github.com/CupThread/CupThreadReactNativeSDK)
- **Official Website**: [https://cupthread.com](https://cupthread.com)

---

## 🤖 Quick Prompt for Coding Agents

```text
Integrate the CupThread SDK (feedback, roadmap, and feature requests screens) into this React Native app. Scaffold a dedicated configuration helper with a placeholder for the App Key, and at the end, remind me with step-by-step instructions on how to set my App Key safely (e.g. via .env or EXPO_PUBLIC_CUPTHREAD_APP_KEY).
```

---

## Installation

```sh
# npm
npm install @cupthread/react-native

# yarn
yarn add @cupthread/react-native

# expo
npx expo install @cupthread/react-native
```

---

## Setup & Initialization

```tsx
import React from 'react';
import {
  FeedbackClient,
  CupThreadProvider,
  RoadmapBoardScreen,
  FeatureRequestsScreen,
  WhatsNewScreen,
  ChangelogOverlay,
} from '@cupthread/react-native';

// 1. Initialize client with your App Key from the CupThread Console
const client = new FeedbackClient({
  baseUrl: 'https://api.cupthread.com',
  appKey: 'app_xxx',
});

// 2. Wrap your root component in CupThreadProvider
export default function App() {
  return (
    <CupThreadProvider client={client}>
      <RoadmapBoardScreen />
    </CupThreadProvider>
  );
}
```

---

## Ready-Made React Native Screens

Wrap your component tree in `<CupThreadProvider client={client}>` to automatically inherit developer console skin and theme settings.

- **`<RoadmapBoardScreen />`**: Kanban roadmap board with column tabs, cards, and stage chips.
- **`<FeatureRequestsScreen />`**: Searchable feature requests list with optimistic upvoting, version filter chips, and new request modal.
- **`<WhatsNewScreen />`**: Interactive changelog release notes with Markdown rendering and email updates subscription.
- **`<ChangelogOverlay visible={...} onClose={...} />`**: In-app modal announcing newest release notes.
- **`<FeedbackComposer visible={...} onClose={...} />`**: Structured feedback form with attachment uploads.
- **`<UserProfileScreen userId={...} />`**: Public user and developer profile page.

### Example: Presenting Latest Changelog on Launch

```tsx
import React, { useState } from 'react';
import { View, Button } from 'react-native';
import { CupThreadProvider, ChangelogOverlay, FeedbackClient } from '@cupthread/react-native';

const client = new FeedbackClient({
  baseUrl: 'https://api.cupthread.com',
  appKey: 'app_xxx',
});

export function MainScreen() {
  const [showChangelog, setShowChangelog] = useState(false);

  return (
    <CupThreadProvider client={client}>
      <View style={{ flex: 1, justifyContent: 'center', alignItems: 'center' }}>
        <Button title="What's New" onPress={() => setShowChangelog(true)} />
        <ChangelogOverlay visible={showChangelog} onClose={() => setShowChangelog(false)} />
      </View>
    </CupThreadProvider>
  );
}
```

---

## Payment-Attribute Signing (HMAC-SHA256, DATA-03)

> **⚠️ SDK status — the React Native SDK cannot sign payment attributes.** `updateUserAttributes` options carry `userToken`/`isPaying`/`plan`/`mrr`/`currency` only and there is no signing code anywhere in the SDK, so **every call containing a payment attribute — now including `currency` (DATA-07) — returns `422 payment_attributes_require_signature`** (the SDK's own JSDoc example included) until [CupThreadReactNativeSDK#86](https://github.com/CupThread/CupThreadReactNativeSDK/issues/86) lands. Until then, either (a) keep the SDK for identity-only updates (currency-only updates need a signature too since DATA-07) and report payment attributes from a trusted backend, or (b) send the raw signed `PUT` yourself. The JS snippet below is the **workaround** for option (b), not the normal integration path.

`PUT /api/v1/public/apps/{appKey}/user` only persists paying status, plan, MRR, and currency when the request is **signed with the app's SDK signing secret** (developer console: *App Access → App Credentials → SDK signing secret*). Whenever the body contains any of `isPaying`, `mrr`, `plan`, or `currency` (an explicit JSON `null` counts), it must also carry `signature` (64-char hex HMAC-SHA256, case-insensitive) and `timestamp` (epoch seconds) — both plain body fields. Since DATA-07, `currency` is a signed attribute too (it is the unit of `mrr`), so identity-only writes are the only unsigned path left; a signed update that omits `currency` preserves the stored currency instead of coercing it to `USD` — `USD` applies only when a profile is created with no stored currency. Rejections happen before any profile row is created:

- `422 payment_attributes_require_signature` — payment fields without `signature` + `timestamp`
- `422 sdk_signing_secret_not_configured` — the app has no signing secret yet
- `401 stale_signature` — `timestamp` more than ±300 s from server time
- `401 invalid_signature` — wrong key or tampered values

**Canonical string** — HMAC-SHA256-sign the exact bytes of this newline-joined string (no trailing newline) and hex-encode the digest:

```
cpt-user-attrs-v1
<appKey>
<userToken>
<isPaying: true|false|unset>
<plan: value|null|unset>
<mrr: canonicalNumber|null|unset>
<currency: valueAsSent|unset>
<timestamp: epochSeconds>
```

- Absent fields sign as `unset`, explicit JSON `null` as `null` (omitting `plan` ≠ sending `"plan": null`). `userToken` is the body value when present, else the `X-User-Token` header value. The server verifies the HMAC over the token **exactly as presented** — send the same spelling you signed (mixed-case UUIDs included); it folds the token to lowercase only for identity storage, so signing one spelling and sending another fails `401 invalid_signature` (issue #260).
- `canonicalNumber` is exactly JS `Number.prototype.toFixed(2)` with trailing zeros and a trailing `.` stripped (`1200.00 → "1200"`, `99.50 → "99.5"`); exact binary ties pick the larger n (`10.125 → "10.13"`). Compute it from the raw JSON value as sent.
- Sign immediately before sending (±300 s freshness window) and don't mutate signed values when appending `signature`/`timestamp` to the body.

**Workaround (b) — HMAC helper for the raw signed `PUT`** (the SDK call itself cannot sign):

```js
async function userAttrsSignature(canonical, secret) {
  const key = await crypto.subtle.importKey(
    "raw", new TextEncoder().encode(secret),
    { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  const mac = await crypto.subtle.sign(
    "HMAC", key, new TextEncoder().encode(canonical));
  return [...new Uint8Array(mac)]
    .map((b) => b.toString(16).padStart(2, "0")).join("");
}
```

Hermes does not expose a global `crypto.subtle` — polyfill with `react-native-quick-crypto` (or use `expo-crypto`'s `HmacDigest`) before calling this on device.

**Cross-check your port** against this reference vector before shipping: secret `cpt_sk_test_secret_0123456789abcdef`, appKey `app_demo12345`, userToken `3fa85f64-5717-4562-b3fc-2c963f66afa6`, timestamp `1758000000`, body `{"isPaying":true,"plan":"pro","mrr":299.5,"currency":"USD"}` → canonical `cpt-user-attrs-v1\napp_demo12345\n3fa85f64-5717-4562-b3fc-2c963f66afa6\ntrue\npro\n299.5\nUSD\n1758000000` → signature `59bc1177751f4c36f9caeed8c763cde9ee18835196acd1b6d4ce3b1ea2dc0273`. `cupthread api sign-user-attrs` generates more vectors.

## Key Features Overview

1. **Structured Feedback Submission**: Gather bug reports and feedback with automatic platform metadata and image/log attachments.
2. **Feature Request Voting & Ideation**: Community voting board with real-time optimistic state updates.
3. **Roadmap & Kanban Visibility**: Keep users engaged with public status columns and release targets.
4. **In-App Changelog & Announcements**: Present "What's New" release notes and let users subscribe for updates.
5. **User Attributes Sync**: Sync user payment status, plan name, MRR, and currency via `client.updateUserAttributes(...)`. The underlying `PUT /api/v1/public/apps/{appKey}/user` endpoint is rate limited per client IP (60 requests/minute, HTTP `429`) — syncs of many users behind one shared IP must retry with exponential backoff.

## Request Correlation IDs (X-Request-Id)

Every CupThread API response carries an `X-Request-Id` header (OPS-01): your ID when the request supplied a format-valid one (`^[A-Za-z0-9._-]{8,64}$`, e.g. a UUID), otherwise a server-generated UUID. Quote it verbatim in bug reports and support requests — it lets CupThread locate the exact request in server logs. When driving the API with a raw `fetch` call instead of the SDK, send your own `X-Request-Id` per request; values outside that charset/length budget are silently ignored and replaced. CORS exposes the header, so browser-based integrations can read it too.

## Feedback Image Restrictions (415 Unsupported Media Type)

The feedback image upload endpoint accepts only **PNG, JPEG, WebP, and GIF**. When integrating the attachment picker:

- **Drop SVG from image pickers / file-type allowlists.** `image/svg+xml` is rejected with `415` — declared via MIME type, or via a `.svg` filename when no content type is sent. SVG executes script in browsers and is never stored from end-user uploads.
- **The declared MIME type must match the file content.** The server sniffs magic bytes; mismatched or unrecognized files (e.g. HTML bytes named `.png`) fail with `415 {"error": "File content does not match declared image type (...)"}`.
- **Map HTTP `415` to a user-facing "unsupported image type" message** and let the user pick a different file. It is a deterministic client error — never retry automatically.
- **Image uploads are private attachments (PRIV-02).** `POST /api/v1/uploads/images` answers `200` `{kind: "image", uploadId, status: "uploaded", stored, filename, mimeType, size, sha256}` — no `url`, `key`, or `variants`. Do not fetch the file from a public CDN URL or `GET /api/v1/files/:key` (`403 private_attachment_forbidden`). After `POST /api/v1/feedback` finalizes the upload, an authorized caller downloads it from `/api/v1/feedback/attachments/:id/download`.

Console-configured app icons (developer-facing) are unaffected and may still use screened SVG.
## Optional Image Protection (`resource_protection` 503)

The deployment can temporarily protect optional managed images (app icons, avatars, console image assets under `GET /api/v1/files/…`) when storage is under usage protection:

- **Poll the availability signal**: `GET /api/v1/public/resource-protection` answers `200 {"optionalImagesDisabled": boolean}` with `Cache-Control: no-store`. Poll about every 30 s while optional images are visible; do not poll faster (the server caches the state for 30 s). On a `429`, back off polling and keep showing placeholders — an unknown state is treated exactly like `true` — until a valid response arrives.
- **Render a local accessible placeholder** for optional managed images while `optionalImagesDisabled` is `true` — do not request the image at all. Essential, non-image content is unaffected. An unreachable or invalid signal answer fails closed: keep showing placeholders until a valid `false` arrives, then restore normal loading.
- **Handle the degraded image response**: an optional managed image can answer `503 {"error": …, "code": "resource_protection"}` with `Cache-Control: no-store` and `Retry-After`. That is temporary unavailability, **not** a missing or deleted resource: keep the asset URL, honor `Retry-After` before re-requesting, and never cache the 503 body.
- The signal is informational and does not guarantee a spending cap.

## Self-Service Data Erasure (PRIV-01)

`POST /api/v1/me/erase` lets end users erase their own profile for one app (PRIV-01). Call it with a `{"appKey": "…"}` JSON body and the user's `X-User-Token: <uuid>` header (a Clerk session also works for signed-in users; developer `cpt_` tokens are not an identity here):

- **Effect**: the anonymous token is rotated immediately (the old token stops working; replays return `404`), stored PII (display name, email, IP, user agent) is cleared, and the user's feature requests, votes, and comments survive **without personal attribution** — aggregate counts are preserved.
- `200 {"erased": true, "endUserId": "…"}` on success — discard the stored `X-User-Token` locally and mint a fresh one for any further activity.
- `400` `{"error": "appKey is required"}` without `appKey`; `401` without any identity; `404 {"erased": false, "error": "…"}` when the app is unknown, no profile matches, or the profile was already erased; `429` when rate limited (first a per-IP budget of 10 requests/60 s answering `Too many submissions…`, then a per-token budget answering `Too many erasure requests for this token…`).
- Erasure is immediate and **irreversible** — confirm with the user in UI (e.g. a settings/"delete my data" action) before calling. Never retry `404`; retry `429` with exponential backoff.

## Feedback Metadata Redaction (PRIV-01)

The `metadata` map attached to feedback submissions is **sanitized server-side before storage** — oversized or credential-looking payloads are shrunk, **never rejected**, so existing integrations keep working unchanged. Pre-sanitizing client-side with the same rules is encouraged so users get local feedback:

- Keys must match `[A-Za-z0-9_.:-]{1,64}` (max **24** keys); non-conforming or surplus keys are silently dropped.
- Values under credential-looking keys — `token`, `secret`, `password`, `apiKey`, `authorization`, `cookie`, `session`, … (camelCase-aware, so `github_token`, `api-key`, and `sessionCookie` all hit) — are replaced with the literal `"[redacted]"`.
- Strings are truncated to 512 chars (suffixed `…[truncated]`), nesting is capped at depth 4 (deeper objects/arrays become `null`), and the serialized object is capped at **8 KB** (whole keys dropped in sorted order until it fits — never sliced mid-value).

## Feedback Attachment Upload Flow (Upload Sessions)

Attachment uploads go through **pre-allocated upload sessions** — feedback submissions referencing raw attachment URLs or storage keys are rejected (`400` `direct_attachment_forbidden`). For custom integrations outside the SDK composer, drive the three-step lifecycle directly:

1. **Create a session first**: `POST /api/v1/uploads/sessions` with `{ "appKey": "…", "files": [{ "clientFileId": "…", "filename": "…", "mimeType": "…", "size": 123 }] }` (1–8 files). Anonymous users must send the **same `X-User-Token`** they will use for feedback submit — the session is identity-bound (SEC-28). The `201` response provides `sessionToken` (`cpt_up_…`, ~1-hour TTL), `expiresAt`, and `uploads[]` slots with `uploadId` (`upl_…`), `uploadUrl`, and `maxBytes`. The envelope also nests the same session and slots as `session` and `files` (per-file `maxSizeBytes`) — both shapes are always served together (SaaS #1474).
2. **Upload each reserved slot**: `PUT /api/v1/uploads/{uploadId}` with `Authorization: Bearer <sessionToken>` and the raw file bytes (`Content-Type` set to the file's real MIME type; `multipart/form-data` with a `file` field also works). Slots are single-shot (`409` `already_uploaded`) and only **one item of a session may be in flight** (SaaS #1513): concurrent sibling uploads are answered `409 upload_slot_busy` without the body being read — retry the losers after the in-flight request settles; sequential uploads are unchanged. Over-cap bodies fail with `413` `file_too_large`, and failed content inspection fails with `415` — deterministic, never retry; an SVG (`.svg` or `image/svg+xml`) over 10,000,000 bytes is refused `415` `svg_too_large` before any server-side decoding, regardless of the slot's declared `maxBytes`.
3. **Submit feedback with the ids**: pass the finalized `uploadId`s (max 8) in the `uploadIds` array of `POST /api/v1/feedback`. A scan-rejected attachment fails the whole submission with `422` `scan_rejected` — remove or replace that file and resubmit; the passing uploads stay reusable. Two concurrent submits of the same `uploadId` no longer race into a `500`: the loser gets `409` `already_finalized` and creates nothing — do not resubmit that id.

Use the per-file `maxBytes` from the session response to pre-validate file sizes client-side, and reuse one session for all files of a single composer submission.

## Feature-Request List Pagination (Cursor Keyset)

The public feature-request feed — `GET /api/v1/feature-requests` — is keyset-cursor-paginated (DATA-01). Every response carries `requests`, `total`, `hasMore`, and `nextCursor`; walk large boards by echoing `nextCursor` back as the `cursor` query parameter until it returns `null`:

- **Prefer `cursor` over incrementing `offset`** — offset pages scan and discard rows server-side, while the cursor jumps straight to the next key. A request that sends `cursor` ignores `offset`.
- **`offset` above 10000 is clamped to 10000** and still returns `200`. Deep pages belong on the cursor. Plain listings (no `q`) are rate limited per client IP at 60 requests/minute (generic `429` JSON).
- **Treat the cursor as opaque** — never parse, construct, or persist one beyond forwarding it back; malformed cursors fail with `400 {"error": "Invalid cursor"}`.
- **`hasMore` is exact** (the server fetches one extra row) and `total` stays constant across pages; `limit` is clamped to 1–200 (default 50), and `q`/`versionId` filters compose with the cursor.
- **The built-in roadmap/feedback screens need no changes** — the fields are additive; clients that only read `requests` keep working.
- **Public `FeatureRequest` payloads omit tenant-internal keys (SaaS #1320 / PR #1323):** `GET /api/v1/feature-requests` and `GET /api/v1/feature-requests/{id}` serve only the documented public `FeatureRequest` schema (including `importedVotes`, `voteCount`, `hasVoted`, `isOwnRequest`, and the column/version fields). Ten undocumented tenant-internal keys (`importSource`, `importRef`, `githubIssueId`, `githubIssueNumber`, `githubIssueUrl`, `githubDiscussionId`, `githubDiscussionNumber`, `githubDiscussionUrl`, `githubLastSyncedAt`, `githubSyncStatus`) are never served on public surfaces — drop them from any custom or strict SDK model that required them.

## Feature Request Vote Rate Limits (429 Too Many Requests)

The public vote endpoints — `POST` / `DELETE /api/v1/feature-requests/{id}/vote` — are rate limited **per client IP** to **20 requests per minute**. Throttled calls fail with `429 {"error": "Too many votes. Please try again shortly."}` (a vote-specific body, distinct from the generic `Too many requests…` text). When building custom voting UI on top of the client:

- **Optional `shipNotifyEmail`** (an email string, max 254) on `POST` enrolls that address in double-opt-in ship notifications ("email me when this ships"). Omitting it leaves the `{voted, voteCount}` response unchanged. On a sign-in-required board, an address that is not one of the session's verified emails still records the vote and adds `warning.code` `email_not_verified` with `Ship notifications on this board are bound to your signed-in email address`; no confirmation email is sent. Boards that allow anonymous voting accept any address.
- **When the board enforces Turnstile human verification, an anonymous vote that opts in via `shipNotifyEmail` should carry a verified `turnstileToken` (string, 10–2048 chars)** — a missing or failed token still answers `200 {voted: true, voteCount}` but the response now carries `warning.code` `ship_notify_verification_failed` (`Human verification failed, so the ship-notification opt-in was not recorded. Complete the verification and try again.`, SaaS #1472): no consent row is written and no confirmation email is sent, so surface the refusal and let the end user complete verification and retry — a `200` **without** a `warning` means the opt-in was recorded — and that suppression only applies while the vote itself passes: when the board sets `requireAnonymousVoteTurnstile` to `true`, a missing or failed token rejects the whole vote with the `403`s above instead of suppressing anything.
- **When the board's public config sets `requireAnonymousVoteTurnstile` to `true`, an anonymous vote must carry a verified `turnstileToken` (string, 10–2048 chars) minted for action `vote` with cdata bound to the board's `appKey`, or it is rejected outright** — a missing token answers `403 {"error": "Human verification (Turnstile) is required", "code": "turnstile_required"}` and a token that fails verification answers `403 {"error": "Human verification failed. Please try again.", "code": "turnstile_verification_failed"}`; the vote is not recorded. When that vote also opts in via `shipNotifyEmail`, a token minted with **either** the `vote` or the `ship-notify` widget action satisfies both guards in one verification (SEC-90; cdata must still be the board's `appKey`, and a token minted for any other intake kind is still rejected). Signed-in voters are exempt; read the flag off `PublicAppConfig` before rendering the ballot and surface the host app's Turnstile challenge up front when it is `true`.
- **Mint vote tokens with the hosted challenge page when `PublicAppConfig` publishes `turnstile.siteKey`** — the field is present only when the deployment ships a site key and **absent** (not `null`) otherwise, meaning WebView challenges are unavailable and the host must supply its own token. With a site key, load `https://app.cupthread.com/turnstile/verify?siteKey=...&action=vote&cdata=<appKey>` in a `react-native-webview`: the page posts the outcome to `window.ReactNativeWebView.postMessage(JSON string)` as `{status: "success", token}` (single-use, ~300 s validity — mint a fresh one per gated call), `{status: "error", code}` (raw widget code; `110200` = domain not allowlisted), or `{status: "expired"}` (SaaS #1086).
- **On boards with anonymous roadmap view disabled, anonymous vote `POST`/`DELETE` answer `401 authentication_required` (even when anonymous voting is enabled)** — the PRIV-12 gate runs before the feature-request lookup, so it is not a "not found" signal; surface the host app's sign-in flow instead of retrying.
- **Treat `429` as a recoverable, user-facing condition** — surface a friendly "you're voting too fast, try again in a minute" message rather than a generic error.
- **Never auto-retry `429` in a tight loop** — if you retry at all, back off for the remainder of the 60-second rate-limit window.
- **The built-in roadmap/voting screens need no changes** — normal usage (voting on a handful of feature requests) stays well under the limit.

## Public Board Read Limits and Shared Cache

These four public GETs share one per-IP budget of **60 requests per minute** and answer `429 {"error": "Too many requests. Please try again shortly."}` when it is spent:

- `GET /api/v1/feature-requests/{id}/comments`
- `GET /api/v1/public/apps/{appKey}/changelog`
- `GET /api/v1/public/columns/{appKey}`
- `GET /api/v1/public/versions/{appKey}`

A board or changelog screen that loads once stays under that budget. A poller, or a widget that refetches on a tight timer from one shared IP, will not.

- **Retry `429` after a short backoff.** The window is one minute. Treat it as transient. An SDK that already surfaces non-2xx needs no new status mapping.
- **Anonymous `200`s can be up to 30 seconds stale.** The server may serve them from a shared cache, and a cache hit carries `Cache-Control: public, max-age=30`. A comment just posted, a column just edited, a version just released, or a changelog just published can take that long to appear on an anonymous read. Polling faster spends the same 60/minute budget and does not expire the cache.
- **The changelog feed splits by session.** Only anonymous responses are cached. A Clerk session gets a fresh body, and linked feature-request titles stay visible only to callers who can see the roadmap. Columns, versions, and comment threads are the same for every caller, so those `200`s are shared.
- **Public changelog entries follow the corrected `ChangelogEntry` schema (SaaS #1226 / PR #1273):** each entry carries exactly `{id, title, body, versionLabel, publishedAt, linkedRequests}` — no `appId` (a workspace-internal identifier the public feed never serves), a nullable free-form `versionLabel` (never `versionNumber`), and an always-present `linkedRequests` array of `{id, title}` (empty for callers who cannot see the roadmap). Drop `appId`/`versionNumber` from any custom or strict changelog model and require all six keys.
- **A sign-in-required board still returns `401`** while an older `200` sits in the cache. The built-in roadmap and changelog screens need no code change for this.

## Public Profile Rate Limits & Unknown-User 404 (SEC-34)

The public profile page / hovercard reads `GET /api/v1/users/{userId}/profile`, which is rate limited **per client IP** to **60 requests per minute** — one bucket shared with the `PUT /api/v1/public/apps/{appKey}/user` attribute sync. Throttled calls fail with the generic `429 {"error": "Too many requests. Please try again shortly."}`. An unknown app-scoped `u_*` id (or a `u_*` id sent without `appKey`) returns `404 {"error": "User profile not found"}` instead of a placeholder:

- **Cache profile lookups client-side** and reuse them across renders. A card list resolving many users behind one shared IP (office NAT, CI farm) can exhaust the 60/minute budget — which also throttles attribute syncs from the same IP.
- **Handle `429` with exponential backoff** and render a friendly "try again shortly" state; never retry in a tight loop.
- **Treat `404` on a `u_*` id as "no public profile for this id"** and fall back to the placeholder UI — the server no longer scans for unmatched ids, so retrying cannot change the answer. Raw `user_*` ids from old `/u/` links now always answer that placeholder — even for opted-in users — since SaaS #1322 the endpoint resolves app-scoped `u_*` ids only: switch legacy `/u/` flows to the `u_*` id carried by board and comment payloads.
- **Decode the served `PublicUserProfileResponse` envelope (SaaS #1190):** the `200` body is always `{profile, publicApps, recentComments}` — all three keys required (`recentComments` is always emitted, `[]` when hidden or empty; never `apps` or top-level `hideComments`). `profile` (`UserProfile`) has `{clerkUserId, displayName, avatarUrl, bio, websiteUrl, createdAt}` (no `hideComments` or `updatedAt`); each `publicApps` item (`PublicUserProfileApp`, not `PublicAppSummary`) has `{id, workspaceSlug, workspaceName, appSlug, name, description, iconUrl}`; each `recentComments` item has `{id, body, createdAt, featureRequestId, featureRequestTitle, workspaceSlug, appSlug, appName}` (no `appId`). Strict decoders (`Codable`, `kotlinx.serialization`) must read `publicApps` and must not require the removed phantom keys.

## Request Body Limits & End-User Description Images (SEC-36 / PRIV-11)

Two server-side behaviors every integration should know:

- **Public JSON budget is 256 KB (SEC-36).** Public intake routes (feature requests, votes, comments, user-attribute upserts, feedback) parse the body through a bounded reader **before** rate limiting and validation; anything over the budget fails with `413 {"error": "Payload exceeds size limit", "code": "payload_too_large"}` without consuming a rate-limit slot. Keep request bodies — especially free-text description fields — well under 256 KB, truncating oversized input client-side instead of discovering the limit via `413`.
- **Image embeds in end-user feature-request descriptions do not render (PRIV-11).** Public boards strip image embeds (`![alt](url)`, reference images, raw `<img>`) from end-user-submitted descriptions at ingest and render descriptions with images disabled — anti tracking-pixel/phishing hardening. Links still render (tagged `rel="nofollow ugc noopener noreferrer"`); submitting an image embed is not an error, it just will not display. Developer-authored content (changelog entries, console notifications) keeps full Markdown rendering.

For complete method signatures, customization options, and architecture details, consult the [GitHub Repository](https://github.com/CupThread/CupThreadReactNativeSDK).
