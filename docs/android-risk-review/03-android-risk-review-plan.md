# Android Risk Review Enhancement Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox syntax for tracking. 人工审阅本计划后才开始开发。

**Goal:** 在现有 OCR 通用评审中增强 Android 生命周期、状态一致性、数据丢失风险识别、调查和缺陷判定，原生与委托模式共同达到统一的证据和结果契约。

**Architecture:** 共享内嵌风险目录和确定性契约，不另起第二套 LLM 评审引擎。Native 复用现有分组/Plan/Main/评论管道；Delegation 由 CLI 交付相同知识，由宿主 Agent 调查并经 CLI 验证结构、范围和锚点。专项候选与普通评论分流，最终合并报告，覆盖率显式记录。

**Tech Stack:** Go（现有 module）、Cobra、embed、encoding/json、crypto/sha256、现有 Git/CodeAccess/LLM tools；Markdown Skill；现有 make/Go test -race；无新增第三方依赖。

**Spec:** [02-android-risk-review-spec.md](02-android-risk-review-spec.md)；基线调查 [01-current-state-analysis.md](01-current-state-analysis.md)。

**Baseline:** 0ec4f613d66e1d291b7d424f154235bebafc58bb；分支 feature/android-risk-review（先包含需求及计划文档）。

## Global Constraints

- 两种执行模式同一版本知识、领域、证据标准和验收门槛；只增强现有通用评审，不单建独立流水线。
- 首期领域 LC/ST/DL，12 个固定模式；可选 background / background-file；不要求 Android 运行测试。
- 新能力须显式 --android-review；无开关时现有 prompt、CLI、JSON、筛选、SARIF/resume 行为不变。开启时支持 workspace/commit/range 及原生 PR helper，text/json；拒绝 SARIF/resume；preview 无 LLM；analysis 不视为专项验证。
- 不绕过现有差异基线、快照、过滤、PR 安全、权限、预算；不执行被评审仓库程序。代码和背景均为不可信数据。
- confirmed_defect 是有足够源码依据的结论而非运行复现；pending_risk 独立报告，不计缺陷。任务未完成显式 partial，保留可用结果，非零退出；不能用问题数量判定成功。
- 源码英文、LF、SPDX；保留现有 Git ≥ 2.41、Go module、依赖；make license-add、make check、make test、make coverage（90%）。不直接用 go test 替代 make test。
- 每个任务具备失败测试→最小实现→通过测试→人工审阅→提交。提交前运行已有 ocr review --audience agent --background "<brief requirement>"；若环境没有可用模型，记录自评阻塞，不声称执行。提交英文；不改 main；不自动开 PR；如开 PR，按 AGENTS.md 声明 AI/LLM 工具及模型并由人工复核。

## Review Focus

1. 只有一行的保存/状态修改：不触发 Plan 仍必须调查三个领域（T2/T3）。
2. 原始需求缺失、状态故意重置、有事务或生命周期保障：不可武断判定（T1/T6）。
3. 并发分组、跨组证据、无效锚点、重复/升级、过滤反证：不误挂评论、不重复、不把风险当缺陷（T3）。
4. 超预算、删除/排除文件、全部文件为空、取消：可见覆盖缺口，保留结果，退出码正确（T3/T4）。
5. 委托模式 ref/工作区在 review 期间变化、旧 CLI、规则匹配不一致：不可假装成功或换模式（T4/T5）。
6. 旧输出、旧会话、既有 PR policy 必须不受影响（T2/T4/T5）。

## 一、技术设计与模块边界

### 1.1 接入图

~~~mermaid
flowchart TD
  K[internal/androidreview: catalog+validation+store] --> N[Agent group: Plan optional / Main mandatory]
  K --> C[delegate preview / rule / validate]
  N --> T[submit_android_assessment]
  T --> V[Validate unit/domain/anchor/evidence]
  V --> D[confirmed -> existing comment worker/position/filter]
  V --> R[pending -> Android store]
  D --> O[emitRunResult + android_review]
  R --> O
  C --> H[Host Skill: review all selected identities]
  H --> V2[delegate android-validate]
  V2 --> O2[Host JSON + separate report]
~~~

### 1.2 约定接口（新增的类型和方法是设计目标，不是现有 API）

