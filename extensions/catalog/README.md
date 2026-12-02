# Reviewed remote plugin market

Each account Host reads the public [plugin repository](https://github.com/xyc999-ai/go-bot-plugins)'s `catalog.json`. Business packages, original Skills, icons and tutorial videos are released there, independently from Host/Controller images. Clients choose a reviewed plugin ID; they cannot submit arbitrary package addresses.

Each package owns its `plugin.json` display metadata. The release workflow prepares original upstream Skills, runs `npm pack`, publishes complete versioned GitHub Release assets, and only then appends the generated metadata to the catalog. Keep historical entries: an installed selection resolves its exact package and version, while the market shows the newest reviewed version as an explicit update.

Each Host owns the complete plugin market and management flow: directory validation, presentation metadata, installed/enabled state, installation progress, package download, dependency installation, restoration and authorization. Controller only routes requests to the account's Host; it never fetches, caches, combines or synchronizes the public directory.

On startup the Host fetches `catalog.json` immediately, then revalidates it every five minutes with ETag, independently of client traffic. The directory exists only in that Host's memory. Each account Host fetches separately; there is no shared Controller cache, Redis copy or account settings copy. A slow background fetch never blocks reads of the previous valid snapshot. Failed fetches retain that snapshot; a first fetch failure is reported as `plugin_catalog_unavailable`, not an empty market, and the timer retries on its next tick.

The refresh button reloads the Host's cached directory and current account/runtime state. Neither refresh requests (including legacy `?refresh=true`), ordinary reads, icons, install/update requests nor account opening force an extra directory fetch. "Latest" means the newest reviewed release in the Host's current snapshot; a newly published release becomes visible after a successful scheduled fetch and a subsequent client reload.

Startup restoration waits for the first valid directory. A catalog outage does not prevent ordinary chat from starting. Directory updates do not trigger plugin upgrades, prerequisite checks, reinstallation or authorization. Existing lifecycle rules still govern explicit operations and the one startup recovery attempt.

The deployment-only `controller --plugin-catalog URL` flag passes the upstream address to Hosts through `GO_BOT_PLUGIN_CATALOG_URL`; the Controller does not read that address. Recreate an existing Host to change its configured URL. Controller and Host should be upgraded together when changing resource routing from a Controller-owned directory to account Hosts.

Clients retain their last rendered view in component memory, without an independent directory TTL or disk copy. Opening the mobile market, returning the app to the foreground and plugin-state events reload the Host view. A running Host is required to browse the market and load its resources.

## Historical releases

`catalog.json` is a release index, not just a list of current plugin IDs. Multiple entries for one `pluginId` are expected when their versions differ. Every `(pluginId, version)` must be unique, and published entries are immutable. The market uses semantic version ordering to display one newest release per plugin; installed selections still resolve their exact historical version.

Old tarballs and separately published icons/tutorials remain GitHub Release assets at each version's `source.spec` and `assetBase`. The catalog stores only references to those files. Removing historical entries can break old-version resource URLs or restoration, so publication appends new versions rather than replacing old records.

Icons and tutorials are served through `/assets/plugins/{id}/{file}?v={version}&userId={account}`, with HEAD, Range and cache headers. Controller validates account routing and forwards these requests, including byte ranges and conditional headers, to the authenticated Host. The Host permits only assets declared in the selected release, and fetches their bytes from the published release. The account query is a routing identifier, not a Host token. An explicit conflicting account header is rejected. Resources are available before plugin installation, while the Host is running.

Reviewed exact npm versions, pinned Git sources and HTTPS tarballs remain supported. The public repository uses versioned tarballs, so users do not need GitHub npm registry credentials. Local HTTP tarballs are accepted only on loopback or `host.docker.internal` for development tests. The catalog's private `builds` policy approves native pnpm lifecycle scripts; the browser never grants these permissions.

业务包在独立仓库维护和发布，主镜像只保留 Go 核心、Cordis 和 SDK。新增插件或版本后刷新市场即可发现，不需要重构主镜像。用户仍通过现有市场安装、启停、更新和授权；默认安装的 agent-browser、OfficeCLI 也遵循同一网络安装流程。
