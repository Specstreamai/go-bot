# Spaces 实现与接口

日期：2026-11-27。目标：在个人 Host 内生成并长期使用 React/TypeScript 应用，Controller 代理，多端共用界面。当前业务数据契约以[单份 JSON 方案](space-json-storage-plan.zh-CN.md)为准，本文其余保留基础实现记录；构建、动作、后台刷新和恢复方案及验收见 [完整个人使用流程](spaces-complete-flow.zh-CN.md)。

## 责任和部署

Controller 仍提供主 Web 客户端，按账号转发 `/v1/spaces`。空间源码、构建与数据归 Host 所有。Web 与 Electron renderer 使用同一个 Spaces 组件；手机使用原生目录和独立 WebView。每个空间没有独立端口、Node 开发服务器或 npm install 生命周期。

Host 使用现有 Go esbuild API 编译 TSX，React/ReactDOM 从镜像固定依赖 `/usr/share/go-bot/spaces/node_modules` 打包，运行时不访问 CDN。仅支持单 TSX 文件、单独 CSS 与内置 SDK；不执行生成的服务端代码，不允许任意 npm 或本地文件导入。镜像依赖声明及锁在 `build/spaces/`。

移动端会话页面可从屏幕最左侧 24 个逻辑点开始右滑打开侧边栏；空间页面只能通过左上角按钮打开，不接管空间内的右滑，即使从屏幕边缘起滑也不打开侧边栏。两种页面在侧边栏展开后均可从右侧露出的页面左滑，或点击该区域关闭。图片轮播、标签切换等内容区域的横滑归内容处理，滑到边界也不转交侧边栏。触点归属在按下时确定，明确的纵滑或多指操作不再转为侧边栏拖动。原生全屏媒体预览使用独立 Modal，不参与底层工作区手势。空间生成代码无需声明或适配这些手势规则。

会话和空间的全屏图片共用图片预览器，并在显示期间显式停用底层工作区手势。正常大小时向下拖动，图片跟手、黑色背景淡出；超过屏幕高度 16%（最多 140 点），或拖动超过 40 点且向下速度明显时关闭，未达到则回弹。双指缩放范围为适配屏幕尺寸的 70% 到 4 倍；松手后小于正常大小则回弹到 1 倍，放大比例保留。放大时单指拖动用于查看图片，平移范围受图片边界约束，不触发下拉关闭。长按保存仍可使用，视频继续使用原生播放控件。

数据文件为 `$DSH_HOME/spaces/spaces.sqlite`。复用 modernc SQLite，单连接、回滚日志、完整同步和事务。Docker account volume 和 ECI NAS 随账号保留；ECI container 模式释放实例即释放数据。Host 不在线时，页面、保存与后台刷新均不可用。NAS 必须满足 SQLite 文件锁与同步语义；尚未以本功能进行真实 NAS 验证。

## 数据契约

| 表 | 内容 | 更新规则 |
| --- | --- | --- |
| spaces | UUID、title、type、来源 sessionId、发布 revision、内部变更计数、pinned/hidden/archived、updatedAt | 元数据直接保存；revision 标识界面发布历史 |
| releases | spaceId + revision 主键，TSX、CSS、完整 HTML bundle、createdAt | 发布版本不可变；失败不写；回滚复制历史版本形成新 revision |
| data | spaceId 主键，JSON object、updatedAt | 整对象替换，事务提交，后保存生效 |

空间 Agent 动作的确认、排队、执行和结果记录存入 `action_runs` 表，区别于每个 Agent 的通用内存 Job Registry。页面的 `space.actionRuns` SDK/空间作用域接口查询的是动作执行记录；`job_output/job_list/job_kill` 管理的是通用后台任务。Standard 保留通用 Job 能力和 Shell 超时晋升规则。开发期直接使用新表结构，不提供旧表迁移。

新空间是 revision=0 的草稿，data 初始 `{}`。发布不会写 data；UI 回滚也不回滚 data。没有删除空间的接口：归档保留记录，阻止读取当前 release 和读写业务数据，恢复后继续使用。隐藏影响目录和固定入口，不影响已有后台任务。来源聊天归档不级联删除空间。