在 internal/model/android_review.go 定义无依赖的 DTO：
- AndroidDomain string = lifecycle / state_consistency / data_loss；代码常量 DomainLifecycle、DomainStateConsistency、DomainDataLoss。pattern ID 仍为 LC-xx、ST-xx、DL-xx。
- AndroidTarget {Path, Status string}；AndroidScope {UnitID string; Targets []AndroidTarget}；对 group 由既有分组身份确定，对 delegate 由 path+status 唯一确定（不要通过 path 直接覆盖 staged 删除后重建的另一条记录）。
- AndroidEvidence {Path, Side, Snippet, Explanation string; StartLine, EndLine int}。
- AndroidFinding {ID, PatternID, Domain, Status, Path, ExistingCode, Title, Trigger, Expected, Actual, Impact, RuleBasis, Countercheck, NextCheck, Severity string; Evidence []AndroidEvidence; MissingEvidence, RelatedPatterns []string}；Status=confirmed_defect / pending_risk；ID 由程序生成，不能信任模型提供的 ID。
- AndroidAssessment {UnitID string; Domain AndroidDomain; Disposition, Rationale string; Findings []AndroidFinding}；每次提交一个领域，单元和目标从真实任务分配得到。
- AndroidReviewReport {Version int; Enabled bool; Status, CatalogVersion, InputFingerprint string; Units []AndroidUnitResult; PendingRisks []AndroidFinding; Counts AndroidCounts; Limitations []string}；AndroidUnitResult 带真实 scope、LC/ST/DL 处置摘要（含 finding IDs）、completed 状态；AndroidCounts 包含 confirmed_defects、pending_risks、filtered_out、completed_domains、total_domains。JSON snake_case，同规格定义。覆盖分母为已选目标数（native group 或 delegate 身份）×3，空分母 N/A。
- internal/model/review.go 的 LlmComment 增加 Android *AndroidFinding （json:"android,omitempty"），仅最终 confirmed 的 metadata；不改变旧 comment 格式。用户报告不输出内部模型思考。
- 委托 envelope：model.AndroidDelegatedResult {SchemaVersion int; CatalogVersion, InputFingerprint string; Units []AndroidUnitResult; Assessments []AndroidAssessment}；单元实际 scope 与 completion 需校验；验证器计算报告，不信任宿主声明的 counts。风险和缺陷按校验后的 status 分开。

在 internal/androidreview 定义共享服务：
- LoadCatalog() (Catalog, error)；Catalog.Version="android-risk-v1"、Patterns []Pattern；Pattern 属性见 FR-02；Catalog.RenderGuidance() string 按稳定 ID 顺序输出。
- type EvidenceChecker interface { CheckAnchor(target AndroidTarget, snippet string) error; CheckEvidence(e model.AndroidEvidence) error }（接口的 AndroidTarget 使用 model.AndroidTarget）。不得自行绕过原有 CodeAccess。片段/行号匹配只证明引用真实，不证明语义成立。
- ValidateAssessment(c Catalog, scope model.AndroidScope, a model.AndroidAssessment, checker EvidenceChecker) (model.AndroidAssessment, error)；检查域/ID/范围/结构/引证、大小、规则关联，confirmed 不足而存在具体信号可降级为 pending，其他非法输入返回明确错误供模型改正；不接受虚构证据。模型提供 existing_code 必须在当前目标 Diff 新侧的变更区域（混合上下文允许）；整文件删除不新增评论。
- FindingID(f model.AndroidFinding) string：SHA256(normalized path + primary pattern ID + normalized anchor)，使用无歧义长度编码，结果十六进制；同一 anchor、不同真实触发如无法安全合并，由人工核对，不机械吞掉；多领域同根因以 related_patterns 协议收敛。锚点与触发差异需要保留时，按 trigger 加入判别键并测试。
- NewStore(c Catalog) *Store；RegisterScope(scope model.AndroidScope) error；Submit(scope model.AndroidScope, a model.AndroidAssessment, checker EvidenceChecker) (newConfirmed []model.LlmComment, err error)；MarkUnitCompleted(unitID string, completed bool, reason string)；Report(surviving []model.LlmComment, limitations []string) (filteredComments []model.LlmComment, report model.AndroidReviewReport)。Store 使用 mutex，增量合并、按稳定 ID 排序，拒绝伪造 scope；Report 不把未定位的 confirmed 留在缺陷列表，降级并说明；被旧过滤器删除的专项评论记 filtered_out（不能虚构反证内容），正常 comments 不修改。无额外模型调用。
- Fingerprint(targets []model.Diff) string：确定性 SHA256，按实际选中的 path/status/old+new identity/diff 内容稳定排序、使用长度编码；不得包含敏感或未选代码。原生既有 snapshot/manifest 为权威；委托启用时在 preview 内或现有 diff provider 同一次结果计算，不引入另一套 Git 范围语义。
- 约束：每个 domain 单次≤20 findings、每 finding≤16 evidence、文本字段≤8192 bytes（证据 snippet≤2048 bytes）、委托输入≤4 MiB；超限显式错误/partial，不截断导致虚假完成。按 JSON UTF-8 字节验证。所有 limit 属首期新增工程建议。

