# Space 单份 JSON 数据方案

每个 Space 只有一份灵活 JSON，整体读取、整体覆盖保存。单份业务 JSON 上限为 **2 MiB（压缩前）**。移除集合、记录 CRUD 和业务字段 Schema；不增加业务 revision/version、冲突合并或前端重复大小检查。本功能尚未上线，不做旧数据迁移、旧格式兼容或 Skill 升级迁移。

## 存储与交互

页面使用 space.data.read()/write()，Agent 使用 read_data/write_data。根为 JSON 对象，内部结构由页面需求决定。省略旧字段即删除，{} 即清空；Host 做基本 JSON 和大小检查，一次 SQL 更新原子替换，返回本次保存结果。

Host 将 JSON 用 Go 标准库 gzip 的 BestSpeed 档压缩，作为 SQLite BLOB 存储；读取时解压。备份快照也在数据库内部压缩，对外导出普通 JSON。选择 gzip 是为了不引入依赖和额外算法配置；参考 [Go 官方 gzip 文档](https://pkg.go.dev/compress/gzip)。压缩只是存储细节，不向页面或模型返回压缩包/base64，也不改变数据大小上限的计算方式。

UI 源码、CSS、发布历史与业务 JSON 分开。发布界面或 UI 回滚不自动改数据；结构变化时先读取原数据，按需求保留或整理内容后明确保存。React state 保留未保存输入，失败允许重试；刷新不覆盖草稿。普通用户交互不调用模型。

移除集合 HTTP 路由、Agent 操作、SDK records 和各端 Bridge 分支。Web/桌面/手机共用 JSON Bridge。动作、确认、托管 Job、刷新和备份保留；动作参数校验用于调用安全，不限制业务 JSON 结构。

## 工具结果：复用通用机制

通用 Harness 已有 12,500 个估算 tokens 的内联预算，以及 1 MiB 的最终结果保护。正常超长纯文本会完整落盘，只向模型展示头尾、省略说明和路径。已有专门输出处理的工具或图片混合内容有自己的处理分支。Space 不再设置 24 KiB 私有上限。

| 操作 | 返回内容 |
| --- | --- |
| 小数据 read_data | 完整 {value,updatedAt}，不创建临时文件 |
| 大数据 read_data | 直接使用通用保留机制：完整工具结果落盘为 UTF-8 .txt，回显只保留头尾、省略说明和完整路径 |
| 显式 read_data + dataPath | 用户/Agent 已需要文件时直接导出，文件为纯业务 JSON，无 value 包装 |
| write_data | 保存回执 saved、bytes、updatedAt，不重复回显整份数据 |
| prepare、builds、releases、jobs 列表、backup、restore | 构建/执行/备份状态或 ID 等元数据，避免无关大内容 |
| inspect、单个 job 等其他大结果 | 继续走通用文本保留机制；源码可 export_source |

Space 不实现专属摘要或省略分支，直接走现有通用工具结果管线。若任务需要字段或条数，Agent 可以从保留的完整文件中读取或用程序提取；不增加新的阈值。

SQLite 始终是正式数据源。工作区文件由读取结果生成，只代表导出时的快照：AI 根据任务读文件、搜索或用程序处理完整 JSON，保留未涉及内容，再用 write_data 的 dataPath 整份保存。只改文件不影响 Space，不能把省略预览作为完整数据写回。通用工具落盘文件保存的是完整工具结果，read_data 的业务数据在 value 字段中，应先提取成单独 JSON 后再 write_data。只有显式 read_data + dataPath 导出的文件才直接是纯业务 JSON，可原样编辑后作为 write_data 输入。

## 验证与范围

检查灵活字段与结构整体替换、遗漏字段删除、空对象、2 MiB 上限、失败不改变已保存内容、保存回执、重开持久化、发布不改数据、gzip 存取和备份恢复。通过实际 Native Agent 管线验证小结果无文件、大结果采用通用省略且完整 JSON 文件可恢复，工具统一使用通用标准。

执行 make test vet check、相关 race、前端/桌面/手机测试与构建/类型检查，以及无收费模型的 Docker 完整流程和实际浏览器交互。客户端版本不变。旧开发数据库格式不在兼容范围内，不自动清理用户目录或运行实例；测试使用独立的新数据库。

## 本轮完成情况

已完成上述调整。业务 JSON 在 data 表以 gzip BLOB 保存，React 编辑稿位于会话工作区，候选源码/CSS/HTML 在 builds 表，正式界面源码/CSS/HTML 在 releases 表。保存 JSON 与发布 UI 分开。

验证通过：make test vet check、Space/Host race、Web 51 项/桌面 79 项/手机 12 项测试、Web/桌面构建和手机类型检查。Native 管线验证约 32 KiB 数据直接回显且不生成文件，超过 1 MiB 的完整结果通过通用机制保留为可解析 JSON 的 .txt。

真实浏览器与 Electron 的保存、重开、只读预览、可信动作确认、刷新保留备注和备份恢复均通过。Docker 通过创建/发布/重启恢复，以及完整工作流（62 次本地模型 fixture 请求、4 次合成连接器读取，未请求收费模型）。日志保存在 test-results/space-json/ 的 final-* 文件中。未进行本轮 Android/iOS 真机验证，未更改版本号或个人运行实例。
