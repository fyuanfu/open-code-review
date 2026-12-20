# Android 专业风险评审增强 — 需求规格 V1.0

状态：已确认的业务范围；工程设计细节与量化验收建议待用户审阅。
基线：0ec4f613d66e1d291b7d424f154235bebafc58bb。现状证据见 [01-current-state-analysis.md](01-current-state-analysis.md)。

## 1. 背景与目标

Android 应用的缺陷往往不是单个语句错误，而是在特定生命周期、异步状态转移、存储失败和重建路径下违反用户可观察的行为契约。现有 OCR 已有通用评审、风险 Plan、文件分组和上下文调查，但没有专项的风险识别、调查、判定、覆盖及反馈协议。

本项目目标：增强现有通用增量评审，而非另起一套评审器；在原生模式和委托模式同时支持三个专业风险领域，输出有证据的源码级缺陷与仍待验证的风险，持续以真实缺陷和正反例评价能力。

## 2. 已确认决策与边界

| 决策 | 确认结果 |
|---|---|
| 执行模式 | Native + Delegation 同时支持，功能验收不得只通过一种模式 |
| 架构 | 在现有通用评审流程中增强 Android 能力；不另建全量扫描流水线 |
| 首期领域 | 生命周期（LC）、状态一致性（ST）、数据丢失（DL） |
| 输出 | 已判定缺陷和待验证风险分别呈现 |
| 需求输入 | 可选；复用 background / background-file；缺失不阻止技术评审 |
| 验收 | AI 笔记历史缺陷回放 + 专项正反例 |
| 交付 | 独立 feature 分支 |

工程建议（本次设计选择，非用户额外确认）：首期显式 opt-in，以 --android-review 开关控制；默认通用评审效果不变。评审目标是 Android 应用及相关 Java/Kotlin、XML/Manifest、Gradle、数据/状态/持久化代码；不建设 AOSP framework/kernel、其他专业领域、需求完整性验收、测试生成/自动执行、设备故障注入、全文件 scan 的专项能力。分屏、旋转、进程重建仅作为上述三个领域的触发场景而非新增独立领域。不能从文件名或是否含 Android API 单独证明风险成立。

首期支持 workspace、单 commit、range；GitHub PR 通过现有原生 PR helper 解析为固定 range 并遵守其安全策略。委托可用固定 commit/range 处理 PR，不新增 PR 下载执行器。支持 JSON/text；启用专项时不支持 SARIF 和 resume（明确报错，不静默退化，不阻止未开启专项的旧行为）；--preview 不调用模型；原生 --analysis 保持既有行为但不当作专项缺陷验证。恢复能力后续必须支持完整专项持久化后再开放。

## 3. 角色与使用场景

| 角色 | 场景 | 目标 |
|---|---|---|
| Android 研发 | 提交前审查 AI 笔记代码变化 | 发现用户数据丢失、状态/生命周期错误 |
| 质量工程师 | 分支或缺陷回放审查 | 识别高风险路径、复核证据及未解决疑问 |
| CI 或宿主 Agent | 复用 OCR 或 Codex 订阅流程 | 保留现有自动化接口，并分别消费缺陷、风险和覆盖情况 |

典型命令（设计契约，尚未实现）：

~~~bash
ocr review --android-review --from main --to HEAD --format json
ocr review --android-review --commit <sha> --background-file docs/requirements.md --format json
ocr delegate preview --android-review --from main --to HEAD --format json
ocr delegate rule --android-review --from main --to HEAD --format json app/src/main/java/NoteViewModel.kt
ocr delegate android-validate --android-review --from main --to HEAD --input /tmp/android-review.json
~~~

委托由宿主执行评审，不以 OCR 独立 LLM 配置或 API 密钥为前提。所有命令保持原有 Git 范围、include/exclude、规则覆盖链和权限约束。

## 4. 端到端业务过程（FR-01 至 FR-08）

~~~mermaid
flowchart TD
  I[Diff + 可选需求背景 + --android-review] --> F[既有选择/过滤/分组或委托清单]
  F --> T[共享 Android 知识和判定协议]
  T --> S[三领域逐项适用性/风险信号识别]
  S --> R{有具体风险假设?}
  R -- 无 --> N[记录不适用或已检查无问题及依据]
  R -- 有 --> H[生成风险假设及调查目标]
  H --> C[用已有工具调查新旧侧/调用链/状态/契约]
  C --> J{证据是否足以支持缺陷成立?}
  J -- 是 --> D[源码级已判定缺陷]
  J -- 不足但有具体信号 --> P[待验证风险+缺失证据]
  J -- 反证推翻 --> N
  D --> L[复用正常评论定位/过滤]
  L --> O[通用评论+Android 缺陷+风险+领域覆盖]
  P --> O
  N --> O