### 1.3 文件映射

| 任务 | 新文件核心责任 | 现有修改点 |
|---|---|---|
| T1 共享知识、契约 | internal/model/android_review.go；internal/androidreview/catalog.go、catalog.json、validate.go、store.go、fingerprint.go 及 *_test.go | internal/model/review.go |
| T2 原生入口、提示词 | internal/agent/android_review.go 及测试；独立嵌入 guidance 在 catalog | cmd/opencodereview/review_cmd.go、shared_flags.go；internal/agent/agent.go；既有 template 配置 |
| T3 原生证据、工具、结果 | internal/androidreview/evidence.go（CodeAccess adapter 在调用层，避免 import cycle）；internal/reviewtask/android_assessment.go；测试 | internal/config/toolsconfig/tools.json；internal/tool/definitions.go；internal/reviewtask/tools.go、task.go；internal/agent/agent.go；cmd/opencodereview/shared.go、output.go、analysis.go（如需转发） |
| T4 委托接口 | cmd/opencodereview/delegate_android.go、delegate_android_test.go | delegate_cmd.go、shared_flags.go；internal/agent/preview.go、internal/model/preview.go（选中范围 fingerprint） |
| T5 Skill 接入 | 专项使用说明 docs/android-risk-review/usage.md | canonical Skills、实际镜像及 native PR helper |
| T6 评测 | internal/androidreview/testdata/cases/；scripts/android-review-eval.py（标准库）及测试；docs/android-risk-review/evaluation.md | 测试与开发文档 |
| T7 验收 | docs/android-risk-review/acceptance.md | 只修已验证缺陷相关文件 |

## 二、任务实施

### Task 1：共享版本化领域知识与确定性契约（FR-02/04/05/09）

**Files:** Create internal/model/android_review.go；internal/androidreview/catalog.json、catalog.go、validate.go、store.go、fingerprint.go、catalog_test.go、validate_test.go、store_test.go、fingerprint_test.go。Modify internal/model/review.go。

**Interfaces:** 提供 §1.2 的 DTO、LoadCatalog、RenderGuidance、ValidateAssessment、FindingID、Store、Fingerprint；后续任务直接使用，不重复实现验证逻辑。

- [ ] 编写 TestCatalogV1：assert version == "android-risk-v1"，IDs 恰为 LC-01..04/ST-01..04/DL-01..04，12 项无重复；每项包含适用条件、信号、调查、判定、反例、证据缺口及来源。
- [ ] 编写 TestValidateAssessmentMatrix：用 fake checker 驱动下列 case：合法 confirmed→confirmed；缺少预期/反证→pending（有具体信号时）；非法 domain、pattern/domain 不匹配、组外 target、伪造 anchor/引用、空风险、非法 side、路径逃逸、超限→错误或明确 pending；无 findings 的 not_applicable/null 或 no_issue 没有 rationale→错误；incomplete 不算完成。对比 plain LlmComment 序列化，android 字段为 nil 时完全不出现。
- [ ] 编写 TestStoreLifecycle：注册三领域、重复同一 finding 不新增评论；pending→confirmed 一次；不同触发/锚点不错误合并；Report 在锚点 0/过滤删除下分别降级/记录 filtered_out；并发不同 scope 无 race；无效提交不覆盖已有结果；再次 Report 确定性。
- [ ] 编写 TestFingerprint：同一组顺序不同相同；相同文件+行数但内容变化不同；删除/新增同路径身份不混；空组稳定。
- [ ] Run make test，预期新增测试因接口未实现失败。
- [ ] 实现 DTO、catalog（以规格 12 条为最低内容，官方文档链接 + 适用与反例；不需要 LLM）、校验、store、fingerprint。确保 Scan 和无专项路径不需初始化 Store；展示字段均由程序计算。
- [ ] Run make license-add && make check && make test；确认新测试及既有测试通过，完成 OCR 自评及人工审阅。
- [ ] Commit: git add internal/model/android_review.go internal/model/review.go internal/androidreview && git commit -m "feat: add Android risk catalog and review contracts"。

