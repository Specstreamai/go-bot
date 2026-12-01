# Reviewed remote plugin market

The Controller reads the public [plugin repository](https://github.com/xyc999-ai/go-bot-plugins)'s `catalog.json`. Business packages, original Skills, icons and tutorial videos are released there, independently from Host/Controller images. Clients choose a reviewed plugin ID; they cannot submit arbitrary package addresses.

Each package owns its `plugin.json` display metadata. The release workflow prepares original upstream Skills, runs `npm pack`, publishes complete versioned GitHub Release assets, and only then appends the generated metadata to the catalog. Keep historical entries: an installed selection resolves its exact package and version, while the market shows the newest reviewed version as an explicit update.

The Controller is the only process that fetches `catalog.json`. It caches public metadata in memory for five minutes with ETag revalidation. Expiry is checked on the next request; there is no background refresh timer. The deployment-only `controller --plugin-catalog URL` flag selects the upstream index.

Before forwarding a market request, the Controller delivers its reviewed snapshot to that account's authenticated Host control API. The Host retains this transient snapshot without a separate TTL or upstream URL, and combines it with account-owned installation/runtime state. Hosts still download the selected package archives and install third-party dependencies themselves. Catalog delivery does not write account settings, install plugins or change enabled preferences.

The market refresh button forces Controller revalidation, delivers the resulting directory to the Host, and replaces the client's displayed view. Explicit refresh and install/update requests fail clearly if current metadata cannot be fetched; they never report a stale snapshot as newly refreshed. Ordinary reads can use Controller's last valid snapshot during an upstream outage. Icons and tutorials resolve from the same Controller cache. Restarting a Host waits for Controller catalog delivery before restoring plugins; a catalog outage does not prevent ordinary account chat from starting. Upgrade Controller and Host together for this control protocol.

Clients retain the last rendered view in component memory, without a catalog TTL or disk copy. Opening the mobile market, returning the app to the foreground, and plugin-state events request a view again; clicking refresh explicitly bypasses the Controller metadata TTL. There is no release notification/push from GitHub. No public catalog is stored in Redis or an account state file.

## Historical releases

`catalog.json` is a release index, not just a list of current plugin IDs. Multiple entries for one `pluginId` are expected when their versions differ. Every `(pluginId, version)` must be unique, and published entries are immutable. The market uses semantic version ordering to display one newest release per plugin; installed selections still resolve their exact historical version.

Old tarballs and separately published icons/tutorials remain GitHub Release assets at each version's `source.spec` and `assetBase`. The catalog stores only references to those files. Removing historical entries can break old-version resource URLs or restoration, so publication appends new versions rather than replacing old records.

Icons and tutorials are served through `/assets/plugins/{id}/{file}?v={version}`, with HEAD, Range and cache headers. Assets must be declared in the selected release. They are available before plugin installation.

Reviewed exact npm versions, pinned Git sources and HTTPS tarballs remain supported. The public repository uses versioned tarballs, so users do not need GitHub npm registry credentials. Local HTTP tarballs are accepted only on loopback or `host.docker.internal` for development tests. The catalog's private `builds` policy approves native pnpm lifecycle scripts; the browser never grants these permissions.

业务包在独立仓库维护和发布，主镜像只保留 Go 核心、Cordis 和 SDK。新增插件或版本后刷新市场即可发现，不需要重构主镜像。用户仍通过现有市场安装、启停、更新和授权；默认安装的 agent-browser、OfficeCLI 也遵循同一网络安装流程。
