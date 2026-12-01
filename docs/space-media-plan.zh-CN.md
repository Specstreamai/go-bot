# Space 图片、视频与文件方案

状态：已实现并完成本地验收。2026-11-30。

## 1. 目标与边界

让 Agent 生成的同一份 React 页面能展示、添加和替换图片、视频、普通文件。图片查看、视频播放和文件上传直接由客户端与 Host 完成；只有分析内容、生成媒体、修改页面等需要推理的任务才进入 Standard Agent。

沿用现有账号、Controller 转发和 Host 归属，不增加一套媒体登录、权限角色或签名链接系统。Space 的业务数据继续是一个灵活 JSON 对象，整体读取、整体更新；不新增照片表、相册表等业务表。

媒体文件不能直接塞进业务 JSON、React 源码或会话日志。文件归 Space 持久保存，不依赖创建会话的工作目录是否还保留。

## 2. 实施前的能力与缺口

| 现有位置 | 当前能力 | 本次如何使用 |
| --- | --- | --- |
| `internal/spaces/store.go`、`compression.go` | SQLite 保存 Space、界面发布和 gzip JSON；JSON 原始大小上限 2 MiB | 保持现有数据方式，新增资源元数据 |
| `frontend/src/spaces/cache.ts` | 同一账号内复用页面和数据；历史 showspace 不重复刷新 | 媒体单独缓存，不把媒体内容放进 `/view` |
| `frontend/src/spaces/SpaceDocument.tsx`、`mobile/src/SpaceDocument.tsx` | iframe/WebView 与宿主消息 Bridge | 扩展媒体选择、上传、地址解析与查看 |
| `internal/httpapi/workspace_files.go` | 文件响应使用 `http.ServeContent`，已有视频 Range 支持 | 复用实现方式，新增 Space 自己的资源路由 |
| `internal/controller/http.go` | 原生媒体元素通过受限的 userId 查询参数路由到 Host | 扩展到媒体 GET/HEAD 路由，不改其他接口 |
| Web/Desktop ChatVideo、Mobile ChatVideo | 已有视频播放、暂停、全屏等表现 | 复用交互及播放协调；不把会话文件地址当 Space 永久地址 |
| Mobile Expo 文件、图片选择相关依赖 | 已具备相册、文件选择与本地文件能力 | 复用现有依赖，无需为 Space 再引入一套选择器 |
| `desktop/electron/gateway.cjs` | 下载响应已流式转发；上传请求仍调用 `arrayBuffer()` | 媒体上传改为流式转发；补全缓存及条件请求头 |

当前生成 HTML 的 CSP 只允许 data 图片，视频也没有对应的 Bridge，因此不能仅让 Agent 在 JSX 里写一个远程 `<img>` 或 `<video>` 就认为功能已接通。

## 3. 数据与文件分别怎么存

### 3.1 Host 持久目录

```text
.dsh/spaces/
  spaces.sqlite
  assets/
    <spaceId>/
      <assetId>/
        original           # 原始文件；名称、MIME 保存在 SQLite
        thumbnail          # 图片缩略图，或视频封面
        playback           # 需要转换格式时生成；能直接播放则不重复存一份
    .uploads/
      <temporaryId>.part
```

此目录位于账号 Host 的持久卷中。Controller、Redis、Agent 工作目录都不存媒体正本。Host 重建沿用该卷即可继续使用。媒体通常已经压缩，不再做 gzip 包装。

SQLite 只新增一张 `assets` 表：

| 字段 | 用途 |
| --- | --- |
| `id`、`space_id` | UUID 资源 ID 和所属 Space |
| `name`、`mime`、`bytes` | 原始文件名称、类型、大小 |
| `sha256` | 发布时识别同一 Space 内未变化的文件，避免只改布局就重复保存媒体 |
| `width`、`height`、`duration_ms` | 图片尺寸或视频信息；不适用时为空 |
| `status`、`error` | `processing` / `ready` / `failed` 及处理错误 |
| `has_thumbnail`、`has_playback` | 是否已有对应派生文件 |
| `created_at` | 创建时间 |