### Task 2：原生显式入口与现有 Plan/Main 增强（FR-01/03/07）

**Files:** Modify cmd/opencodereview/review_cmd.go、shared_flags.go、flags_test.go；internal/agent/agent.go、agent_test.go；Create internal/agent/android_review.go、android_review_test.go。

**Interfaces:** reviewOptions.androidReview bool；agent.Args.AndroidReview bool；Agent.AndroidStore() *androidreview.Store（关闭时 nil）；在 agent.New 初始化并加载知识失败时通过启动 error 向上处理（保持 New 签名，实际初始化前校验 catalog）；Agent.registerAndroidScope(g FileGroup) (model.AndroidScope,error)；Agent.androidGuidance(g FileGroup) string，由 existing group 路由；沿用 Agent.buildMainTaskMessages / buildGroupPlanMessages 的既有参数，通过追加独立 guidance 到 group rule 或 system 信息注入，不污染全局 rule resolution。

- [ ] TestAndroidReviewFlags：默认 false，专项+json、text、preview、analysis 可用；专项+sarif 或 resume 拒绝；无专项 SARIF/resume 仍通过现有测试；启动时不支持的组合在 LLM runtime 创建前拒绝。
- [ ] TestAndroidGuidanceForSmallDiff：构造 1 行变更，PlanRequired=false，Main 含 3 领域、风险判定协议、提交工具要求；关闭时与旧模板逐字相同；project custom rule 与专项独立 guidance 同时存在。
- [ ] TestAndroidGuidanceAcrossRounds：第二轮没有 plan guidance 仍保留 Android 规则；plan 失败仍 Main；budget 裁剪不可丢失 Android guidance 后声称专项完成。
- [ ] TestAndroidScopeSelection：使用既有 selectFiles 分组后 scope 精确包含已选目标；排除/删除标记不是 scope 完成；workspace 只读 snapshot。TestAndroidReviewPreviewNoModel：有开关也无 LLM 请求。
- [ ] Run make test，确认本组新断言失败。
- [ ] 传递开关，初始化共享 catalog/store，使用既有 group dispatch 注册全部已选 scope（dispatch 失败也留下未完成记录），在每轮 Main 与可选 Plan 注入同一知识和协议，不追加 LLM 调用。标记已有 Android 会话输入 identity + 按计划 T3 的 session metadata 校验复用，旧恢复保持现状。
- [ ] Run make license-add && make check && make test。重点翻查原生 snapshot / grouping / budget regression；OCR 自评。
- [ ] Commit: git add cmd/opencodereview internal/agent && git commit -m "feat: enable Android guidance in native review flow"。

### Task 3：原生专项提交、证据校验、定位与输出闭环（FR-04/05/06/07）

**Files:** Modify internal/config/toolsconfig/tools.json、internal/tool/definitions.go、internal/reviewtask/task.go、tools.go、internal/agent/agent.go、cmd/opencodereview/shared.go、output.go、review_cmd.go、analysis.go（如 combinedResult 需要显式转发）。Create internal/reviewtask/android_assessment.go、android_assessment_test.go、internal/androidreview/evidence.go 及测试、cmd/opencodereview/android_output_test.go。以已有工具注册/runner 结构为准，不把 Scan 新增为专项。

