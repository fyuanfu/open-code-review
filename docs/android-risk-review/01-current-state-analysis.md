# Android 专业风险评审：现状与扩展点调查

- 基线：fyuanfu/open-code-review，main，0ec4f613d66e1d291b7d424f154235bebafc58bb（2026-12-20 调查）
- 基线链接：https://github.com/fyuanfu/open-code-review/commit/0ec4f613d66e1d291b7d424f154235bebafc58bb
- 调查方法：GitHub 读取固定版本源码、配置、Skill 与项目 AGENTS.md；并核对上游核心文件 blob SHA。未运行 OCR、未运行基准测试，未证明整个 fork 与上游完全一致。
- 范围：增量评审（workspace / commit / range），原生和委托两种模式。此文档是现状调查，不是已经实现的功能说明。

## 1. 用户确认的目标

保留现有通用代码评审工作流，在其中增强 Android 生命周期、状态一致性和数据丢失三个专业风险领域。原生和宿主 Agent 委托模式同时支持；需求背景可选；分别输出源码证据充分的缺陷和待验证风险；通过 AI 笔记真实历史缺陷及正反例验证能力。

## 2. 现有实现与证据

以下路径均相对于上述固定版本，行号只用于定位调查时的代码。

| 对象 | 路径 / 函数 | 实际能力及限制 |
|---|---|---|
| CLI | cmd/opencodereview/review_cmd.go:33,128,267,325；shared_flags.go:129,212 | reviewOptions、参数校验、Agent.Args、结果发布。已有 workspace/commit/range、budget、effort、preview、analysis、resume；需要避免重定义这些范围和状态。 |
| Diff 和快照 | internal/diff/git.go；cmd/opencodereview/code_access.go；internal/agent/agent.go:611 | 比较目标和基线由既有机制决定；原生工作区启动时锁定快照，不应新增读取当前磁盘的绕行。 |
| 筛选 | internal/agent/selection.go:32,64；internal/config/allowlist/supported_file_types.json | 包含 .kt/.java/.kts/.xml/.gradle；按二进制、敏感路径、用户规则、类型、默认路径筛选；整文件删除保留为上下文而不分发、超限和捕获失败有排除原因。不能把被排除等同于无风险。 |
| 规则 | internal/config/rules/system_rules.go；system_rules.json；rule_docs/kotlin.md、java.md、build_gradle.md | Kotlin 规则涵盖空安全、协程、资源等通用事项，但不是 Android 生命周期/笔记数据正确性的领域模型；XML 虽支持评审，普通 XML 未必命中特定规则。自定义规则默认替换内置规则，可选择合并。 |
| 分组 | internal/agent/grouping.go:95；agent.go:672 | 本地关联分组，必要时最多一次模型辅助；组内有共享上下文，最多十个文件，默认并发八组。组外上下文可查，但非当前组评论目标。 |
| Plan | internal/config/template/task_template.json；prompts/plan_task_system.md、plan_task_user.md；agent.go:1874,1892 | 大变更时一次风险规划，不执行工具；单文件变更≥50 行或组内至少两个文件合计≥100 行触发。小改动也可能严重，不能以 Plan 作为 Android 风险发现的唯一入口。 |
| Main | agent.go:1412,1512,1820；internal/config/template/prompts/main_task_system.md、main_task_user.md | 当前组 Diff、其他文件列表、规则、可选背景、计划、已确认评论；多轮评审，第二轮去除计划并补充评论，默认两轮。 |
| 工具循环 | internal/reviewtask/task.go:118；tools.go:28；internal/llmloop/loop.go:297；internal/tool/ | file_read、file_read_diff、file_find、code_search 只读调查，code_comment、task_done 提交及结束；现有核心工具并不执行 Android 设备测试。 |
| 评论定位和过滤 | internal/tool/code_comment.go:86,101；internal/diff/resolver.go、relocation.go；agent.go:1643,1892,1941 | 代码片段匹配、重新定位、按组反证过滤；过滤不等于运行验证，对部分风险主题保护保留。 |
| 评论模型、结果 | internal/model/review.go；internal/tool/comment_collector.go；cmd/opencodereview/output.go:367,404；shared.go:893 | LlmComment 只有路径、正文、片段、行号、分类/严重度等，并没有专项风险状态、证据契约或领域覆盖报告。CLI 支持 JSON、text、SARIF；退出码主要表示执行状态。 |
| 会话 | internal/session/；agent.go:978,996,1048,1145,1312 | 有输入标识、checkpoint、覆盖 manifest 和恢复机制；专项结果若不持久化就不能声称支持旧会话恢复。 |
| 委托 | cmd/opencodereview/delegate_cmd.go:90,117,149,199；internal/delegate/；skills/open-code-review-delegate/SKILL.md | CLI preview / rule 输出筛选、版本信息、分组规则；宿主以 Git 读 Diff，自主评审、定位、报告。OCR 的原生 plan/main/评论过滤不运行；委托 preview 不使用原生 diff token 上限。 |
| SDK/插件 | skills/open-code-review/SKILL.md；skills/open-code-review/scripts/review_pr.py；plugins/open-code-review/ | Skill、PR helper 及平台镜像是可达入口。PR helper 的策略停止、安全隔离不能因新功能而绕过。 |
| 工程约束 | AGENTS.md；Makefile | Go；Git ≥2.41；源码英文、SPDX、LF；make license-add、make check、make test、make coverage（90%）；提交信息英文，先 OCR 自评，AI 协助在 PR/issue 声明、人工审阅。 |

