# Space platform v1

`space` accepts operation plus fields. The tool result contains JSON. Tool output uses the common Harness policy: 12,500 estimated inline tokens, then retained full output plus an omitted preview; 1 MiB hard result protection. No private 24 KiB cap. Large results retain the complete tool response as UTF-8 .txt content and show a marked head/tail preview with its path.

- list: all spaces, including drafts/hidden/archived ones.
- create: title, optional type; binds the creating session (the creating Standard Agent session), returns id and a draft interface. Choose a business type: dashboard, travel, shopping, reading, work, finance, health, game or other (the default). Clients map these types to their navigation icons; do not pass icon-library names. Titles keep their original language.
- inspect: id; returns space metadata, active release (source/css), data and availability flags. Use export_source if you need the source in a workspace file.
- export_source: id, sourcePath; writes the TSX and its relative media/CSS dependencies into the session workspace without overwriting different existing files. Create the target directory first. Use read/edit tools on that file when inspect would exceed the result limit.
- publish: id, sourcePath (session-workspace TSX), optional css. Bundles the source with the fixed React runtime and switches the active release atomically. Relative media imports and local CSS are collected into persistent Space assets. Arbitrary packages, local executable modules and direct runtime fetch remain unavailable.
- rollback: id, targetRevision (older release); creates a new release with the older source and bundle.
- update: id, optional title/type/pinned/hidden/archived. Saves the supplied settings directly. Renaming alone preserves the type; use other when no type fits.
- read_data: id; returns {value,updatedAt}. Small results are inline with no file. Large responses use the common output retention mechanism: the retained .txt contains the complete JSON response, including its value wrapper. Optional dataPath explicitly exports the raw business JSON to a new workspace file and returns a small receipt.
- write_data: id and value (JSON object, at most 2 MiB), or dataPath pointing to a workspace JSON file. Replaces the whole object atomically; returns a save receipt.

Spaces assume one active user client. Business data is one flexible JSON object, without field schemas or collections/records APIs. Saving requires no revision/version fields or conflict recovery. Later saves replace the entire object; omitted fields are removed, and {} clears it. Release numbers identify published interface history for rollback. Publishing never clears or rewrites data. Unknown IDs and archived data are unavailable; do not interpret errors as an empty database.

Source:

```tsx
import React from 'react'
import {space} from '@go-bot/spaces'
export default function App() { /* React component */ }
```

`await space.data.read()` returns {value,updatedAt}; `await space.data.write(value)` returns the committed snapshot. Catch errors, retain unsaved input and offer retry. JSON values only. No direct fetch, arbitrary actions, tokens, Node imports, eval, external scripts, navigation or native APIs. The SDK bridge is scoped to the selected space by the enclosing client, not by a page-supplied ID.

The Host supplies neutral base styles without fixed page padding or a maximum content width. Set one responsive gutter and an appropriate content width in the interface itself.

Published interfaces render in a sandbox iframe on Web/desktop and an isolated WebView on mobile. Use CSS breakpoints/fluid widths, touch-friendly controls, input labels and safe-area padding. Avoid desktop-only hover interactions. Data can change in another client: refresh on focus and offer an explicit reload or reasonable polling while visible.

Limits: TSX source 2 MiB, CSS 512 KiB, data 2 MiB, bounded Bridge messages and 20-second requests. The Host persists SQLite in the account volume, so ECI ephemeral storage is only durable for that instance. A stopped Host cannot serve or refresh spaces.

# Platform v2: complete workflows

All business data uses read_data/write_data and space.data.read()/write(). Put arrays, objects and other values inside your JSON however the task needs. Do not define a backend field schema or use collections/records. Read existing data before changing its shape; publish/rollback never changes it automatically. Preserve unsaved drafts during refresh and serialize saves. A failed load is not an empty document.

- prepare: same arguments as publish, but persists a candidate and build diagnostics. builds lists candidates. publish_build/cancel_build take buildId. A ready build is read-only in Preview; publish activates the selected candidate without a base-version check.
- preview: takes id and optional buildId for a ready candidate; otherwise opens the published release. Returns a Host-local URL for the actual compiled interface with live read-only data. It cannot save records, invoke actions or approve action runs. Use the installed browser Skill when useful. With agent-browser, take a fresh snapshot and use its element references inside the iframe; direct frame-selector switching may fail for srcdoc in some versions. The suggested phone viewport is a design aid, not a publishing requirement.

The Agent preview stays read-only after publication. Check layout and local controls there; verify stored data through space tools and disclose any untested UI writes. Do not build a writable mock page or a duplicate Space to bypass this boundary, and do not report such a mock as an actual-client test. Use an authorized real client for write-flow testing when one is available. Finish after the checks relevant to the request; a visual edit does not require proving every SDK operation.