`title` 是用户看到的名称，保留原文；`id` 是后端生成的 UUID。`type` 是业务类型：dashboard（看板）、travel（旅行）、shopping（购物）、reading（阅读）、work（工作）、finance（财务）、health（健康）、game（游戏）、other（其他）。Agent 在 create/update 中选择类型，未指定或不认识的类型归为 other。后端只保存类型，各客户端把类型映射为自己的图标，不再根据名称猜图标；改名本身不改变类型。类型不限制空间页面或 JSON 数据结构。

`sessionId` 记录创建空间的原始会话，也是页面动作和定时刷新的执行目标，不为每次动作创建聊天。Standard 在当前会话中直接使用 space 工具和 space-builder 进行设计、修改和维护，见[执行方案](space-execution-plan.zh-CN.md)。它不作为空间权限边界。账号由 Controller/Host 现有链路选择，Host token 不进入生成页面。项目现有 X-User-ID 仍是账号路由，不新增互联网登录保证；对公网部署继续使用真实认证网关。

## HTTP

全部请求经 Controller 带账号头，由 Controller 转为内部 Host token。响应 JSON、no-store；没有为 iframe 引入账号 query 参数。发布与回滚只通过 Agent 工具进入现有工具执行流程。

| 方法与路径 | 请求/响应 |
| --- | --- |
| GET `/v1/spaces` | `Space[]`，固定项优先，含草稿、隐藏和归档，客户端筛选 |
| POST `/v1/spaces` | `{title,type?,sessionId?}` → Space；客户端通常通过聊天创建 |
| GET `/v1/spaces/{id}` | Space |
| PUT `/v1/spaces/{id}` | 完整元数据快照；路径决定 id，更新 title/type/pinned/hidden/archived |
| GET `/v1/spaces/{id}/release` | 当前 Release：revision/source/css/html/createdAt；草稿或归档返回 404 |
| GET `/v1/spaces/{id}/release?revision=N` | 已有历史 Release，供受信任客户端/诊断检查 |
| GET `/v1/spaces/{id}/data` | `{value,updatedAt}` |
| PUT `/v1/spaces/{id}/data` | `{value}` → 提交后的数据快照；value 为 JSON object |

任务/构建状态不允许操作时返回 409；不可用/归档数据 404；无效请求 400；内部存储故障 503。数据为单份灵活 JSON，整份读取和覆盖保存，上限 2 MiB，由 Host 检查。TSX 2 MiB、CSS 512 KiB，HTTP body 上限 3 MiB。数据保存不要求版本号；响应丢失时可以重新读取确认，外部副作用依靠业务幂等键。本版不提供外部服务副作用的 exactly-once 保证。当前数据接口与内部 gzip 压缩见[单份 JSON 方案](space-json-storage-plan.zh-CN.md)。

## Agent 工具与 skill

Host 在 `LocalToolSource` 注册 `space`，按现有执行与权限流程运行；页面 Bridge 不暴露它。

| operation | 输入 |
| --- | --- |
| list | 无额外字段 |
| create | title、可选 type；来源 sessionId 由 Host 注入 |
| inspect | id；返回元数据、当前源码和业务数据及可用标志 |
| publish | id、sourcePath、css? |
| rollback | id、targetRevision |
| update | id、可选 title/type/pinned/hidden/archived；直接保存 |
| read_data | id |
| write_data | id、value |

publish 通过 `os.OpenRoot` 读取当前 Session 工作区内的普通文件，拒绝符号链接越界、FIFO 与过大文件。编译期间旧版继续可用；发布时事务切换界面。构建不运行 npm 安装脚本或源代码。首版编译为同步、有限大小操作，不引入单独的长任务状态机。

`internal/host/skills/space-builder/` 随 Host 嵌入，启动时一次性初始化到用户 skill 目录，沿用已有摘要发现和按需加载机制。已有同名用户定义、后续修改和主动删除会被保留。