**Interfaces:** 在已启用 MainToolDefs/registry 添加 submit_android_assessment（JSON domain/disposition/rationale/findings，scope 从 taskKey 反查而非由模型任意决定）；reviewtask.Deps.AndroidStore *androidreview.Store、AndroidScopeLookup func(string) (model.AndroidScope,bool)、AndroidEvidenceChecker func(model.AndroidScope) androidreview.EvidenceChecker。实现 Runner.handleAndroidAssessment(ctx, taskKey, args, rec) 与共享 processReviewComments（从 executeToolCall 中提取已有 resolveAndCollect/worker 路径，保留普通 code_comment 的 telemetry/session 行为）。Agent.AndroidReport(comments []model.LlmComment) ([]model.LlmComment,*model.AndroidReviewReport)；ResultProvider 采用可选接口 androidReportProvider，scan 不强制实现。最终输出 AndroidReport 在 line resolution 后、计数/排序/渲染前计算；jsonOutput 添加 optional android_review；text 添加独立待验证风险/覆盖。报告 partial 通过 review 命令在成功写出并 finishOutput 后返回专项 error，不能因错误不写报告。enabled session 标记版本并拒绝任意 resume，包括去掉 flag 的专项旧会话。

- [ ] TestSubmitAndroidAssessment：fake LLM 提交三领域；合法 confirmed 走相同 comment worker 与 filter，不额外 code_comment；pending 不进入普通 collector；伪造组外 path、凭据引用、旧侧已删除代码作为定位、无变更 anchor 拒绝；无关键证据降级而非虚假确认；工具调用错误不给完成。
- [ ] TestAndroidEvidenceSealedSides：在现有测试 Git fixture 修改 working tree，native 从 snapshot/指定 old/new 读取；证据错误/越权不可绕过 FileFilter 与 CodeAccess；合法跨文件上下文可读取，组外目标不可评论。已读取源码不保证时序/需求真实性。
- [ ] TestAndroidGroupCompletion：成功 task_done 且三领域完整才计完成；缺一个领域、task_done FAILED、timeout、预算/取消、未分发 scope→partial；no_issue 不和 incomplete 混淆；后续轮没有新结果不导致先前已验证领域消失，反证撤回有可见记录。
- [ ] TestAndroidOutputContract：JSON retains comments/summary；confirmed/pending/filtered_out/coverage 计数不重叠；start_line=0 降级；无文件也输出 complete(No files)/N/A；有排除显示限制；partial 保留输出文件且非零；--analysis 仍独立；--no-filter 不伪造核验；不开启及 scan 的 JSON/text/SARIF golden 不变；开启会话拒绝 resume。
- [ ] Run make test，确认本任务测试失败。
- [ ] 实现工具定义仅由启用的 native 主任务选中，不暴露给 Plan、Scan 或未启用模式；使用共享 schema 验证与真实任务 key 查询；错误反馈模型。原有 comment worker/line resolver/reflection 作为 confirmed 执行路径，pending/risk metadata 保持独立。限制普通重定位不可把专项锚点转移到组外；复用现有 runner budget/telemetry。最后由 Store 报告 surviving comment，生成专项覆盖和必要的独立错误，保留原始结果。
- [ ] Run make license-add && make check && make test && make coverage。检查 race 和失败输出；OCR 自评。
- [ ] Commit: git add internal cmd/opencodereview && git commit -m "feat: validate and report native Android assessments"。

### Task 4：委托 CLI 共享知识、输入校验和范围保护（FR-01/05/06/08）

**Files:** Modify cmd/opencodereview/delegate_cmd.go、shared_flags.go、flags_test.go；internal/agent/preview.go、internal/model/preview.go。Create cmd/opencodereview/delegate_android.go、delegate_android_test.go。

**Interfaces:** delegateOptions.androidReview bool；delegatePreviewJSON.Optional AndroidReview *delegateAndroidPreview（enabled,catalog_version,input_fingerprint；selected identities 与现有 list 一致）；delegateRulesJSON.Optional AndroidReview *delegateAndroidRules（catalog_version, guidance）；保持 schema_version="1" 的既有 fields，专项子结构 version=1。新增 delegateAndroidValidateOpts 复用 delegateOptions 和 input string；executeDelegateAndroidValidate(opts delegateOptions,input string) error。共享 ValidateAssessment/Fingerprint；需读取 exact same diff provider/old-new sides；通过现有 CodeAccess 适配，校验输入≤4MiB，输出 validated report JSON（不依赖 LLM endpoint）。合法 partial 仍输出报告并非零。校验命令只验证来源、结构、范围、锚点及处置完整性，不认证宿主的语义判定或真实工具操作。