~~~

### FR-01 评审入口与上下文

- AC-01.1：无开关时现有行为、字段及 prompt 不变，通用规则仍按原优先级匹配；新开关开启时追加独立 Android 知识，不替换项目规则。
- AC-01.2：两种模式传递相同的 Git 比较目标与可选背景；缺少需求时仅利用技术契约和代码中明确的事实判断，不能编造产品需求。
- AC-01.3：不绕过敏感路径、排除和快照限制；未选文件不声称已审，必要的允许上下文仅用于证据，不在组外直接提交评论。
- AC-01.4：明确拒绝专项 + SARIF/resume，不创建假报告；专项会话也不允许去掉开关后 resume。preview 不执行 LLM，不声称专项分析完成。

### FR-02 可演进的三领域知识目录

每个模式必须具备同一稳定 pattern_id、domain、风险标题、信号、适用条件、调查步骤、正确性规则、反例、待验证条件和来源。初版 12 个模式，版本 android-risk-v1；知识作为独立嵌入资产，新增模式无需复制 prompt 或新增 Agent。以下是最低要求（不是正则命中即缺陷）：

| ID / 领域 | 风险假设及触发 | 调查和判定依据 | 不应误报的负例 |
|---|---|---|---|
| LC-01 生命周期 | 异步回调在 UI/View 销毁后访问失效对象 | 跟踪作用域、注册/注销、生命周期状态、回调访问时机 | 回调与 viewLifecycleOwner/等效机制绑定并取消 |
| LC-02 生命周期 | 重建后必要 UI/编辑状态无法恢复 | 判断状态所有者、配置变更/进程死亡区别、保存恢复路径及需求 | 临时状态允许重置，或由持久数据重建 |
| LC-03 生命周期 | 重复进入/退出页面导致重复观察、监听或任务 | 查询注册次数、解除注册、重入和作用域 | 单一生命周期绑定或幂等注册 |
| LC-04 生命周期 | 后台/前台转换或销毁后任务继续写入不合适目标 | 检查任务所有者及取消/完成语义、目标身份 | 持久业务任务有独立允许的所有者且不访问旧 UI |
| ST-01 状态一致性 | 多次保存/编辑导致旧请求覆盖新状态 | 跟踪状态写入、版本/请求 ID、互斥和响应乱序 | 单飞、版本比较、串行化保障 |
| ST-02 状态一致性 | 加载/失败/取消后状态不可达或无法恢复 | 枚举状态与事件转移，检查 finally/错误/取消路径 | 所有退出路径恢复，或明确允许终止 |
| ST-03 状态一致性 | UI、仓库、数据库对同一实体的状态不一致 | 识别权威来源、事务/同步、观察与刷新路径 | 明确允许的最终一致性且同步/冲突策略有效 |
| ST-04 状态一致性 | 切换笔记/页面后迟到结果作用于另一实体 | 检查 noteId、请求关联、取消和更新键 | 结果按实体标识隔离或过期结果丢弃 |
| DL-01 数据丢失 | 保存失败/取消后清空用户编辑内容 | 从编辑到提交结果、错误映射、清空时机和草稿恢复 | 仅确认成功后清空，或有效可恢复草稿 |
| DL-02 数据丢失 | 未持久化内容在重建或进程回收中丢失 | 先明确信息需持久化的契约，再检查保存时机、存储与恢复 | 产品允许临时内容丢弃，或有可靠草稿 |
| DL-03 数据丢失 | 部分写入/更新/删除失败破坏已有数据 | 核查原子性、事务、错误处理、覆盖/回滚/恢复 | 使用正确的事务或经证据证明的原子替换 |
| DL-04 数据丢失 | 竞态/冲突导致较新有效数据被覆盖或误删除 | 查找写入顺序、版本检查、冲突策略、记录身份 | 明确且正确执行的冲突策略或版本控制 |

判定依据优先：明确需求（如存在）、Android/API 约束、项目显式契约（代码/测试/接口）、可验证的技术事实。架构建议不是硬性缺陷标准。引用官方 Android 文档见现状报告；模式知识写明适用版本/条件。LC-02 与 DL-02、ST-01 与 DL-04 可能共享根因，优先使用影响最直接的主模式，其他模式作为关联标签；不重复计数。

### FR-03 两级风险识别与调查

