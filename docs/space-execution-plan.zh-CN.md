# Space 在原始会话中执行

Standard Agent 直接承担 Space 的设计、实现、验证、发布和维护。不存在独立的 space-agent preset、固定隐藏会话或 space_agent 委派工具。

## 创建与维护

Standard preset 通过 LocalTools 挂载现有 space 工具，按需加载 space-builder。用户需求、澄清、代码修改和测试都留在当前会话，使用该会话的模型与权限。生成 Space 不再包装成另一个 Agent 的托管 Job；Shell 等长工具仍使用通用 job_output/job_list/job_kill。

space-builder 保留 React/TSX、平台 SDK、单份 JSON、预览和发布契约，并指导优先做好手机体验。设计资料来自 Host 镜像的 /usr/share/go-bot/design/awesome-design-md/README.md，Agent 自主选择参考内容；不复制到所有会话，也不将整套文档放入系统提示词。

每个 Space 的 sessionId 记录创建它的原始会话。发布源码、CSS、HTML、业务 JSON、动作定义和执行记录保留在 Host SQLite 中；维护时读取当前源码和数据，不依赖聊天历史记住完整内容。其他会话可以通过空间工具维护现有 Space，但不自动改变其关联会话。

## 页面动作与定时刷新

普通页面编辑和保存通过 Bridge 直接更新 JSON，不调用模型。需要 Agent 的页面动作先经过可信客户端确认，再写入 action_runs。定时刷新由 Host 检查 refresh 规则并创建动作执行记录。

两条路径都进入 Space 的原始会话，不另建聊天。原会话忙碌时排队，空闲后用现有 NativeHost 恢复/执行。模型、文件权限、连接器及工具能力沿用该会话；动作确认不会额外授予文件权限。ActionRunPrompt 携带空间 ID、动作定义、参数和回执 ID。

complete_action_run 仍限于该记录分配的会话，成功回执在正常回合结束后提交。失败、取消、超时和 Host 重启沿用现有执行记录机制。取消只针对对应动作消息，已完成的数据写入和外部副作用不回滚；重启不盲目重放中断动作。

## 保留与删除

保留 space、space-builder、awesome-design-md、Host 编译与预览、SQLite、ActionRun、刷新执行器、备份及各端 Bridge。保留后台研究 Agent 的独立职责及其已有空间工具能力。

移除独立 Space Agent 的专属 preset、委派 Job、生命周期、权限转交、隐藏会话入口、独立选模和统一动作目标覆盖。开发期不增加旧架构迁移或兼容入口。

## 验证

本地模型夹具走真实 Standard 会话，验证 Skill 加载、源码构建、预览发布、通用 Shell Job、用户确认、原会话动作、刷新、失败取消、数据保留和重启恢复。Docker 检查 Host 中原始设计资料可读且不创建专属工作区。真实模型设计评测仅在用户另行要求时运行，历史对比报告保留为当时架构的证据。
