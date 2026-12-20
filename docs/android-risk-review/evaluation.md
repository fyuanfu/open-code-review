# T6 Android 专项评测 Harness

## 范围和当前证据

24 个合成源码样本，12 个风险模式各一正一负；历史缺陷清单目前为空，用户确认先建设 Harness。合成样本是源码级、可独立构造 Git Diff 的小型场景，不是完整可安装 Android 应用；并未编译 Kotlin、运行设备或独立专家确认语义标准答案。Go/Python/CLI 工程测试不代表模型效果通过。真实 Native 模型、宿主模型执行和人工判定均尚未完成。

每对样本共用 before，after 仅引入相关变更，部分场景包含独立文件中的契约。风险标签、正反例说明及根因位于 case.json，在送给被评测 Agent 的独立仓库之外。背景仅传递业务要求，不能传递触发步骤或 ground truth。评测集作者和独立判定专家必须分开，使用盲化、随机任务顺序、新会话，不允许读取原始 corpus 或上轮结果。调优后另建保留集，不能将调优集成绩当独立验收。

## 1. 运行资产检查及准备

```bash
python3 scripts/android-review-eval.py check-corpus
python3 scripts/android-review-eval.py materialize lc-01-positive /tmp/review-017
# 输出实际 base/head SHA、业务 background、expected_paths、input_hash
python3 -m unittest discover -s scripts -p test_android_review_eval.py
OCR_EVAL_BIN="$PWD/dist/opencodereview" python3 -m unittest discover -s scripts -p test_android_review_eval.py
```

materialize 仅创建新的独立 Git 仓库，不执行源码、不修改已有目录。使用中性目录名、私有保存 case 与随机顺序映射；Agent 只能访问中性仓库、需求 background、固定 SHA 和正常工具，不能访问映射、评测项目或评分文件。相同材料构建固定 Git 提交。测试前须人工审核合成标签是否准确，记录审核者与修订；未审核不能宣称业务验收。

## 2. 执行对照实验

每个样本 Native/Delegation × baseline/specialist × 2 轮，共 192 次；建议先选 6 样本（每域一个正反例）检查执行协议，再运行全部。两组相同模型、版本、温度、预算、需求背景、待评 SHA、OCR 版本、普通规则和文件范围；只有 Android 开关不同。固定配置摘要 config_hash（不包含 token、endpoint 或秘密；排除 Android 开关本身）。每轮独立会话，输出与命令日志保存在评审仓库外。

Native：

```bash
ocr review --repo /tmp/review-017 --from BASE --to HEAD --format json -b "$BACKGROUND" --output /tmp/run.json
ocr review --repo /tmp/review-017 --from BASE --to HEAD --format json -b "$BACKGROUND" --android-review --output /tmp/run.json
```

实际使用不同输出路径；不得覆盖。若原生模型连接失败记 BLOCKED；不得用 fixture 模型或者委托模式替代。

Delegation：使用已发布镜像的 Skill，执行同一固定范围。两组均保留原始 preview 与普通评审清单；专项组使用 android-validate，保留原始校验结果。宿主最终 JSON 是 wrapper：comments 为通用评论加上原样保留的校验后 Android 评论，android_review 为原样校验结果；reviewable_files 和 reviewed_files 为路径字符串数组，skipped_files 为缺失项数组。专项评论及 android_review 必须与独立保存的校验结果一致。preview 的 --from/--to 应传实际 SHA。无结果、不完整、跳过、输入漂移不得当作成功。当前评分工具不自动调度真实模型，也不能独立验证宿主是否诚实执行；实验执行者须提供原始记录。

## 3. 录入评测结果

runs.json 是 JSON 数组，每项字段：

- case_id, mode (native/delegate), arm (baseline/specialist), round (1/2)
- execution_kind=real_model, exit_code, model, model_version, ocr_revision, config_hash (64 hex), session_id（全局唯一）
- base, head（完整提交 SHA）、input_hash（materialize 或历史导入生成）、elapsed_seconds、tokens（可选）
- report, report_sha256（产物根目录内相对路径、SHA-256）
- adjudication, adjudication_sha256（独立专家判定文件及摘要）
- delegate 还需 preview, preview_sha256；specialist 还需 validation, validation_sha256。原生直接使用 OCR 原始 JSON，包括实际 manifest 与 session ID。

