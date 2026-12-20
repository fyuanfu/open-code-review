# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

import importlib.util
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("android_eval", ROOT / "scripts/android-review-eval.py")
ev = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(ev)


class EvaluationTest(unittest.TestCase):
    def test_corpus(self):
        cases = ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")
        self.assertEqual(len(cases), 24)
        self.assertEqual(len({c["pattern_id"] for c in cases}), 12)
        self.assertEqual(sum(c["expected_status"] == "confirmed_defect" for c in cases), 12)
        self.assertGreaterEqual(sum(len(c["evidence_paths"]) > 1 for c in cases), 3)

    def test_metrics(self):
        result = ev.metrics(9, 2, 3)
        self.assertAlmostEqual(result["precision"], 9/11)
        self.assertAlmostEqual(result["recall"], 9/12)
        self.assertIsNone(ev.metrics(0, 0, 0)["precision"])

    def test_missing_results_block(self):
        cases = ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")
        result = ev.evaluate(cases, [], ROOT, [])
        self.assertEqual(result["status"], "BLOCKED")
        self.assertEqual(len(result["missing_runs"]), 192)
        self.assertEqual(result["historical"]["status"], "BLOCKED")

    def test_history_rejects_synthetic(self):
        with self.assertRaises(ValueError):
            ev.validate_history([{"origin": "synthetic"}])

    def test_adjudication(self):
        case = {"id":"x", "expected_status":"confirmed_defect", "finding_id":"x-defect"}
        candidates = [{"id":"comment:0","status":"confirmed_defect"},
                      {"id":"comment:1","status":"confirmed_defect"},
                      {"id":"pending:0","status":"pending_risk"}]
        labels = [{"candidate_id":"comment:0","verdict":"TP","finding_id":"x-defect","rationale":"Matched causal chain"},
                  {"candidate_id":"comment:1","verdict":"DUPLICATE","finding_id":"x-defect","rationale":"Same causal chain"},
                  {"candidate_id":"pending:0","verdict":"PENDING","finding_id":"x-defect","rationale":"Not confirmed"}]
        score = ev.score_case(case, candidates, labels)
        self.assertEqual((score["tp"],score["fp"],score["fn"],score["pending"]),(1,0,0,1))
        labels[1]["verdict"] = "TP"
        with self.assertRaises(ValueError):
            ev.score_case(case, candidates, labels)
        score = ev.score_case(case, candidates[2:], labels[2:])
        self.assertEqual((score["tp"],score["fn"]),(0,1))
        with self.assertRaises(ValueError):
            ev.score_case(case, candidates, labels[:1])

    def test_materialize_blind(self):
        case = ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")[0]
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "review"
            result = ev.materialize(case, dest)
            self.assertTrue(result["base"] and result["head"])
            self.assertFalse((dest / "case.json").exists())
            self.assertEqual(result["expected_paths"], sorted(result["expected_paths"]))
            self.assertTrue(result["expected_paths"])

    def test_run_artifacts_and_partial(self):
        case = ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")[0]
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            prep = ev.materialize(case, root/"repo")
            path = case["expected_paths"][0]
            run = dict(case_id=case["id"],mode="native",arm="specialist",round=1,
                       execution_kind="real_model",exit_code=0,base=prep["base"],head=prep["head"],
                       input_hash=prep["input_hash"],model="model",model_version="version",
                       ocr_revision="revision",config_hash="1"*64,session_id="session-a",elapsed_seconds=1)
            report = {"status":"success","session_id":"session-a","llm":{"model":"model"},"comments":[],
                      "manifest":{"input":{"resolved_base":prep["base"],"resolved_head":prep["head"]},
                                  "coverage":{"selected":[{"path":path}],"completed":[{"path":path}]}},
                      "android_review":{"enabled":True,"status":"complete","pending_risks":[],
                                        "units":[{"completed":True,"scope":{"targets":[{"path":path}]},
                                                  "domains":[{"domain":d,"disposition":"no_issue"} for d in ev.DOMAINS.values()]}]}}
            report_file=root/"report.json"
            review_file=root/"labels.json"
            def save():
                report_file.write_text(json.dumps(report))
                run.update(report="report.json",report_sha256=ev.sha256(report_file))
                review_file.write_text(json.dumps({"reviewer":"test fixture", "independent":True,
                                                 "report_sha256":run["report_sha256"],"labels":[]}))
                run.update(adjudication="labels.json",adjudication_sha256=ev.sha256(review_file))
            save()
            score=ev.check_run(case,run,root)
            self.assertEqual(score["fn"],int(case["expected_status"]=="confirmed_defect"))
            report["android_review"]["units"][0]["domains"].pop()
            save()
            with self.assertRaises(ValueError):
                ev.check_run(case,run,root)
            result=ev.evaluate([case],[run],root,[])
            self.assertEqual(result["status"],"FAIL")
            self.assertTrue(result["errors"])
            with self.assertRaises(ValueError):
                ev.evaluate([case],[run,run],root,[])

    def test_history_missing_provenance(self):
        case = dict(ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")[1])
        case["origin"]="historical"
        with self.assertRaises(ValueError):
            ev.validate_history([case])

    @unittest.skipUnless(os.environ.get("OCR_EVAL_BIN"), "set OCR_EVAL_BIN for actual CLI corpus smoke")
    def test_real_cli_preview_all_cases(self):
        binary = str(Path(os.environ["OCR_EVAL_BIN"]).resolve())
        cases = ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)/"home"
            home.mkdir()
            env = {k:v for k,v in os.environ.items()
                   if not k.startswith(("OCR_LLM_", "ANTHROPIC_", "OPENAI_", "OTEL_TRACES_SAMPLER"))}
            env.update(HOME=str(home),USERPROFILE=str(home),OCR_HOME="",OCR_NO_UPDATE="1",
                       GIT_CONFIG_GLOBAL=os.devnull,GIT_CONFIG_SYSTEM=os.devnull)
            for index,case in enumerate(cases):
                with self.subTest(case=case["id"]):
                    repo = Path(tmp)/f"repo-{index}"
                    prepared = ev.materialize(case,repo)
                    args = ["--repo",str(repo),"--from",prepared["base"],"--to",prepared["head"],
                            "--android-review","--format","json"]
                    delegate = json.loads(subprocess.check_output([binary,"delegate","preview",*args],env=env,text=True))
                    self.assertEqual(sorted(x["path"] for x in delegate["reviewable_files"]),prepared["expected_paths"])
                    native = json.loads(subprocess.check_output([binary,"review","--preview",*args],env=env,text=True))
                    self.assertEqual(sorted(x["path"] for x in native["files"] if x["will_review"]),prepared["expected_paths"])

    def test_delegate_validation_artifacts_and_mismatch(self):
        case=ev.load_corpus(ROOT / "internal/androidreview/testdata/cases")[1]
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            prep=ev.materialize(case,root/"repo")
            path=case["expected_paths"][0]
            entry=dict(case_id=case["id"],mode="delegate",arm="specialist",round=1,
                       execution_kind="real_model",exit_code=0,base=prep["base"],head=prep["head"],
                       input_hash=prep["input_hash"],model="model",model_version="version",
                       ocr_revision="revision",config_hash="2"*64,session_id="delegate-session",elapsed_seconds=1)
            android={"enabled":True,"status":"complete","input_fingerprint":"test-fingerprint",
                     "pending_risks":[],"units":[{"completed":True,"scope":{"targets":[{"path":path}]},
                                                 "domains":[{"domain":d,"disposition":"no_issue"} for d in ev.DOMAINS.values()]}]}
            preview={"mode":"range","merge_base":prep["base"],"to":prep["head"],
                     "reviewable_files":[{"path":path}],"android_review":{"input_fingerprint":"test-fingerprint"}}
            validation={"comments":[],"android_review":android}
            report={"comments":[],"android_review":android,"reviewable_files":[path],"reviewed_files":[path],"skipped_files":[]}
            def save(key,body):
                file=root/(key+".json")
                file.write_text(json.dumps(body))
                entry[key]=file.name
                entry[key+"_sha256"]=ev.sha256(file)
            save("preview",preview)
            save("validation",validation)
            save("report",report)
            save("adjudication",{"reviewer":"fixture only","independent":True,
                                 "report_sha256":entry["report_sha256"],"labels":[]})
            result=ev.check_run(case,entry,root)
            self.assertEqual(result["fn"],int(case["expected_status"]=="confirmed_defect"))
            preview["android_review"]["input_fingerprint"]="changed"
            save("preview",preview)
            with self.assertRaises(ValueError):
                ev.check_run(case,entry,root)
            entry["execution_kind"]="fake_model"
            with self.assertRaises(ValueError):
                ev.check_run(case,entry,root)
