# Spaces 完整个人使用流程

更新：2026-11-28。业务数据统一为单份灵活 JSON，整体读取与覆盖保存，上限为压缩前 2 MiB。数据不需要业务版本号、集合定义或字段 Schema。SQLite 内部用 gzip 存储业务 JSON 和备份快照，对外始终是普通 JSON。当前是开发中的新格式，不提供旧格式迁移或兼容。

## 数据和界面

Agent 生成 React/TSX 和 CSS，Go Host 编译并托管。Web/桌面使用 sandbox iframe，手机使用 WebView；各端共用数据 Bridge。界面源码、发布历史和业务 JSON 分开保存，界面发布、样式改动与 UI 回滚不会自动改用户数据。

SDK 的业务读写只保留 space.data.read()/write()。保存替换完整 JSON：遗漏字段删除，{} 清空。业务结构由 Space 根据需求决定，普通保存不调用模型。编辑草稿与已保存数据分开，失败保留输入并允许重试；后台刷新先读当前 JSON，保留用户备注后整体保存。

## Agent、工具与执行

Standard 在当前会话中加载 space-builder，直接使用 space 工具设计、实现、验证和发布，不创建独立 Space Agent 或委派 Job。生成页面可以调用 data、actions、actionRuns 和 subscribe，不能确认自己的动作、任意请求 URL、调用 Shell 或发布代码。

声明动作后，用户在可信客户端确认，执行进入持久队列，由 Space 关联的原始会话处理，使用该会话当前的模型与权限。忙碌时等待，成功结果需对应回合完成后提交；失败可追溯，取消和重启不自动重放可能产生外部副作用的操作。刷新配置、暂停、立即执行、候选预览/发布、代码回滚、备份导出/恢复保留。备份不重放任务、连接器权限或定时副作用。

Space 工具的 write_data 只返回保存回执。read_data 小结果直接返回完整 {value,updatedAt}；大结果复用通用 Harness 的保留机制，完整结果保存到 .agent/tool-spill 下的 UTF-8 .txt 文件，回显给出头尾、省略说明和路径。它沿用 12,500 个估算 tokens 的内联预算及 1 MiB 的最终结果保护，不另设 24 KiB 限制。通用文件内容保留完整结果包装；Agent 应读取 value 中的业务 JSON，不能把预览片段作为完整数据保存。显式 read_data + dataPath 可导出纯业务 JSON，再用 write_data + dataPath 保存完整文件。

构建、发布、任务和备份操作尽量返回状态与 ID，不重复回显无关的大数据。Space 不再增加专属输出摘要系统。完整契约见 [单份 JSON 方案](space-json-storage-plan.zh-CN.md) 和 space-builder 的 platform.md。

## 验证与复测

普通 Go 测试不依赖模型费用；Docker fixture 使用本地模型响应和合成连接器，但走真实 Agent、工具、编译、SQLite 和 Job 管线。覆盖 JSON 整体替换、gzip 存取与备份、发布恢复、预览只读、用户保存、动作确认、刷新保留备注、执行失败、取消和 Host 替换。Native 测试另外验证小结果不落盘、超出内联预算才保留完整结果及其可恢复性。

```sh
make test vet check
go test -race ./internal/spaces ./internal/host
npm --prefix frontend test
npm --prefix frontend run build
npm --prefix desktop test
npm --prefix desktop run build
npm --prefix mobile test
npm --prefix mobile run typecheck
RUN_DOCKER_INTEGRATION=1 HARNESS_TEST_HOST_IMAGE=<built-image> go test -count=1 ./tests/integration -run '^TestDockerSpaces' -v -timeout 8m
RUN_SPACES_BROWSER=1 go test -count=1 ./internal/spaces -run '^TestSpaces(Browser|TravelBrowser)$' -v -timeout 3m
```

浏览器检查使用实际 React 页面和 Host 数据桥；手机 CSS 视口不等于真机认证。本轮未更改客户端版本、build number 或运行中个人实例。需要验证的外部连接器授权、ECI 持久存储和物理设备体验另行记录，不以本地 fixture 代替。