所有输出和记录保存在独立目录。adjudication 示例（结构示例，不是测量数据）：

```json
{
  "reviewer": "independent reviewer identifier",
  "independent": true,
  "report_sha256": "actual report hash",
  "labels": [
    {
      "candidate_id": "comment:0",
      "verdict": "TP",
      "finding_id": "lc-01-positive-defect",
      "rationale": "The callback retains the destroyed view, and the trigger reaches that path."
    }
  ]
}
```

每条原始 comments 使用 comment:0 等 ID；android_review.pending_risks 使用 pending:0 等 ID（均零起始）。判定者依据实际触发、预期/实际、根因、来源证据标注：TP 为真实目标缺陷，FP 为误报，DUPLICATE 为已匹配 TP 的同根因重复发现，OUT_OF_SCOPE 为明确有理由的非目标真实问题，PENDING 只可用于待验证风险（可选 finding_id 用于关联风险候选）。不能将 pending 升级为 TP；未匹配 ground truth 自动 FN。负例发现其他真实问题须人工记录，不可为了减少误报随意标 OUT_OF_SCOPE。必须对全部候选判定，未完成判定不计为成功。

```bash
python3 scripts/android-review-eval.py score --runs /tmp/runs.json \
  --history internal/androidreview/testdata/history/manifest.json \
  --artifacts /tmp/eval-artifacts --output /tmp/evaluation.json
```

脚本离线检查产物哈希、重建合成 SHA、A/B 配置一致性、原生会话和覆盖、委托 preview 与 validator、三个领域处置、独立判定及重复记录。输入不存在、无历史、未执行或缺结果会阻塞；非法记录、执行失败、完整专项组指标未达标为 FAIL。BLOCKED/FAIL 退出 1，非法全局输入退出 2。输出按模式、组、轮、来源、领域统计，列出每例增量 TP 与丢失 TP；不合并两轮掩盖失败。合成验收每模式每轮 precision>=80%、recall>=75%、每域 TP>=2、完整覆盖；历史要求各域至少一个真实案例、精确率>=80%/召回率>=75%且独立专家确认。零分母 N/A（JSON null）。成本记录但无未验证上限。

## 4. 历史缺陷导入

用户提供授权仓库及实际引入缺陷的 before/after SHA、修复 SHA、缺陷记录及脱敏证据。不要评审修复 Diff 代替引入缺陷的 Diff。history/manifest.json 每项复用 case 字段（id、origin=historical、pattern_id、domain、background、expected_status=confirmed_defect、finding_id、trigger、expected_behavior、actual_behavior、root_cause、evidence_paths），另含 repo_url、defect_record_id、sanitized_evidence、expert、authorized=true、expert_verified=true、before_commit、after_commit、fix_commit、expected_paths。必须由有权限人员核对真实来源和因果，不能把合成数据写成历史数据。

使用 `python3 scripts/android-review-eval.py check-history internal/androidreview/testdata/history/manifest.json` 检查导入契约、输出输入摘要和缺失领域（缺失时非零退出）。

导入清单仅保存脱敏记录，不提交产品数据或凭据。脚本不联网、不抓取历史源码；执行者从获授权的仓库检出固定 SHA，独立核验变更和修复。历史 input_hash 为 SHA-256 UTF-8 编码的 Python json.dumps([repo_url,before_commit,after_commit,background],sort_keys=True)；评测工具会重算。

| 领域 | 历史样本 |
|---|---|
| lifecycle | BLOCKED: 待提供 |
| state_consistency | BLOCKED: 待提供 |
| data_loss | BLOCKED: 待提供 |

## 5. 后续阶段

独立专家确认样本，然后真实模型试跑、全量 A/B、逐条判定。归因信号遗漏、上下文不足、调查缺口、反证遗漏、错误判定或结果过滤，再改进规则/调查，使用独立保留集回归。T6.5-T6.7 与 T7 不因 Harness 可运行而自动完成。