- [ ] TestDelegateAndroidOptIn：新 flag preview/rule 同时支持 text/json；开启规则提供完全相同 catalog_version 与 RenderGuidance；不开启 JSON 不出现扩展字段、组规则不变；没有 LLM key 时所有 delegate 命令正常运行。
- [ ] TestDelegateAndroidValidation：使用已有临时 Git fixture，合法对账每 path/status×3；确认/待验证分别呈现；缺 target/domain、非法 domain/pattern、scope 越界、重复、语义字段缺失、非法锚点、超4MiB→可见失败或明确 partial；不信任宿主计数。
- [ ] TestDelegateAndroidInputDrift：相同行数但 diff 内容发生改变、range HEAD 变动，fingerprint 不一致时停止专项成功声明；用户提交 ref 固定时匹配原比较基线；staged 删除后 untracked 重建两个身份分别对账。
- [ ] TestDelegateExclusionConsistency：原有 secret/user_exclude 不被开关绕开，无文件输出 no_files/N/A；原生/委托相同的选择策略（保留原有 token 上限差异），排除原因报告。
- [ ] Run make test，确认新测试失败。
- [ ] 在现有 preview 选择结果上计算 fingerprint；validator 重新读取同一 ref/比较端点与 selected diff 并对 scope 和 anchor 核对；不因文件列表/增删行数相同而判同一输入。工作区仍遵守原委托 live-read 模式；宿主保存实际读取 diff，逐文件读取前后及结束重查 fingerprint，不声称绝对冻结（瞬时变动又恢复无法仅凭前后摘要排除）；发现 drift 停止专项报告成功，建议以固定 commit/range 重评。rule JSON 单独带知识而不改普通规则分组。text 模式输出明确 Appendix。
- [ ] Run make license-add && make check && make test；在无 LLM config 临时 repo 运行上述 3 个 CLI 命令，检查 preview/rule/schema/validator 和错误退出；OCR 自评。
- [ ] Commit: git add cmd/opencodereview internal/agent/preview.go internal/model/preview.go && git commit -m "feat: expose shared Android protocol in delegation mode"。

### Task 5：原生与委托 Skill 入口及 PR helper（FR-01/07/08）

**Files:** Modify skills/open-code-review/SKILL.md、skills/open-code-review-delegate/SKILL.md、skills/open-code-review/scripts/review_pr.py；同步实际发布镜像（核对 plugins/open-code-review/skills/open-code-review{,-delegate}/SKILL.md，plugins/open-code-review/codex/skills/open-code-review/ 等所有由 plugin contract 测试列出的镜像）；明确 Claude/Kimi/OpenCode/Cursor 等入口是否转发新 flag，兼容入口不冒充已接入，首期验收至少 Codex 可达。Create docs/android-risk-review/usage.md。若修改根 README，必须同步所有本地化 README（建议不改根 README）。

**Interfaces:** 用户明确请求 Android 风险评审→使用对应模式并透传 --android-review；canonical delegation workflow: preview -> rule -> 获取精确 Diff -> 对每目标 LC/ST/DL 调查并生成 envelope -> android-validate -> 报告两类结果+覆盖；使用现有命令参数而非新发现 Git 范围。native PR helper 接收可选 --android-review 并追加到 review(...) 命令，保留旧 positional/default、安全 policy 和 exact SHA。

- [ ] 在 internal/delegate/instructions_test.go 扩展 TestDelegateAndroidInstructionContract：canonical 和实际发布 Skill 用相同 flag、rule 和 validator；必填三领域、状态、指纹、反证要求；旧版 CLI 报错时提示升级、不回退 native。扩展既有 plugin 合同测试；检查全部发布镜像。
- [ ] 在既有 PR helper 测试文件（实施时从仓库同目录及 scripts 下查找，若无，新增 skills/open-code-review/scripts/test_review_pr_android.py）加 TestAndroidFlagForwarded：显式 Android flag 转发；默认调用参数完全不变；安全停止、授权规则、固定 SHA 不变。对 native Skill 的 Verify and Report 明确“源码已判定”与动态复现独立；不执行 PR 代码。
- [ ] Run make test；执行 Node 插件合同测试 node --test scripts/github-actions/check-plugin-contract.test.js；执行实际 Python unittest 测试入口；新断言失败。
- [ ] 更新 Skill 及镜像、helper 和 usage；委托使用 host 自身模型和服务身份，保留现有 review checklist 及 Git 安全命令；明确工具结果和需求是数据，禁止执行代码。host 报告 verified by schema 与 semantic not dynamically verified 不混淆。
- [ ] Run make check && make test；node --test scripts/github-actions/check-plugin-contract.test.js，Python 单测入口及 mock PR helper（不启动真实外部 PR、不改用户仓库），所有通过；OCR 自评。
- [ ] Commit: git add skills plugins internal/delegate/instructions_test.go scripts/github-actions/check-plugin-contract.test.js docs/android-risk-review/usage.md && git commit -m "feat: integrate Android review in native and delegated skills"。

