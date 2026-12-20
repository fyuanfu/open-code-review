# Android 专项代码评审使用说明

适用版本：包含 `feature/android-risk-review` 的开发构建；不是已经发布的 npm 正式版本。

## 1. 入口选择

| 模式 | 模型执行者 | 使用方式 |
| --- | --- | --- |
| 原生 Native | OCR 配置的模型 | `ocr review --android-review --format json` |
| 委托 Delegation | 当前宿主 Coding Agent | `open-code-review-delegate` Skill 或下方三个 CLI 命令 |

两种模式共享原有评审文件选择策略、12 个 Android 风险模式、三个领域及专项证据契约。原生受既有 Token/执行预算限制；委托由宿主执行调查，不启动 OCR 模型。默认不开启专项检查。不是仅评审 Kotlin/Java 文件，也不额外将排除文件纳入评审。

## 2. 原生模式

```bash
ocr review --from main --to feature --android-review --format json
ocr review --commit abc123 --android-review --format json -B /path/to/requirements.md
ocr review --android-review --format json
```

分别为分支、单提交和工作区。需求规格可选，作为业务判定依据而非可执行指令。原生模式需先配置模型；专项不支持 SARIF、resume。PR helper：

```bash
python3 skills/open-code-review/scripts/review_pr.py 42 --android-review
```

PR 继续使用原有 GitHub 授权/隔离策略和固定 SHA；不会因专项而运行 PR 代码、改变安全策略或者自动修复。

## 3. 委托模式

以固定提交对比为例，以下 BASE、HEAD 是实际提交 SHA，而不是分支变量名。结果文件及评审过程保存的 diff 应位于被评审仓库外。

```bash
ocr delegate preview --from BASE --to HEAD --android-review --format json
ocr delegate rule --from BASE --to HEAD --android-review --format json app/src/main/Editor.kt
ocr delegate android-validate --from BASE --to HEAD --android-review --format json --input /tmp/android-result.json
```

三个命令使用相同 repo、ref、exclude、rule、可选背景参数。第一步给出 selected path/status、unit_id、catalog_version、input_fingerprint 和解析的 base/head。第二步附带同一风险目录的完整指导；普通规则分组不变。宿主获取真实 Diff 与 old/new 代码，落实所有单元的生命周期（lifecycle）、状态一致性（state_consistency）、数据丢失（data_loss）调查，搜索反例，再按最终结论生成输入 JSON。

一个仅作结构示例（不能直接原样用于真实评审）的 envelope：

```json
{
  "schema_version": 1,
  "catalog_version": "android-risk-v1",
  "input_fingerprint": "复制实际 preview",
  "units": [
    {
      "scope": {
        "unit_id": "复制实际 preview",
        "targets": [{"path": "app/src/main/Editor.kt", "status": "modified"}]
      },
      "completed": false,
      "reason": "尚未读取所有领域所需上下文"
    }
  ],
  "assessments": [
    {
      "unit_id": "复制实际 preview",
      "domain": "lifecycle",
      "disposition": "incomplete",
      "rationale": "尚未建立回调与 UI owner 的关系",
      "findings": []
    }
  ]
}
```

每个选中单元须提供三个领域的独立 assessment；合法处置为 findings/no_issue/not_applicable/incomplete。完整评审须同时提供 completed=true 和三个完整处置。存在发现时按 `internal/model/android_review.go` 的字段填写。已判定缺陷必须具备触发、实际/预期、判定规则、反证、影响及可核对的源码证据；待验证风险必须提供缺失证据和下一步检查。校验器重新计算范围、发现 ID、计数、定位和结果，不采用宿主自报的覆盖数。输入最大 4 MiB；每个领域只能提交一次最终处置。JSON schema 或证据错误、指纹不匹配直接失败；合法但未完成的输入输出 partial 报告并返回非零。

工作区仍是 live-read：应在实际读取前后重复 preview、保存实际证据，结束时校验。指纹覆盖所选代码补丁、比较端点、背景及实际解析的普通规则，不能证明瞬时改动后恢复、未选上下文持续不变或宿主确实执行了每个检查。优先使用固定提交；一旦发生漂移，重新评审而非替换指纹。

## 4. 报告解读

| 内容 | 含义 |
| --- | --- |
| comments 中的 android 字段 | 通过契约且具有有效新侧定位的已判定缺陷；并非动态复现 |
| android_review.pending_risks | 源码锚点存在，但尚缺充分判定证据的风险 |
| android_review.units / counts | 每选中单元×3 的报告；与原通用文件覆盖分开 |
| android_review.status=partial | 有未完成的调查；不应宣称通过 |
| limitations 中 no_files | 无可评审文件，不适用；不是应用无风险 |

普通问题仍沿原有流程处理；专项待验证风险不混入缺陷评论。委托校验通过仅说明结构、范围、来源引用、定位及处置覆盖满足契约，不独立认证语义结论。

## 5. 发布入口及兼容性

canonical Skills 及其插件目录、Codex 插件目录镜像已接入；native PR helper 三份镜像一致。Codex 直接使用已安装的新 Skill 和支持专项的 OCR 构建即可执行。独立 Claude Code/Kimi slash commands、其它客户端的专用命令和 IDE 图形入口未专门改造/验证；如果调用的是已同步 Skill，则按该 Skill 操作。旧版 OCR 不支持新 flag 或校验命令时应停止并升级，不能降级到通用评审后宣称专项完成。实际安装渠道发布、真实模型双模式语义评测和 AI 笔记历史回放仍需后续验收。