关键文件基线链接（示例）：

- https://github.com/fyuanfu/open-code-review/blob/0ec4f613d66e1d291b7d424f154235bebafc58bb/internal/agent/agent.go
- https://github.com/fyuanfu/open-code-review/blob/0ec4f613d66e1d291b7d424f154235bebafc58bb/internal/config/template/task_template.json
- https://github.com/fyuanfu/open-code-review/blob/0ec4f613d66e1d291b7d424f154235bebafc58bb/internal/reviewtask/tools.go
- https://github.com/fyuanfu/open-code-review/blob/0ec4f613d66e1d291b7d424f154235bebafc58bb/cmd/opencodereview/delegate_cmd.go
- https://github.com/fyuanfu/open-code-review/blob/0ec4f613d66e1d291b7d424f154235bebafc58bb/skills/open-code-review-delegate/SKILL.md

## 3. 现有两种模式的调用关系

~~~mermaid
flowchart TD
  N[ocr review] --> S[Diff/过滤/规则分组]
  S --> P[Plan 可选]
  P --> M[Main 多轮 Agent + tools]
  M --> C[评论定位和反证过滤]
  C --> O[报告]
  D[宿主 Agent + delegation Skill] --> V[ocr delegate preview / rule]
  V --> G[宿主读取 Git Diff 和上下文]
  G --> H[宿主评审和报告]
~~~

重点差别：原生模式通过 Go 编排和模型调用完成，委托模式仅复用确定性准备，不能把原生新增工具或 prompt 自动视作宿主能力。

## 4. 差距分析

| 能力 | 现状 | 对应需求 |
|---|---|---|
| 对 Android 语义的识别 | 语言规则存在，但无独立领域知识、模式编号、适用性或反例 | FR-02/03 |
| 小变更风险 | plan 阈值可能跳过风险规划 | FR-03/04 |
| 专项调查 | 具备通用读取工具，但没有领域调查路径和判定门槛 | FR-04 |
| 证据充分缺陷和风险 | 只有普通评论结构 | FR-05/06 |
| 专项覆盖 | 已有文件覆盖；无每组/每领域处置状态 | FR-06 |
| 两种模式能力一致 | 原生/委托机制不同 | FR-07/08 |
| 知识持续进化 | 已有规则文件和 benchmark，缺少专门 Android 正反例 / 历史回放 | FR-09 |
| 需求输入 | background 可选，并非完整需求逐条验收 | FR-01/04 |

## 5. 备选实现及选择

A：仅追加 Kotlin/Java checklist。实施快，但不能确保小改动分析、证据约束、风险状态或委托报告一致，不能满足已确认目标。

B：新增与 OCR 完全隔离的 Android Agent 流水线。能独立运行，但重复读代码、分组、工具和报告，增加 token 和维护成本；与用户选择的“增强现有流程”冲突。

C：共享版本化风险知识、适用性和结果契约，注入现有 Main/Plan；原生接入已有工具循环，委托通过 CLI 提供相同知识和宿主操作规范，复用既有 Diff、过滤及正常评论管道。**选择 C。** 不要求 native 与 delegate 使用相同模型或工具调度细节，要求同一业务标准和可比较结果。

## 6. 实现前仍需获得的评测输入

本次未能从已读取的仓库确认 AI 笔记历史缺陷仓库、缺陷编号、修复前后 SHA 以及期望行为证据，不能虚构回放结果。实施计划要求在第一阶段整理经授权的历史样本（现有真实缺陷，不把人工样本冒充历史缺陷），固定基线/目标与人工标注；在缺失时可以开发并跑人工样本，但最终历史回放验收为 BLOCKED。

## 7. Android 专业知识参考

- Activity 生命周期：https://developer.android.com/guide/components/activities/activity-lifecycle
- UI 状态保存：https://developer.android.com/topic/libraries/architecture/saving-states
- Android 架构建议：https://developer.android.com/topic/architecture/recommendations
- 数据层 / 离线架构（仅在应用确实采用该策略时适用）：https://developer.android.com/topic/architecture/data-layer/offline-first

技术规则需注明证据出处、适用前提和反例；推荐性实践并不自动构成产品缺陷。后续按规格和计划实现，而不把本现状报告误认为已完成验证。

## 后续文档

- [需求规格](02-android-risk-review-spec.md)
- [实施计划](03-android-risk-review-plan.md)