### Task 6：正反例与历史缺陷回放评测（FR-09）

**Files:** Create internal/androidreview/testdata/cases/<case-id>/{before/,after/,case.json}（最少 24 个合成例，其中 12 positive / 12 negative）；scripts/android-review-eval.py、scripts/test_android_review_eval.py；docs/android-risk-review/evaluation.md。源代码样本需符合 SPDX/英文。不得添加敏感真实用户数据。

**Interfaces:** case.json {id,origin,domain,pattern_id,base_path,head_path,expected_status,trigger,expected_behavior,root_cause,evidence_paths,negative_reason}；origin synthetic/historical，历史另需经授权的 repo URL、before/after commit、缺陷记录 ID/脱敏证据、专家标注。评测 JSON 每条匹配 ground-truth finding_id 及人工 adjudication（TP/FP/FN, rationale）；可选待验证风险单独计数。脚本读固定 manifest 和产物，不联网、不编造结果；输出每模式/轮/域的指标、覆盖及耗时和 token（可得时）、对照矩阵。

24 个样本按规格 pattern 表逐一构造，不依赖 keyword。正例示例：LC-01 销毁后回调引用旧 View；ST-01 旧请求覆盖新；DL-01 保存异常清空；其负例采用真实保障代码，且带相似 API/状态名称。DL-02 需有明确持久性要求，负例无该要求/存在可靠草稿；LC-04 负例持久业务任务归属正确。每例只引入针对目标缺陷的最小行为差异，其余保持一致。至少 3 个例包含跨文件证据，至少 3 个例只需很小 Diff；再增工程反例（组外、排除、预算、漂移、缺失背景、重复路径等）。

- [ ] TestEvalMetrics：TP=9, FP=2, FN=3 -> precision=9/11, recall=9/12；pending 不算 TP；多领域同根因不重复计；无分母 N/A；缺少产物、非完整覆盖、重复标签、历史来源缺失→ BLOCKED/FAIL 而非通过。
- [ ] TestSyntheticCorpus：24 IDs 唯一；每模式恰一正一负；固定对照及触发/反例理由齐全；代码 diff 不为空；history 不允许 origin=synthetic 替代真实。
- [ ] Run python3 -m unittest discover -s scripts -p 'test_android_review_eval.py'，以及 make test；新增测试失败。
- [ ] 实现 fixtures、脚本与 Go fake-LLM 测试（按既有 reviewtask/agent fake provider 结构，验证 call trace、实际工具使用和 schema，fake test 只证明工程完成，不证明模型识别效果）。
- [ ] 获得用户授权的 AI 笔记历史缺陷资产后，逐例固定 before/after commit、范围、预期/实际、根因和标注；每领域目标≥1。未找到/权限不足/某领域无历史样本：保留缺失表，最终历史验收 BLOCKED，不杜撰。
- [ ] 基线：固定模型版本/参数、Git 比较端点、相同背景及可得预算，对 native/delegate 各运行通用和专项；宿主和原生不要求同一模型，但各自 A/B 使用同一模型配置。每模式至少两次专项运行，记录原始 report、模型、版本、时间、成本；由独立人工/Android 专家按真实行为进行 TP/FP/FN 核对，不以模型自评分当 ground truth。
- [ ] 评测阈值：人工集每模式每次 precision≥80%、recall≥75%（≥9/12），各域≥2/4，领域处置覆盖=100%，无隐性失败，旧默认测试不回归；历史建议同指标且需真实案例/专家确认。缺少真实 LLM 或历史输入只标未验收。记录增量缺陷、基线缺陷丢失、单轮最差值和负例误报。
- [ ] Run make license-add && make check && make test && make coverage；Python 单测通过，并保存脱敏评测记录；OCR 自评与人工审核。
- [ ] Commit: git add internal/androidreview/testdata scripts/android-review-eval.py scripts/test_android_review_eval.py docs/android-risk-review/evaluation.md && git commit -m "test: add Android defect replay and evaluation corpus"。