- define_action: {id,action:{name,title,prompt,fields,background}}. This is an Agent instruction with a fixed purpose, not executable JS. fields describes action arguments (string, number, boolean, object, array, with optional required/default). It does not constrain stored business JSON. Inputs are data, not prompt fragments. Set background true only for explicitly requested unattended work.
- invoke_action: {id,name,requestKey,value:{...args}} creates a pending confirmation. Do not simulate user confirmation via another API. The client provides approval UI and existing connector permissions still apply.
- action_runs lists action execution status/chat/result (use runId for one run). Actions and background refresh run in the Space's originating conversation and wait while it is busy. That conversation uses its current model and permissions; no separate Agent or per-action chat is created. complete_action_run: {id,runId,value:{...verified result}} is restricted to the action run's assigned execution session and stages the result. Success is published only after a completed turn. On failure, do not stage success; explain the error in that conversation.
- set_refresh: {id,refresh:{action,everySeconds,paused}} for a declared background action without required arguments; minimum 60 seconds. run_refresh takes requestKey. refresh returns configuration; action_runs contains its execution outcomes. Pausing stops future triggers; explicit Refresh now remains available.
- backup/backups, restore {id,backupId}: restore preserves a recovery backup, pauses refresh and cancels pending confirmations. Do not restore during running/queued actions. Backups cover current UI and business data; connector permissions, action runs and schedules are not replayed.
- set_visibility: {id,visibility:{zone:"Asia/Shanghai",weekdays:[1,2,3,4,5],startHour:9,endHour:18}}. Sunday is 0. Visibility changes navigation only.

SDK v2:
Action execution records are ActionRuns, separate from general managed Jobs. HTTP uses /v1/spaces/{id}/action-runs; SDK uses space.actionRuns.get(runId); state.read exposes latestActionRun.
- space.newId() returns a portable UUID; use it instead of crypto.randomUUID, which is unavailable in some HTTP/WebView origins.
- space.actions.invoke(name,args,requestKey?) → action run; no side effect runs until approved in the trusted client.
- space.actionRuns.get(runId)
- space.subscribe(listener,intervalMs?) → unsubscribe. It polls local state (no model inference). Keep unsaved editor state separate from refreshed records.

Refresh reads the current JSON, updates source-owned values while preserving user notes, then writes the complete object. Use a stable external idempotency key derived from the entity, and verify an external result before complete_action_run. Interrupted external work is not automatically replayed; check its service state before explicit retry.

Preview, cancellation, execution status and backup controls live in Manage space on all clients. Public sharing, arbitrary server code and event subscriptions remain unavailable.

SQLite compresses business JSON and backup snapshots internally using gzip. SDK/HTTP/tools always exchange normal decompressed JSON. The 2 MiB limit applies before compression. This development change has no old-format migration/compatibility path.

An omitted preview is not complete editable data. For a retained read_data response, business JSON is in the value field: extract that object into a workspace JSON file before write_data with dataPath. Alternatively request read_data with dataPath to export the raw business JSON directly. Read/search or process the full JSON with workspace tools while preserving unrelated values. Merely editing a file does not update the Space; only write_data commits it. Files are snapshots from that read, not live storage.

# Files, images and videos

For static resources, keep files next to App.tsx and use relative imports. CSS url references work too. prepare/publish automatically collect these files into persistent Space storage, retaining their mapping with the build/release. Unchanged resources are reused. Avoid absolute container paths, bare relative src strings and fixed localhost URLs.

```tsx
import React from 'react'
import cover from './assets/cover.jpg'
import clip from './assets/clip.mp4'
export default function App() {
  return <main><img src={cover} alt="Cover" /><video src={clip} controls playsInline /></main>
}
```

For editable resources, business JSON stores objects such as {assetId:"..."}. Fields and arrays remain your choice. Static imports and editable resources share the same asset store.

- import_asset: id, sourcePath; imports a workspace file and returns id, name, mime, bytes and processing state. Store {assetId: result.id} in business JSON. For conversation attachments, materialize their existing file/offload reference in the project first; users do not upload them again.
- assets: id, optional offset; returns paged metadata, actual stored bytes, nextOffset and size limits without file bytes.
- export_asset: id, assetId, sourcePath; copies the original to a new workspace file for reading or processing.
- export_source also restores static dependencies for later sessions to edit/publish normally.

```tsx
import {space, SpaceImage, SpaceVideo, SpaceFile} from '@go-bot/spaces'
// Inside a user click. Cancelling returns null.
const reference = await space.assets.pick({kind:'image'}) // image | video | file
if (reference) {
  const next = {...draft, cover:reference}
  setDraft(next) // retain the draft if saving fails
  await space.data.write(next)
}
// In the interface:
<SpaceImage asset={data.cover} alt="Cover" />
<SpaceVideo asset={memory.video} />
<SpaceFile asset={document.file} />
```

The SDK owns platform file selection and upload. The generated page owns buttons, business meaning and the JSON save. Preserve returned references and drafts after errors; retrying JSON saving must not upload the file again. Normal uploads/playback use no Agent call. Analysis/generation can use an explicitly declared Agent action.

space.assets.url(reference, variant='original') synchronously resolves an ID, {assetId}, or imported resource into the current client's URL. Variants: original, thumbnail, playback. space.assets.get(reference) reads metadata; retry(reference) retries processing without reupload; open(reference) opens the viewer; download(reference) downloads/shares the original. All these methods live on space.assets. Optional SpaceImage, SpaceVideo and SpaceFile exports provide convenience behavior; native media tags work too.

Images default to 50 MiB and other files to 200 MiB, separately from 2 MiB JSON. Host capabilities are authoritative. Chat attachments retain their current limits. Upload promises allow selection/progress for up to 15 minutes; ordinary requests retain their timeout.

Read-only previews display thumbnails/posters, cannot upload/save/download and do not load video bodies or autoplay. Processing is separate from building the page. Failed processing retains the original for retry/download. Removing JSON references does not physically delete resources needed by old interfaces or backups.

可携带备份使用 ZIP，包含界面、JSON 和资源原件。需要恢复到新的空 Space 时，先 `create`，再调用 `space({operation:"import_backup", id, sourcePath:"backup.zip"})`。不要把 ZIP 当成普通 JSON 备份解析。