- `SKILL.md`：创建/修改/维护路由、数据保留约束、构建与验证、按请求安排刷新。
- `references/platform.md`：实际工具字段、SDK、限制、数据读写与发布历史。

完整清单和旅行页面只作为 `internal/spaces/testdata/` 中的测试样例，不随 Skill 分发，也不作为生成模板。平台文档保留必要的简短 SDK 示例。

流程：inspect/list → create（需要时）→ 工作区 TSX → publish → inspect → 用浏览器验证核心交互。数据结构修改由 skill 明确迁移，优先兼容旧字段；平台不执行任意生成 SQL。没有模型调用的普通数据操作由 Go 处理。

## 多端展示和 Bridge

Web 和桌面端在现有导航栏保留一个 Spaces 入口，进入后以独立列表分栏承载空间，右侧显示选中的空间内容。列表支持搜索、选中态及隐藏/归档项筛选，内容栏保留管理、固定、归档恢复和来源聊天入口。Web/桌面路径为 `/spaces`、`/spaces/{id}`；窄屏 Web 在列表与内容之间切换。

页面内容由主客户端带身份请求 release，然后交给 `sandbox="allow-scripts allow-forms"` iframe 的 srcdoc。不启用 allow-same-origin、弹窗或顶层导航。允许本地表单事件，CSP form-action 则阻止实际网络提交。srcdoc 继承父 CSP，客户端将脚本转换成编码的 data script 资源；父 CSP 允许 data 脚本资源和 iframe，生成内容自身 CSP 拒绝 fetch、远程资源、子 frame 与 form。生成页面不接触主 DOM、账号头、Host token、Shell 或插件授权。

手机会话菜单采用 Muse 参考布局：左上显示账号 ID，上半为可独立滚动的会话列表，下半为 Spaces；在会话列表之外滑动会滚动整个侧栏。打开时白色内容页整体右移，露出背后的浅灰侧栏，配合轻阴影、圆角、按压及选中态；减少动态效果设置下停用过渡。点击会话或空间后，选定内容随前景页收回；Android 返回键也可关闭侧栏。界面分组名跟随中英文设置（会话/Chats、空间/Spaces），会话标题和空间名称保持原文。既有“我的 → 空间”目录入口保留。

手机使用独立 WebView，复用同一 HTML bundle 和 SDK。WebView 不共享 cookie/DOM storage，不允许文件访问、弹窗及外部页面导航。页面切换后使旧请求回调失效。现有版本号和 build number 保持不变。

统一消息为 `{channel:'go-bot-space',id,method,args}`。父容器决定账号和 spaceId，忽略页面自报 ID/路径，仅接受 `data.read` / `data.write`。Web 校验 event.source 是当前 iframe 且 origin 为 null；手机仅加载平台 bundle，并限制导航及消息大小/并发。结果 channel 为 `go-bot-space-result`，错误不回传服务端细节。SDK 每次请求超时 20 秒，普通保存不调用模型。

本版仅提供数据动作，不开放通用 HTTP、Shell 或任意生成 action。需要连接器时由 Agent 使用已有连接器工具/Skills 抓取并提交数据；避免把账号级权限交给页面。

## 后台更新

本版复用现有 Schedule → 目标 Session → Agent → connector → `space read_data/write_data`。skill 只在用户要求时安排，prompt 指明 spaceId、数据源、更新字段与失败行为。生成前端无需参与定时执行，也不需每次重新发布。

data.updatedAt 表示最近业务数据提交时间，不把 Schedule 投递回执当作刷新成功。本版尚无单空间刷新 SLA、数据源订阅、自动定时可见规则、独立 lastAttempt/lastError 投影或 AI action SDK；这些扩展继续沿用既有调度，不承诺已完成。

## 验证

验证覆盖：无需版本号保存、事务写入、失败构建、代码回滚保留数据、重新打开数据库、归档与恢复、编译导入边界、工作区越界、HTTP 校验、Bridge 固定作用域、skill 发现及用户定义保留。真实 React、iframe CSP、浏览器交互、Docker Host 持久化与客户端构建另行验收；执行结果在交付记录中报告。