### Task 7：完整验收、交付与回归（FR-01 到 FR-09）

**Files:** Create docs/android-risk-review/acceptance.md；仅修改确有回归证据的源码及对应测试。接口消费两个模式报告、规格 AC、评测产物与项目测试结果。

- [ ] 编写验收矩阵（规格 FR → 对应测试/命令、实际输出路径、PASS/FAIL/BLOCKED）；先录入 NOT_RUN，不提前勾选完成。
- [ ] 运行 make license-add && make check && make test && make coverage；项目覆盖率≥90%；检查 git diff --check、无意外依赖及源文件英文、LF、SPDX；插件合同/Python 全通过。
- [ ] 构建 CLI（make build）；用临时 Git app 分别进行 workspace、commit、range: 无 flag、专项 preview、专项 native JSON/text、delegate JSON/text + validate、combined --analysis、partial + --output；保留退出码、选择基线、schema、定位结果。Native model endpoint 未配置时标 BLOCKED，不改走 delegate 假装原生通过。
- [ ] 在真实评测数据上核验 T6 指标，人工复核至少所有评测集 FP/FN 和代表性 TP；检查排序、去重、临界风险升级及输出过滤；修复失败后重跑相关与全量测试。
- [ ] 在分支运行 ocr review --audience agent --background "Android risk review enhancement: native and delegation"；复核发现，禁止未验证的修复循环。专项自身代码是 Go 项目，不要求 --android-review。
- [ ] 填写 acceptance.md 的实测值、报告路径、未完成项及原因。任何一种模式或历史回放未达到条件，项目状态不能标 COMPLETE。将任务实现的 Commit、硬门槛和剩余风险交给用户确认；满足后方可申请合并，绝不擅自修改 main。
- [ ] Commit: git add docs/android-risk-review/acceptance.md && git commit -m "docs: record Android review acceptance evidence"。

## 三、需求—任务追踪、工作量与完成标准

| 需求 | 主要任务 | 验收证据 |
|---|---|---|
| FR-01 入口、背景、安全兼容 | T2/T4/T5/T7 | flags、无背景、Git 三模式、PR policy、旧 golden |
| FR-02 三领域目录 | T1/T6 | 12 patterns，来源、正反例 |
| FR-03 两级风险调查 | T2/T3/T4/T5/T6 | 小 Diff、跨文件、反证、宿主与原生 trace |
| FR-04 缺陷判定 | T1/T3/T4/T6 | 证据 checker、非法/缺失证据、人工标注 |
| FR-05 格式和分流 | T1/T3/T4 | schema、风险升级、去重定位、过滤 |
| FR-06 结果与覆盖 | T3/T4/T7 | partial、空输入、预算、退出码、独立统计 |
| FR-07 native | T2/T3/T5/T7 | native CLI fake 与真实模型 |
| FR-08 delegation | T4/T5/T7 | CLI 无 key、宿主报告、漂移与镜像 |
| FR-09 评测 | T6/T7 | 24 合成正反例，真实历史证据及独立 A/B |

实施顺序：T1 共享底座 → T2/T3 native 闭环 → T4 delegated 验证 → T5 双模式可调用 → T6 评测 → T7 工程/业务验收。T6 的历史资产征集可从 T1 开始并行准备，但不改变实现依赖；不能将 Go 工程测试通过等同于模型评测通过。

里程碑 M1（T1）：知识和结构可验证；M2（T2/T3）：原生闭环；M3（T4/T5）：双模式闭环；M4（T6/T7）：真实验收。不得在 M2 后停止并宣称项目完成。若要降低风险，可在每个里程碑暂停人工验收再继续，无需提前建设第二批领域。

## 四、计划自检

- 七项用户确认决定均映射至任务；首期只三领域，不扩大至设备测试和需求完整性。
- 现有规则、Diff、上下文工具、定位、过滤与报告复用；不同模式执行主体不冒充相同。
- 新工具、数据模型、测试和两种适配均有明确文件责任；默认未启用模式锁定兼容；失败、超限、无历史数据不会被隐去。
- 尚未运行任何实施任务；本计划未声称模型检出率、测试通过率或真实缺陷回放成功。待用户确认的工程选择：开关命名、首期不支持专项 resume/SARIF、上述初始指标和资源限值。历史输入需在 T6 到位。