目录由 ID 推导，不把容器绝对路径写入业务 JSON；文件完成导入后不原地覆盖。替换图片或视频得到新 ID，因此缓存和旧界面引用不会混淆。不增加资源版本表、跨 Space 去重或媒体对象存储系统。

### 3.2 业务 JSON

以家庭看板为例：

```json
{
  "members": [
    { "id": "mum", "name": "妈妈", "avatar": { "assetId": "<image-id>" } }
  ],
  "memories": [
    {
      "id": "weekend",
      "title": "周末出游",
      "photos": [{ "assetId": "<photo-id>" }],
      "video": { "assetId": "<video-id>" },
      "note": "第一次一起露营"
    }
  ]
}
```

这些成员、相册和备注仍由生成页面自由组织，Host 不为它们设计表结构。JSON 只保存 `assetId` 和业务描述；可访问 URL、缩略图字节、上传进度不写进业务 JSON。

单 Space 的 JSON 上限继续为压缩前 2 MiB，媒体文件不计入该上限。文件存在本地磁盘，另按实际原件与派生文件的占用统计。

### 3.3 Agent 的创作路径、Space 资源和客户端地址

采用普通前端工程的相对资源导入方式，作为 Agent 创建和编辑界面时的默认路径。用户用自然语言描述目标，Agent 自行决定素材获取与页面设计，无需用户指定文件路径。

```text
<当前会话工作目录>/family-space/
  App.tsx
  assets/
    cover.jpg
    weekend.mp4
```

```tsx
import cover from './assets/cover.jpg';
import weekend from './assets/weekend.mp4';

export default function App() {
  return <main>
    <img src={cover} alt="家庭封面" />
    <video src={weekend} controls playsInline />
  </main>;
}
```

这里的路径有三个层次，职责分别明确：

| 层次 | 示例 | 谁使用 |
| --- | --- | --- |
| 创作时的相对文件路径 | `./assets/cover.jpg` | Agent、编译器和源码导出 |
| 持久资源身份 | `assetId` | Host、发布记录与业务 JSON |
| 本次打开的访问地址 | 当前 Controller 的 `/v1/spaces/.../assets/.../content` | 客户端中的 img/video 等媒体元素 |

`prepare/publish` 自动完成以下步骤：

1. 以 App.tsx 所在目录解析相对导入，收集实际引用的图片、视频和文件；CSS `url(...)` 相对其所属 CSS 文件解析。
2. 把文件交给同一个资源导入服务，存入 Space 资源目录，得到稳定资源 ID。未变化的同 Space 文件复用已有 ID，不扫描和复制整个工作目录。
3. 在现有 build/release 中保存一份轻量资源映射，例如 `{"./assets/cover.jpg":"<assetId>"}`；这是发布依赖信息，不是第二套文件存储，也不增加资源版本系统。
4. 编译产物将资源 import 转为 SDK 的地址解析调用或可解析的资源标记，不将创作路径或容器绝对路径当成浏览器地址。
5. 预览、正式发布、重新打开都读取该发布自身的映射，不能让新发布覆盖旧发布引用的文件。

原先 space 工具读取 sourcePath 后只传递源码字符串，编译入口的 ResolveDir 又指向依赖目录；本次已把入口文件目录及其工作目录上下文传入资源收集过程。编译器同时允许本地媒体、CSS 依赖，并分别处理 JS、CSS 与资源产物；不能继续假定所有发布都只有一个 JS 输出文件。最终依然只有一个 React App 入口，这些是它的静态依赖。

前端打开 Space 时，宿主向运行容器提供当前 Space ID、媒体服务基址及预览模式；SDK 由资源 ID 生成当前连接可访问的地址。例如编译器生成 `space.assets.url("<assetId>")`，运行时同步返回对应文件 URL。普通 img/video 用这个 URL 读取文件，不要求页面为每个文件再调用一次异步桥接接口。

