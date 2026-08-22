# SafeCompanion AI 陪伴安全治理平台

SafeCompanion 面向平台管理员、未成年人监护人、安全审核员和陪伴服务运营人员，统一管理陪伴档案、监护人同意、未成年人模式、连续使用提醒、交互数据删除和危机事件升级。AI 输出只作为待核验输入，关键保护状态仍由有权限的角色确认。

平台使用 Go 1.26、SQLite WAL 和真实 migrations。登录会话持久化、可撤销并有明确过期时间；关键写入带幂等键、乐观版本、事务审计与 outbox 事件。后台 worker 支持取消、退避重试、永久失败登记和优雅停止。

## 核心流程

- 陪伴档案：登记出生日期、监护关系和未成年人模式，档案创建与审计、outbox 事件在同一事务内完成。
- 监护同意：按服务范围和有效期记录监护人同意，未成年人会话启动前必须有匹配的有效同意。
- 连续互动：会话使用版本控制，交互写入、活跃时间更新和高风险危机事件在同一事务内保持一致。
- 安全保护：支持结束会话、数据删除和连续使用提醒，保护操作保留操作者、对象和请求关联。

## 运行

复制环境变量后执行 "go run ./cmd/server"。默认监听 ":8080"，"GET /healthz" 为存活检查，"GET /readyz" 会检查数据库。演示账号为 "platform_admin/admin-demo-password"、"transport_dispatcher/dispatcher-demo-password"、"field_operator/field-demo-password" 和 "safety_auditor/auditor-demo-password"。

验证命令："go test ./... -count=1"、"go test -race ./... -count=1"、"go vet ./..."、"go build ./..."。