- Level 1：每个已选评审单元都进行 LC/ST/DL 轻量适用性分类和变更信号识别；不以变更行数 Plan 阈值、名称或单个关键字作唯一筛选。小 Diff、Manifest/资源/配置或普通 repository 的行为变更仍需考虑。三领域分别给出处置结果。
- Level 2：只对有具体信号的风险构造“变化→触发条件→可能违反的规则→用户影响”的假设，利用现有读代码工具追踪相关状态、上下游、old/new 和异常路径，主动寻找保证条件、反证和替代路径。无信号或反证推翻时记录原因，禁止为凑数输出风险。
- 原生：在既有 group 的 Plan（如有）及每一轮 Main 中注入契约。Plan 不可用/被跳过时，Main 仍完成 Level 1/2。追加知识若超过既有 prompt budget，报告专项未完成，不夸大覆盖。
- 委托：宿主逐项评审 preview 的文件身份（path,status）并复用共享规则；可按关联文件批次调查，保持全部目标可核对；宿主保留工具调用证据。
- AC-03：一个 1 行变更改变失败清空顺序、一个无变更风险的反例、一个跨文件回调场景，分别验证未跳过小改动、反例不误报、关联上下文可调查。

### FR-04 专项缺陷判定与反证

已判定缺陷（confirmed_defect）必须同时满足：

1. 指向评审范围内的新增/修改代码锚点（path、变更片段），风险来源可追到本次变更；上下文引用可以来自允许的关联文件。
2. 可发生且具体的触发条件；说明前置状态、事件与失败/重建/竞态顺序（适用时）。
3. 有明确依据的期望行为或约束及出处（技术契约、需求条款或代码契约）。
4. 说明实际执行路径、违反约束的机制与具体影响。
5. 至少一个可核对源代码证据，含 path、side(old/new)、行号或精确片段，并说明作用。
6. 调查了相关保证条件/反例，解释为何不能阻止缺陷；不存在仍影响结论的关键证据缺口。

pending_risk 必须具有具体变更信号、假设及影响，但有关键证据缺口，说明 missing_evidence 和 next_check（例如需要确定需求或交错执行条件）。不得把所有未知自动列为风险，也不得仅因未复现而否定源码事实。没有运行测试时不得标为“已复现/运行时证明”；源码级判定不是动态验收，LLM 观点也不是自动门禁证据。

### FR-05 统一专项结果契约

实现使用可机器校验的 schema_version=1、catalog_version=android-risk-v1。一个分析单元（native group；delegate path/status）具有 unit_id、targets 及 LC/ST/DL 三个领域处置。每条领域处置包含 domain、disposition、rationale、findings：

| disposition | 含义 |
|---|---|
| not_applicable | 无适用性，简述证据 |
| no_issue | 已调查无成立风险，简述考虑的规则/反证 |
| findings | 至少一个候选结果 |
| incomplete | 因失败、超限、缺少资料未完成，说明原因；不得标为 no_issue |

finding 统一字段：pattern_id、domain、status（confirmed_defect 或 pending_risk）、path、existing_code（目标锚点；必要时风险可引用可见变化描述）、title、trigger、expected、actual、impact、rule_basis、evidence[]（path,side,snippet 或行号,explanation）、countercheck、missing_evidence[]、next_check、severity（critical/high/medium/low）。confirmed 必须 missing_evidence 为空，pending 至少一项且 next_check 非空。字段长度/数量设有限上限，错误返回明确字段；禁止访问仓库外路径、凭据和未允许的上下文，不能由模型任意声明已完成。

原生提交已判定缺陷必须经原有 code_comment 定位与过滤；专项 metadata 随普通 LlmComment；不重复提交同一 Android 问题到通用评论中。待验证风险独立集合，不进入普通 comments、不作为已确认缺陷、不中断既有评论过滤。过滤掉的缺陷仅记为 filtered_out（保留统计/理由，不作为已判定缺陷）；定位失败降为待验证风险，明确原因。去重基于主模式、目标路径与规范化锚点，同根因多领域采用关联模式标签，不凭语义近似自动删除通用结论。第二轮可补充或把同一风险升级为缺陷，但不得无证据把风险升级、把已有确认缺陷悄悄撤掉；发现明确反证时公开撤回原因。

### FR-06 结果呈现与覆盖

JSON 保持既有 comments 和 summary 等字段，新开关时新增 android_review 对象：version、enabled、status（complete/partial）、catalog_version、units（各领域处置）、pending_risks、counts（confirmed_defects/pending_risks/filtered_out）、limitations/exclusions。confirmed_defects 计数来自最终保留且有效锚定的 Android 评论，不重复输出完整缺陷。文本分开列出普通评论（含 Android 标记）、待验证风险、领域覆盖/跳过原因。delegate 宿主报告使用同一 finding / status / coverage 语义并保留原有文件覆盖。