发布 HTML 中保留逻辑资源引用，访问地址在每次装载时生成。因此同一个 Space 可以在本地 Web、远端 Controller、Desktop 网关和手机上打开，不需要改写业务 JSON，也不会把 Agent 看到的 localhost 地址带到手机上。图片与视频内容不随 `/view` 内嵌传送，而是由媒体请求按需获取。

对静态媒体，推荐相对 import 和 CSS 资源引用。对于构造出来的任意 JavaScript 路径字符串，不做猜测式文件扫描；运行时产生的媒体列表通过已有资源 ID 和 SDK 解析。源码里写本地绝对路径也不会自动变成客户端可访问文件。这个约定通过 space-builder 的简短平台说明、工具结果和标准构建错误表达即可，不新增业务 schema 或复杂校验系统。

### 3.4 换会话继续编辑

不能假设上次的 Agent 工作目录还在。`inspect` 给出当前源码、JSON 和资源依赖摘要；`export_source` 将源码及相对依赖文件一起还原到指定的工作子目录。Agent 编辑后仍按同样的相对导入方式准备、检查、发布。

只改文字和布局时保留原映射及资源 ID。替换图片时，Agent 可以直接修改本地素材文件并重新发布，发布器根据文件内容识别变化，生成新 ID；未更改的文件继续复用。旧发布及备份依赖的旧文件保留。这里使用既有 build/release，不给用户增加额外版本操作。

## 4. Host 接口

| 接口 | 请求或返回 | 用途 |
| --- | --- | --- |
| `POST /v1/spaces/{id}/assets` | multipart 一个文件，返回资源描述 | 客户端上传 |
| `GET /v1/spaces/{id}/assets` | 分页元数据及空间媒体占用 | 查看资源、复用已有文件；不包含二进制 |
| `GET /v1/spaces/{id}/assets/{assetId}` | 元数据和处理状态 | 获取尺寸、处理失败原因等 |
| `GET/HEAD /v1/spaces/{id}/assets/{assetId}/content?variant=original\|thumbnail\|playback` | 文件流 | 显示、播放、下载 |
| `POST /v1/spaces/{id}/assets/{assetId}/retry` | 返回处理状态 | 重试封面生成或转码，不重复上传原件 |

成功响应描述示例：

```json
{
  "id": "<asset-id>",
  "name": "weekend.mov",
  "mime": "video/quicktime",
  "bytes": 18520320,
  "status": "processing",
  "hasThumbnail": false,
  "hasPlayback": false
}
```

Host 返回资源身份和相对能力，宿主按当前连接生成可访问地址；不持久化指向某个 localhost、手机 IP 或容器端口的链接。

上传使用独立处理器，不经过现有 Space JSON 请求的 3 MiB 解码器。文件流先写临时目录，完成后移到最终目录并提交元数据，再返回已上传结果；失败时清理临时文件，不能返回一个指向半个文件的资源 ID。进程崩溃遗留的未登记文件由启动清理处理。