### 本轮执行结果

2026-11-27 完成以下验证：

- `make test vet check` 通过；相关 `internal/spaces`、`internal/host`、`internal/controller` race 测试通过。
- Web 50 项、桌面 79 项、手机 12 项测试通过；Web/桌面生产构建及手机 TypeScript 检查通过。
- `RUN_SPACES_BROWSER=1 go test ./internal/spaces -run TestSpacesBrowser -v`：真实 React bundle，在浏览器中新增、保存、勾选、重开、窄屏布局与 iframe 主 DOM 隔离通过。
- 同一测试加 `SPACES_NATIVE_DESKTOP=1`：Electron 原生窗口相同操作通过。桌面构建配置对共享组件去重 React，避免多个 dispatcher。
- 构建 `go-bot/spaces-validation:local` Host 镜像；Docker 集成测试通过：确定性模型 fixture 经真实 Agent 工具发布，Controller 代理读取，停止/重建 Host 后 bundle 和数据保留。
- Android `:app:assembleDebug` 成功，新增 WebView 原生依赖完成编译；未连接手机做真机交互，未执行 iOS 原生构建或运行。
- Skill frontmatter/引用结构校验、OpenAPI YAML 解析和 diff 空白检查通过。三个客户端 display version 仍为 0.0.4；未修改 Expo 构建号。

界面截图保存在仓库忽略的 `test-results/spaces/web.png`、`desktop.png`。浏览器和 Docker 使用合成数据及确定性模型 fixture；这不等于已测量真实模型从任意自然语言需求生成空间的成功率。跨端交互使用同一 SDK；本轮未验证真实第三方授权与定时连接器刷新。

### 2026-11-28 导航还原与类型

移动端按 Muse 参考图实现浅灰侧栏和白色前景页、独立会话滚动、整体侧栏滚动、账号名、选中与按压反馈，以及展开/收回动画。Web/桌面使用原导航入口和独立空间分栏。空间增加业务 type，Host 持久化类型，客户端映射图标；Agent 可在 create/update 时选择类型。

- `make test vet check`、Web/桌面构建、手机 TypeScript 检查通过；类型的 HTTP、工具更新及 SQLite 重开测试通过。
- Chrome 与 Electron 原生窗口验收：空间切换、重新打开账号后保留空间路径、搜索、空结果、隐藏项、管理操作、中英文标签及类型图标/兜底均通过；390px Web 无横向溢出。
- Android 原生模拟器使用 390×844 逻辑视口，验证两种滚动、原生 WebView 打开空间、选中态、返回会话和返回键关闭。没有 iOS 或物理手机运行结果。
- `go-bot/navigation:local` Host 镜像通过 Docker 发布/恢复集成测试，重建 Host 后类型、界面和数据保留。模型由本地确定性 fixture 提供，没有调用付费模型。
- Space Agent 已恢复通用 Job 装配，真实 Host 验证 Shell 等待超时后晋升、`job_output` 读取完成结果。空间动作统一使用 `ActionRun`、`action_runs.go`、`action_runs` 表、`/action-runs` HTTP 路径、`space.actionRuns` SDK、`complete_action_run/runId` 工具契约及 `latestActionRun` 状态字段；没有旧命名兼容入口。改名后的 Docker 完整流程通过，覆盖动作确认、定时刷新、失败恢复、取消、备份恢复和 Host 重建；Web/Electron 验证了新 SDK 与桥接。相关 Host、Spaces 与通用工具 race 测试通过。

复现入口为 `desktop/scripts/navigation-smoke.cjs`（设置 `NAVIGATION_NATIVE_DESKTOP=1` 检查 Electron）和 `mobile/scripts/navigation-android-smoke.cjs`（需要已安装调试 App、Metro；`NAVIGATION_LANGUAGE=zh-CN` 检查中文，默认英文）。测试数据、日志、截图和原生录屏保存在被忽略的 `test-results/navigation-redesign/`；它们是实际客户端运行结果，内容为隔离测试数据。