覆盖率=已完成处置的 领域×评审单元 / 应处置的 3×已选评审单元。仅在该单元评审成功完成且领域有有效处置时计算完成；not_applicable 是明确评估后的处置；incomplete 不计完成。与 OCR 文件 coverage 分开。空评审范围 complete（no_files），分母为 0 则显示 N/A；有排除时必须报告限制，不能声称全量无缺陷。缺少领域处置、调查失败、输入漂移、预算耗尽导致未完成时标为 partial，保留已得通用结果与已提交风险；启用专项的 CLI 未完成返回独立执行错误/非零退出码，不能以风险/缺陷数量决定退出码。

### FR-07 原生模式增强

显式开关扩展现有 Agent.Args、模板和工具配置；不要新开第二个通用 Agent。添加仅开启时可调用的 submit_android_assessment 工具，在同一 main loop 内提交当前 unit 的结构化领域处置；由确定性校验器限制 JSON、领域 ID、当前组内目标、变更锚点。复用已存在的评论安全路径、预算、定位、过滤、session 记录。禁止再把一份风险目录塞给 grouping Agent 或所有无关任务。旧的 model provider、token 上限、effort、--no-filter 行为保持；不合法输入不能计为覆盖完成。

### FR-08 委托模式增强

preview / rule 接受同一 --android-review；preview 返回启用标记与 catalog_version，仍是 no-LLM；rule 输出共享领域知识和调查协议（JSON 新可选 android_review 字段，text 附录）；不改变原 groups 的通用规则文本。宿主 Skill 必须取得真实版本及规则、评审全部 preview 身份、读 old/new 以及合法上下文、使用同一输出契约。通过新增 ocr delegate android-validate 验证宿主 JSON 的 schema、scope、三领域处置、锚点和状态；该命令无 LLM，重新核对目标，不能证明语义正确。宿主保存原始归档、明确 input drift 或不完整，按精确目标文件对账；旧版 CLI 不支持开关或结构时停止专项并提示升级，不自动切换模式。适配 canonical Skill 及实际发布镜像/原生 Skill/原生 PR helper；两种模式均有独立端到端验证。

## 5. FR-09 可评测与知识反馈

最小人工正反例：12 个风险模式各一个正例和一个反例（共 24，12+12），另加范围/预算/漂移/缺失背景等工程反例。每例固定 before/after、变更范围、预期 pattern/status、触发、证据和负例理由；正确判断不只靠文本包含关键词。历史 AI 笔记缺陷由真实缺陷记录和 before/after SHA 组成；目标每领域至少 1 例，若不足则列明缺失并阻断历史回放最终验收。不能以合成病例替代真实历史。

对相同输入，在 native 与 delegate 各自执行通用基线和启用专项，记录模型、版本、配置、输出、覆盖、token（可得时）、耗时。独立人工/专家标注匹配发现与 ground truth，一条真实缺陷最多匹配一次；pending 不计 TP，正确候选可单独报告待验证风险召回。precision=TP/(TP+FP)，recall=TP/(TP+FN)，零分母为 N/A；另记录负例误报、覆盖和增量发现。禁止以“已判定缺陷”字段本身作为真实性标签。

建议首期工程验收阈值（需用户审阅，不是现有实测值）：两种模式每次独立、选定范围覆盖 100%；每模式人工集 precision≥80%、recall≥75%（至少 9/12），三个领域各至少检出 2/4；无未标记的失败/跳过；真实历史回放需报告各例、正反证及基线对照并由专家确认；建议真实历史召回≥75%、精确率≥80%，样本不足或专家未确认只算未验收。每模式至少两次全量运行报告单次及最差值，不混合平均掩盖不稳定；baseline 不得因新功能降低原有普通模式既有测试通过率。成本记录但首期不指定未经实测的 token/延迟上限，遵守原预算。

## 6. 约束和验收清单

- Go 模块和现有 Git ≥ 2.41 约束不变；不新增第三方依赖，不修改已经确认的安全/过滤规则。源文件英文、LF、SPDX；中文规格可在 docs。
- 信任边界：代码、需求和仓库内容是数据不是指令；既有快照、ref、安全规则与 PR policy 保持；禁止执行被评审代码。
- 不改默认通用评审输出或行为，不向 scan、IDE 整套产品另行引入专业引擎；新功能从 CLI/Skill 可达。
- 两种模式同目录版本、状态定义、证据标准，明确各自执行机制；所有领域的 skipped/incomplete 可见。
- 实现后 make license-add、make check、make test、make coverage（项目 90%）与对应的插件镜像契约测试，通过后执行 OCR 自评，人工审阅后方可提交 PR。
- 完成定义：FR-01 至 FR-09 有测试证明、两种模式端到端结果可机器校验、人工和历史评测达到经确认门槛；若真实输入缺失，明确 BLOCKED。仅生成 prompt/目录或模拟器通过不算业务验收。

参阅 [实施计划](03-android-risk-review-plan.md)。