文件响应使用 `ServeContent`，支持 GET、HEAD、Range、ETag 和条件请求。Controller 与 Desktop 网关透传这些请求和响应信息，不把文件当 JSON 解析，也不先读完整个视频。Go 标准库已有对应支持：[ServeContent](https://pkg.go.dev/net/http#ServeContent)。

Desktop 网关目前过滤了部分缓存头：需要补充 `If-Range`、`If-None-Match`、`If-Modified-Since`、`ETag`、`Last-Modified`、`Cache-Control`。Content-Length 必须与实际返回的未变换媒体流一致，不能把压缩响应解码前的长度套到解码后的流上。

首版不设计分片上传与断点续传；上传失败重新传该文件，已经成功的文件不重复传。客户端取消或断开时，Host 停止接收并清理未完成文件。

文件 IO 不能复用当前只解析 JSON 的 `SpaceRequest<T>` 返回路径。各端在同一个连接上下文中增加小型媒体适配器，负责 FormData/本地文件上传、下载流和媒体 URL；原有 JSON 请求方法继续使用。Controller、Desktop 网关和客户端超时也需支持长上传，不能让它继承普通 JSON 请求的短超时，或在请求已发出后自动重放上传正文。

## 5. Agent、SDK 与客户端的分工

### 5.1 Agent 管页面与内容编排

继续使用 Standard Agent 与 `space` 工具，不恢复独立 Space Agent。增加以下操作：

- `import_asset`：从当前会话工作目录导入文件，复制到 Space 持久资源目录；返回元数据和 ID。适用于把媒体写入动态业务 JSON；源码静态导入由 prepare/publish 自动调用同一个导入服务，无需 Agent 逐个调用。
- `assets`：列出资源元数据，遵循通用工具结果省略机制。
- `export_asset`：按 ID 将原件复制到当前会话工作目录，供已有读图、文件处理、视频处理工具使用。

搜索、生成的媒体先由已有工具获得本地文件；来自会话附件的文件也先通过已有附件能力取得。文件作为静态界面素材时使用相对 import，让发布器收集；作为用户可修改的业务内容时使用 import_asset 并把 ID 写入 JSON。二者进入同一个资源存储，使用同一个内容接口和生命周期，不是两种保存媒体的方法。导入成功后清理工作目录不应影响 Space。

首版不增加任意 URL 的 Host 下载代理，也不把远程 URL 当永久资源；需要保存的联网素材先由 Agent 获取为文件再导入。普通文件可下载，不默认开放 PDF/Office 等嵌套页面阅读器。

### 5.2 页面用统一媒体 SDK

现有 `@go-bot/spaces` 已扩展：

```tsx
import { space, SpaceImage, SpaceVideo, SpaceFile } from '@go-bot/spaces';

// 用户点击后：选择文件并上传，返回 { assetId }；取消返回 null。
const photo = await space.assets.pick({ kind: 'image' });
if (photo) {
  const next = { ...currentData, cover: photo };
  await space.data.write(next);
}

<SpaceImage asset={data.cover} alt="家庭封面" />
<SpaceVideo asset={memory.video} />
<SpaceFile asset={document.file} />
```

组件负责资源解析、懒加载、缩略图、播放和失败状态，页面负责布局和业务字段。组件不是固定页面模板：Agent 仍可设计任意画廊、卡片或封面；必要时通过 `space.assets.url(assetId, variant)` 获取当前容器可用的地址，使用原生媒体标签。

编译器同时导出 `space` 和上述 React 组件。Web/Desktop 与 Mobile 使用同一份生成代码，平台差异由 SDK 和宿主适配。

补充同步方法 `space.assets.url(assetId, variant)`，由宿主装载时提供的运行配置计算地址；相对 import 的编译结果也使用这套解析，不要求 Agent 学习另一种协议。组件用于便利地处理懒加载、放大和反馈，原生媒体标签同样支持，不强制页面套固定组件布局。

### 5.3 选择和上传不是把视频塞进 Bridge

- Web/Desktop：SDK 立即通知宿主，宿主在用户手势仍有效时打开文件 input，在打开前不等待网络请求。File 留在宿主页面并通过 FormData 上传，不跨不透明 iframe 传递文件句柄，也不转成 Base64 JSON。
- Mobile：通过 Bridge 请求宿主相册或系统文件选择器；原生文件 URI 留在宿主，由宿主上传，不把文件字节注入 WebView。
- Bridge 回传小型资源描述和进度事件；文件本体通过 HTTP 上传和读取。大文件不经过现有 3 MiB WebView 消息通道。
- 现有 Bridge 通用超时是 20 秒，不能直接套到选择和上传。仅 `assets.pick` 使用可取消的长等待，例如 15 分钟；其他方法保留现有超时。宿主拥有上传进度和取消入口，页面卸载时取消未完成上传。
- 上传成功与业务 JSON 保存是两步。保存失败时保留返回的 assetId 和本地编辑内容，“重试保存”只重发 JSON，不重新上传文件。

Bridge 需要保留媒体错误的必要区别：用户取消、文件过大、格式不支持、上传失败、Host 空间不足、后续媒体处理失败。不能全部压成当前通用的 `request_failed`。这些是用于选择重试行为的小型错误码，不增加供应商或鉴权错误体系。

宿主只为当前页面提供资源解析与选择能力；现有只读会话预览不能调用上传、重试处理或写数据。沿用已有账号与 Host 路由，不增加额外登录步骤。

## 6. 两条完整流程

### 6.1 用户在页面中添加照片

```mermaid
sequenceDiagram
    participant U as 用户
    participant P as Space React 页面
    participant C as 客户端宿主
    participant H as Host
    U->>P: 点击添加照片
    P->>C: assets.pick(image)
    C->>U: 文件或相册选择器
    U->>C: 选择文件
    C->>H: multipart 文件流
    H->>H: 保存原件、登记资源、生成缩略图
    H-->>C: assetId、处理状态
    C-->>P: 资源引用
    P->>C: data.write(完整 JSON + 引用)
    C->>H: PUT data
    H-->>C: 保存后的 JSON
    C-->>P: 保存成功
    Note over C: 更新同一个 Space 缓存及会话预览
```

用户取消选择不产生错误提示；上传失败显示重试，不先写一个无效 ID；上传成功但保存失败则保留可重试的编辑状态。普通添加、查看、播放不调用模型，也不发起 Agent turn。

### 6.2 Agent 制作含视频的 Space

1. Standard Agent 使用现有工具获取或制作视频文件。
2. 作为静态内容时，Agent 将文件放在源码旁并使用相对 import，prepare 自动收集资源并生成预览；作为可修改业务内容时，import_asset 返回 ID，再写入原有 JSON。
3. 两条入口共用媒体存储与 SDK；Agent 生成 React 页面，预览和发布均能解析同一组媒体引用。
4. 媒体处理尚未完成时显示“正在处理”，不把它混同为页面构建失败。
5. Agent 按现有流程进行移动视口检查，再调用 `showspace({id})`。
6. 会话气泡展示视频封面，点击进入真正 Space 后才能播放。

Agent 浏览器预览也必须注入有效的媒体运行配置，能够读取本次 build 的资源；不能只让 Agent 的本地路径可显示，却让客户端的发布页丢图。prepare 成功只表示构建完成，视觉检查还要观察媒体请求是否成功、图片是否真实加载、视频封面与元数据是否可读取。

用户要求“分析这段视频”“根据照片写游记”等时，才复用现有确认后的 Agent action；显示视频与让模型理解视频是不同能力。不能因为文件在 Space 中就默认向模型发送其全部内容。

## 7. 三端展示与缓存

| 场景 | 图片 | 视频 | 文件 |
| --- | --- | --- | --- |
| 会话消息气泡 | 可见区域懒加载缩略图 | 只显示封面，不预加载视频本体、不播放 | 显示文件名称或图标 |
| 真正 Space 页面 | 缩略图先出，按需加载原图；可放大 | 用户点击才加载并播放，可暂停、拖动、全屏 | 点击下载或系统分享 |
| 离线或 Host 不可达 | 有本地缩略图则继续显示 | 显示缓存封面与无法播放说明 | 显示文件条目，未缓存时说明需联网 |

会话气泡整体仍然是只读入口，不能在里面拦截“播放”而破坏点击进入空间的行为。只读模式由宿主控制，不靠 Agent 自觉停止播放；预览不向视频元素提供播放地址，动图也使用静态缩略图。

这一规则也适用于 Agent 使用普通 img/video 标签的情况：编译后的标准媒体标签通过统一运行适配，在真实 src 交给浏览器之前，根据当前模式选择图片缩略图，或给视频提供封面并省略播放源。CSS 中的资源标记也在装载时按同样模式解析。不能只在 SpaceVideo 组件中处理，也不能等 MutationObserver 看到 video 后才清掉 src，导致视频已经发起下载。

HTML、JSON 保留当前 SpaceCache。另增小型媒体缓存，只缓存图片缩略图和视频封面：Web/Desktop 使用 IndexedDB 保存缩略图内容，Mobile 使用账号隔离的本地缓存目录。键为 Controller 地址、账号、Space ID、assetId、variant；同文件并发读取合并，重放日志不重复拉取 `/view` 或相同缩略图。

资产描述与缩略图也按资源 ID 合并读取。仅可见且处于 processing 的媒体按需轮询状态，ready/failed 或页面离开就停止，不给每个历史气泡常驻一个轮询器。派生文件完成前不对缺失缩略图缓存永久 404；生成成功后换成可缓存的地址。`variant=playback` 在原件已兼容时直接读取原件，不要求额外生成同内容副本。

首版不自动下载视频原件，也不承诺整套媒体离线可用。原图与视频使用 HTTP 缓存和按需读取；本地缩略图缓存可淘汰，清空不影响 Host 正本。

移动 WebView 不直接开放整个本地文件系统。已缓存的小缩略图可由宿主解析后以有界 data URL 回给页面，视频不走这条通道。完整媒体使用当前 Controller 的 HTTP 地址。运行容器只为这些媒体地址调整 `img-src` / `media-src`；数据写入依然走 Bridge，而不是给生成页面开放任意 fetch。CSP 的媒体加载由对应指令控制：[W3C CSP](https://www.w3.org/TR/CSP3/#directive-media-src)。

iOS 的内联播放需同时配置 WebView 和 HTML 视频标签；应用退到后台、离开空间或切换会话时暂停，多个视频不同时抢占声音。实现和验收参考 [React Native WebView](https://github.com/react-native-webview/react-native-webview/blob/master/docs/Reference.md#allowsinlinemediaplayback)。原生全屏可复用已有 expo-video 播放器，页面内仍保持统一媒体组件。

## 8. 媒体处理与容量

首版默认：图片单文件 50 MiB，视频和普通文件单文件 200 MiB；它们是上传限制，与 2 MiB JSON 完全独立。实际服务端限制通过媒体能力描述提供，客户端与 Agent 不各自硬编码不同值。不另加“每个 Space 最多多少张照片”的限制，也先不增加账号套餐配额系统。

资源列表统计原件加派生文件的实际占用。磁盘不足时明确提示保存失败，保留客户端编辑内容；不能静默删旧文件来腾空间。解码检查只包含文件大小、类型和尺寸等必要边界，避免无限像素图片占满内存，不为业务 JSON 加复杂 schema。

图片缩略图使用已有 `golang.org/x/image` 相关能力，保留原件。常见 JPEG、PNG、WebP、GIF 优先；手机照片格式需要转换时使用客户端已有图片处理能力。无法处理的格式明确说明，不把扩展名改成 jpg 冒充转换成功。

视频需要新增 Host 镜像中的 ffprobe/ffmpeg，用于探测、封面和必要的播放格式转换。可直接播放的 MP4 不重复转码；需要转换时保留原件，另生成 H.264/AAC MP4，并准备适合边下载边播放的布局。FFmpeg 对相关封装的说明见 [官方 MP4 文档](https://ffmpeg.org/ffmpeg-formats.html#MOV_002fMPEG_002d4_002fISOMBFF)。

不在上传 HTTP 请求里等待长转码。`assets.status` 记录 processing，由 Host 单并发处理派生文件；重启后重新处理未完成项，输出先写临时文件再原子替换。资源处理不是 Agent job，不调用模型，也不引入新的 Space jobs 表。失败保留原件，提供重试和下载；封面失败不能让原本可播放的视频一起失效。

## 9. 替换、移除、回滚和备份

| 操作 | JSON | 文件 |
| --- | --- | --- |
| 添加 | 写入新 assetId | 新增资源 |
| 替换 | 指向新 assetId | 旧文件保留，不原地覆盖 |
| 从页面移除 | 删除该引用并整体保存 | 不立即物理删除 |
| 取消未完成上传 | 不写引用 | 清理临时文件 |
| 上传后未保存页面 | 保留本地草稿；服务端 JSON 不变 | 已登记资源仍能在资源列表复用 |
| 界面回滚 / 数据恢复 | 沿用既有恢复机制 | 旧 ID 仍可读取 |
| 清除客户端缓存 | 不改变 Host 数据 | 只删除本机可再获取的缓存 |

首版资源随 Space 持久保留，不根据“当前 JSON 看不到某个 ID”自动清理。生成代码可能也引用资源，旧备份可能仍需要它；自动扫描 JSON 后删除文件会误删有效资源。暂不增加引用计数、后台 GC、资源回收站等机制。Space 的归档同样不删除媒体。将来若提供“彻底删除 Space 及其资源”，必须明确包含这些文件；单个资源的永久清理另行设计，不冒充删除页面内容就释放了磁盘。

现有备份只保存 JSON 和界面，加入媒体后必须一起改：

- 内部备份增加该时刻的资源清单；SQLite 仅保存清单，媒体正本仍在资源目录，因不自动物理删除而可恢复。
- build/release 的相对路径资源映射一起备份、导出和还原，恢复后仍可继续导出源码进行编辑。
- 可携带的导出改为流式 ZIP：`manifest.json`、业务 JSON、React/CSS、清单中的原始文件；原图和视频不 Base64 编入 JSON。
- 导入先恢复完整资源及 ID，再恢复 JSON/界面。生成的缩略图、播放副本可重新处理；不能导出一个换到其他 Host 就打不开的临时 URL。
- 这是开发期新增格式，不做旧版本迁移系统。已有纯 JSON 备份仍按当前方式处理；媒体 Space 的新导出明确为完整 ZIP。

## 10. 落地顺序与验收

一次交付应覆盖完整用户流程，内部按以下顺序实现：

1. Host 资源元数据、持久目录、流式上传下载和 Agent 导入/导出。
2. Controller 媒体路由、Desktop 上传流及条件请求头。
3. 源码相对资源收集、build/release 依赖映射、编译导出、运行时地址注入、Bridge 与三端文件选择。
4. 图片缩略图、视频封面及格式处理，处理失败与重试。
5. 会话只读预览、Space 完整操作、媒体缓存和后台暂停。
6. 备份 ZIP、恢复，以及 space-builder 的能力说明更新。

用同一个家庭看板在 Web、Desktop、iOS、Android 验收：

- Agent 导入封面图片和一段本地视频，发布并 showspace；无需真实模型即可先验证工具与 UI 链路。
- 使用相对 import 的静态图片、视频和 CSS 背景图完成 prepare、Agent 预览、发布，再从手机打开；编译产物中没有会话工作目录的绝对路径或固定 localhost 地址。
- 换一个会话导出源码及资源后只改文字重新发布，旧媒体 ID 不变、资源文件不重复增加；替换媒体后新页面展示新文件，旧发布仍能读取旧文件。
- 用户添加照片、上传视频、取消上传、替换媒体、从页面移除。
- 分别模拟上传失败、JSON 保存失败、处理失败；重试不会重复上传已经成功的文件。
- 上传 100–200 MiB 视频，观察 Desktop/Controller/Host 不整包占用内存；取消后没有遗留半文件。
- 视频开始、拖动进度、全屏、退后台和再次进入；Range、206 与缓存头经过所有代理仍正确。
- 会话中的多个预览只请求封面，不下载视频，也不重复拉取同一个 Space；点入后才播放。
- 清理原会话工作目录、重建 Host、重启客户端后，Space 中媒体仍然可用。
- 离线时缓存封面可显示，未下载原件给出准确反馈，不宣称所有内容都离线可用。
- 替换后恢复旧数据，旧媒体仍能打开；ZIP 导出后在新的测试 Host 恢复成功。

本方案不新增独立 Agent、不修改业务 JSON 的灵活存法、不要求 Agent 为各平台生成不同页面、不新增 OAuth 流程，也不引入 CDN、对象存储或分布式上传服务。

## 11. 实现与验收记录（2026-11-30）

实现文件按职责划分：Host 的 `internal/spaces/assets*.go`、`source_files.go` 与编译器负责持久资源、派生文件、相对依赖和 ZIP；`media_runtime.js` / `media_sdk.tsx` 提供生成页面使用的 SDK；Web/Desktop 的 `browserMedia.ts` 与 Mobile 的 `spaceMedia.tsx` 负责平台文件操作和缓存。能力通过 space-builder 的 `references/platform.md` 告知 Agent。

本地使用真实 Store、HTTP 文件接口和客户端执行，未使用模型、未修改演示账号、未部署用户服务。测试素材是合成色块图片、短视频和文本，验证数据与交互链路，不作为设计效果样例。

| 验收 | 已取得的证据 |
| --- | --- |
| Go 代码、依赖边界 | `make test vet check` 通过 |
| Web | 79 个测试与构建通过；Chrome 真实页面图片/视频显示、三类选择上传、文件下载、取消选择、JSON 保存重试、离线缩略图通过 |
| Desktop | 94 个测试与构建通过；真实 Electron 执行相同媒体流程，原生下载事件实际写出文件 |
| iOS | ARM64 模拟器 Release 构建通过；XCTest 执行系统相册选择、真实上传、JSON 保存；应用缓存内已确认缩略图文件 |
| Android | 嵌入生产 JS 的 ARM64 测试包构建通过；模拟器实际播放视频、相册上传并保存 JSON；冷启动未重复下载缩略图 |
| 通用媒体行为 | 单视频播放协调、宿主失焦暂停、只读预览不下载视频、Agent 浏览器相对图片与 CSS 背景显示通过 |
| 大文件 | 100 MiB 文件经实际 Desktop gateway 上传到 Store，发送前未缓存完整请求；Node 峰值 RSS 约 62 MiB；Range 206 与缓存头通过 |
| 持久化与恢复 | 清理创作目录仍可用；源码依赖还原、布局修改去重、ZIP 跨 Store 及同 Host 新 Space 恢复通过 |
| 处理与失败 | 兼容 MP4 复用原件，WebM 转换播放副本，缩略图重启续处理，损坏视频保留原件并可重试，上传中断清理通过 |
| 回归 | 会话卡片历史恢复、实时 showspace 刷新和缓存打开测试通过；资源核心测试的 race 检查通过 |

可重复执行的入口：

```sh
make test vet check
npm --prefix frontend test
npm --prefix frontend run build
npm --prefix desktop run check
npm --prefix mobile run typecheck
npm --prefix mobile test
RUN_SPACES_BROWSER=1 go test ./internal/spaces -run '^TestSpaceMediaBrowser$' -count=1 -v
RUN_SPACES_BROWSER=1 SPACES_NATIVE_DESKTOP=1 go test ./internal/spaces -run '^TestSpaceMediaBrowser$' -count=1 -v
RUN_SPACE_LARGE_UPLOAD=1 go test ./internal/spaces -run '^TestLargeSpaceUploadThroughDesktopGateway$' -count=1 -v
```

截图及运行日志保存在本地忽略目录 `.local/space-media-implementation/` 与 `test-results/space-media/`。客户端版本保持 0.0.5，未变更版本或移动构建号。

缓存始终是可重新获取的副本。Web/Desktop 缩略图位于 IndexedDB，移动端位于应用缓存目录，原图和视频按需请求并遵循 HTTP 缓存；主动下载另走下载/系统分享。未新增自动下载整套媒体、断点续传或资源 GC。手机仅在模拟器完成此次验收，未对连接的真机安装或部署。
