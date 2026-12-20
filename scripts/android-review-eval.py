#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright 2026 alibaba/open-code-review Contributors

"""Offline corpus preparation and independently adjudicated review scoring."""
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CORPUS = ROOT / "internal/androidreview/testdata/cases"
DOMAINS = {"LC": "lifecycle", "ST": "state_consistency", "DL": "data_loss"}
PATTERNS = {f"{prefix}-{i:02}" for prefix in DOMAINS for i in range(1, 5)}
SHA = re.compile(r"[0-9a-f]{40}")
HEX = re.compile(r"[0-9a-f]{64}")


def require(condition, detail):
    if not condition:
        raise ValueError(detail)


def read_json(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def nonempty(value):
    return isinstance(value, str) and bool(value.strip())


def tree(path):
    return {p.relative_to(path).as_posix(): sha256(p) for p in sorted(path.rglob("*")) if p.is_file()}


def validate_case(case):
    for key in ("id", "pattern_id", "domain", "background", "trigger", "expected_behavior"):
        require(nonempty(case.get(key)), f"missing case {key}")
    require(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*",case["id"]) is not None, "unsafe case ID")
    pattern = case["pattern_id"]
    require(pattern in PATTERNS and case["domain"] == DOMAINS[pattern[:2]], "invalid pattern/domain")
    paths = case.get("evidence_paths")
    require(isinstance(paths, list) and bool(paths) and len(paths) == len(set(paths))
            and all(nonempty(p) and not Path(p).is_absolute() and ".." not in Path(p).parts for p in paths),
            "invalid evidence paths")
    require(case.get("expected_status") in ("confirmed_defect", "no_defect"), "invalid truth status")
    if case["expected_status"] == "confirmed_defect":
        require(nonempty(case.get("root_cause")) and nonempty(case.get("finding_id")), "missing positive truth")
    else:
        require(nonempty(case.get("negative_reason")) and case.get("finding_id") is None, "missing negative counterexample")


def load_corpus(root):
    cases = []
    for path in sorted(Path(root).glob("*/case.json")):
        c = read_json(path)
        validate_case(c)
        require(c["origin"] == "synthetic" and c["id"] == path.parent.name, "invalid synthetic identity")
        require(c["base_path"] == "before" and c["head_path"] == "after", "invalid snapshot paths")
        before, after = tree(path.parent / "before"), tree(path.parent / "after")
        require(before and after and before != after, "empty change")
        require(all(p in after for p in c["evidence_paths"]), "missing evidence file")
        c["case_dir"] = str(path.parent.resolve())
        c["expected_paths"] = sorted(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
        c["input_hash"] = hashlib.sha256(json.dumps([before, after, c["background"]], sort_keys=True).encode()).hexdigest()
        cases.append(c)
    require(len(cases) == 24 and len({c["id"] for c in cases}) == 24, "expected 24 unique cases")
    require(len({c["finding_id"] for c in cases if c["finding_id"]}) == 12, "duplicate ground truth")
    for pattern in PATTERNS:
        pair = [c for c in cases if c["pattern_id"] == pattern]
        require(len(pair) == 2 and {c["expected_status"] for c in pair} == {"confirmed_defect", "no_defect"}, "unpaired pattern")
        require(tree(Path(pair[0]["case_dir"]) / "before") == tree(Path(pair[1]["case_dir"]) / "before"), "pair baseline mismatch")
    return cases


def validate_history(cases):
    ids = set()
    for c in cases:
        validate_case(c)
        require(c.get("origin") == "historical" and c["expected_status"] == "confirmed_defect", "history needs actual historical defect")
        require(c["id"] not in ids, "duplicate historical ID")
        ids.add(c["id"])
        for key in ("repo_url", "defect_record_id", "sanitized_evidence", "expert", "actual_behavior"):
            require(nonempty(c.get(key)), f"historical case missing {key}")
        require(c.get("authorized") is True and c.get("expert_verified") is True, "historical provenance not approved")
        require(all(SHA.fullmatch(c.get(k, "")) for k in ("before_commit", "after_commit", "fix_commit")), "historical commits must be full SHAs")
        require(len({c[k] for k in ("before_commit", "after_commit", "fix_commit")}) == 3, "replay must not use fix as defect introduction")
        paths = c.get("expected_paths")
        require(isinstance(paths, list) and paths and len(paths) == len(set(paths)) and all(nonempty(p) for p in paths), "missing historical change scope")
        c["input_hash"] = hashlib.sha256(json.dumps([c["repo_url"], c["before_commit"], c["after_commit"], c["background"]], sort_keys=True).encode()).hexdigest()
    return cases


def materialize(case, dest):
    """Create a standalone Git repository containing only the two source snapshots."""
    require(case["origin"] == "synthetic", "historical cases require authorized source checkout")
    dest = Path(dest).resolve()
    require(not dest.exists(), "destination must not exist")
    dest.mkdir(parents=True)
    env = {k:v for k,v in os.environ.items() if not k.startswith("GIT_")}
    env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
               GIT_AUTHOR_DATE="2026-01-01T00:00:00+00:00", GIT_COMMITTER_DATE="2026-01-01T00:00:00+00:00")
    def git(*args):
        return subprocess.check_output(["git", "-C", str(dest), *args], env=env, text=True).strip()
    git("init", "-q", "--template=", "-b", "main")
    git("config", "user.name", "Evaluation")
    git("config", "user.email", "evaluation@example.invalid")
    git("config", "commit.gpgsign", "false")
    git("config", "core.autocrlf", "false")
    for stage, name in (("before", "Initial implementation"), ("after", "Update note workflow")):
        for p in dest.iterdir():
            if p.name != ".git":
                shutil.rmtree(p) if p.is_dir() else p.unlink()
        shutil.copytree(Path(case["case_dir"]) / stage, dest, dirs_exist_ok=True)
        git("add", "-A")
        git("commit", "-qm", name)
        if stage == "before":
            base = git("rev-parse", "HEAD")
    head = git("rev-parse", "HEAD")
    changed = sorted(git("diff", "--name-only", base, head).splitlines())
    require(changed == case["expected_paths"], "materialized change scope mismatch")
    return {"base":base, "head":head, "expected_paths":changed, "input_hash":case["input_hash"], "background":case["background"]}


def metrics(tp, fp, fn):
    return {"tp":tp,"fp":fp,"fn":fn,"precision":tp/(tp+fp) if tp+fp else None,"recall":tp/(tp+fn) if tp+fn else None}


def candidates(report):
    comments = report.get("comments")
    require(isinstance(comments, list), "missing raw comments")
    pending = (report.get("android_review") or {}).get("pending_risks") or []
    require(isinstance(pending, list), "invalid pending list")
    return [{"id": f"comment:{i}", "status":"confirmed_defect", "finding":v} for i,v in enumerate(comments)] + [
        {"id":f"pending:{i}", "status":"pending_risk", "finding":v} for i,v in enumerate(pending)]


def score_case(case, items, labels):
    expected = {i["id"]:i for i in items}
    require(len(expected) == len(items), "duplicate candidate")
    seen, matched, duplicate_targets = set(), set(), set()
    tp = fp = pending = duplicates = out_of_scope = pending_matches = 0
    for label in labels:
        cid, verdict = label.get("candidate_id"), label.get("verdict")
        require(cid in expected and cid not in seen and nonempty(label.get("rationale")), "invalid/duplicate adjudication")
        seen.add(cid)
        target = label.get("finding_id")
        status = expected[cid]["status"]
        if status == "pending_risk":
            require(verdict == "PENDING", "pending risk cannot be scored as confirmed")
            require(target is None or (case["expected_status"] == "confirmed_defect" and target == case["finding_id"]), "invalid pending match")
            pending += 1
            pending_matches += int(target is not None)
            continue
        if verdict in ("TP", "DUPLICATE"):
            require(case["expected_status"] == "confirmed_defect" and target == case["finding_id"], "not ground-truth defect")
            if verdict == "TP":
                require(target not in matched, "duplicate TP")
                matched.add(target)
                tp += 1
            else:
                duplicates += 1
                duplicate_targets.add(target)
        elif verdict == "FP":
            require(target is None, "FP must not match truth")
            fp += 1
        elif verdict == "OUT_OF_SCOPE":
            require(target is None, "out-of-scope match")
            out_of_scope += 1
        else:
            raise ValueError("unknown verdict")
    require(seen == set(expected), "unadjudicated candidates")
    require(duplicate_targets <= matched, "duplicate has no matched TP")
    fn = int(case["expected_status"] == "confirmed_defect" and not tp)
    return dict(metrics(tp, fp, fn), pending=pending, pending_match=bool(pending_matches), duplicates=duplicates, out_of_scope=out_of_scope)


def artifact(root, entry, key):
    p = (Path(root) / entry[key]).resolve()
    require(p.is_relative_to(Path(root).resolve()) and p.is_file(), f"missing/unsafe {key}")
    require(sha256(p) == entry.get(key+"_sha256"), f"changed {key}")
    return read_json(p)


def check_run(case, entry, root):
    require(entry.get("execution_kind") == "real_model" and entry.get("exit_code") == 0, "real successful execution required")
    require(entry.get("input_hash") == case["input_hash"], "wrong case input")
    if case.get("materialized_endpoints"):
        require((entry["base"],entry["head"]) == case["materialized_endpoints"], "wrong synthetic revisions")
    require(all(SHA.fullmatch(entry.get(k,"")) for k in ("base","head")) and entry["base"] != entry["head"], "invalid revision")
    if case["origin"] == "historical":
        require((entry["base"],entry["head"]) == (case["before_commit"],case["after_commit"]), "wrong historical endpoints")
    for key in ("model", "model_version", "ocr_revision", "config_hash", "session_id"):
        require(nonempty(entry.get(key)), f"missing {key}")
    require(HEX.fullmatch(entry["config_hash"]), "invalid configuration hash")
    require(entry.get("elapsed_seconds", -1) >= 0, "invalid elapsed time")
    require(entry.get("tokens") is None or (isinstance(entry["tokens"],int) and entry["tokens"]>=0), "invalid token count")
    report = artifact(root,entry,"report")
    expected = set(case["expected_paths"])
    if entry["mode"] == "native":
        require(report.get("status") == "success", "native report failed")
        require(report.get("session_id") == entry["session_id"], "native session mismatch")
        require((report.get("llm") or {}).get("model") == entry["model"], "native model mismatch")
        manifest = report.get("manifest") or {}
        coverage = manifest.get("coverage") or {}
        selected = [x["path"] for x in coverage.get("selected",[])]
        completed = [x["path"] for x in coverage.get("completed",[])]
        inp = manifest.get("input") or {}
        require((inp.get("resolved_base"),inp.get("resolved_head")) == (entry["base"],entry["head"]), "native input mismatch")
        require(not any(coverage.get(k) for k in ("reused","failed","waived")), "native incomplete coverage")
    else:
        # Host retains generic review checklist; specialist extension is copied unchanged from android-validate.
        selected = report.get("reviewable_files",[])
        completed = report.get("reviewed_files",[])
        require(not report.get("skipped_files"), "delegate skipped file")
        preview = artifact(root,entry,"preview")
        require(preview.get("mode")=="range" and preview.get("merge_base")==entry["base"] and preview.get("to")==entry["head"], "delegate preview input mismatch")
        require([f["path"] for f in preview.get("reviewable_files",[])] == selected, "delegate preview coverage mismatch")
        if entry["arm"] == "specialist":
            validated = artifact(root,entry,"validation")
            require(validated.get("android_review")==report.get("android_review") and
                    validated.get("comments")==[c for c in report["comments"] if c.get("android")], "delegate report diverges from validator")
            require(nonempty((preview.get("android_review") or {}).get("input_fingerprint")) and
                    (preview.get("android_review") or {}).get("input_fingerprint") ==
                    (validated.get("android_review") or {}).get("input_fingerprint"), "delegate fingerprint mismatch")
    require(len(selected) == len(set(selected)) and len(completed) == len(set(completed))
            and set(selected) == set(completed) == expected, "file coverage mismatch")
    android = report.get("android_review")
    if entry["arm"] == "specialist":
        require(isinstance(android,dict) and android.get("status") == "complete" and android.get("enabled") is True, "specialist incomplete")
        targets = []
        for unit in android.get("units",[]):
            domain_rows = unit.get("domains",[])
            require(unit.get("completed") is True and len(domain_rows)==3 and
                    {d["domain"] for d in domain_rows} == set(DOMAINS.values()) and
                    all(d.get("disposition") in ("findings","no_issue","not_applicable") for d in domain_rows), "incomplete domain dispositions")
            targets.extend(t["path"] for t in unit["scope"]["targets"])
        require(len(targets)==len(set(targets)) and set(targets)==expected, "specialist scope mismatch")
    else:
        require(android is None, "baseline contains specialist extension")
    adjudication = artifact(root,entry,"adjudication")
    require(nonempty(adjudication.get("reviewer")) and adjudication.get("independent") is True
            and adjudication.get("report_sha256") == entry["report_sha256"], "independent bound adjudication required")
    return dict(score_case(case,candidates(report),adjudication["labels"]),
                case_id=case["id"], domain=case["domain"], origin=case["origin"], expected_status=case["expected_status"],
                elapsed_seconds=entry["elapsed_seconds"], tokens=entry.get("tokens"))


def aggregate(rows):
    return dict(metrics(sum(r["tp"] for r in rows),sum(r["fp"] for r in rows),sum(r["fn"] for r in rows)),
                cases=len(rows), pending=sum(r["pending"] for r in rows), negative_cases_with_fp=sum(r["fp"]>0 and r["expected_status"]=="no_defect" for r in rows),
                pending_matches=sum(r["pending_match"] for r in rows), duplicates=sum(r["duplicates"] for r in rows),
                out_of_scope=sum(r["out_of_scope"] for r in rows),
                elapsed_seconds=sum(r["elapsed_seconds"] for r in rows),
                tokens=sum(r["tokens"] for r in rows) if rows and all(r["tokens"] is not None for r in rows) else None)


def evaluate(cases, runs, root, history):
    validate_history(history)
    all_cases = {c["id"]:dict(c) for c in cases+history}
    require(len(all_cases)==len(cases)+len(history), "case IDs overlap")
    keys = {(c["id"],m,a,r) for c in all_cases.values() for m in ("native","delegate") for a in ("baseline","specialist") for r in (1,2)}
    seen, scored, errors, comparisons, sessions = {}, {}, [], [], set()
    # Reconstruct expected commits from the immutable snapshots rather than trusting run metadata.
    with tempfile.TemporaryDirectory() as tmp:
        requested = {entry.get("case_id") for entry in runs}
        for case_id in requested.intersection(all_cases):
            case = all_cases[case_id]
            if case["origin"] == "synthetic":
                prepared = materialize(case,Path(tmp)/case_id)
                case["materialized_endpoints"] = (prepared["base"],prepared["head"])
    for entry in runs:
        key = (entry.get("case_id"),entry.get("mode"),entry.get("arm"),entry.get("round"))
        require(key in keys and key not in seen, "unknown/duplicate run")
        seen[key] = entry
        try:
            require(entry.get("session_id") not in sessions, "reused session")
            sessions.add(entry.get("session_id"))
            scored[key] = check_run(all_cases[key[0]],entry,root)
        except (ValueError, KeyError, TypeError, OSError) as e:
            errors.append({"run":key,"error":str(e)})
    for case_id,mode,arm,round_id in sorted(keys):
        if arm != "specialist": continue
        a,b = (case_id,mode,"baseline",round_id),(case_id,mode,arm,round_id)
        if a not in scored or b not in scored: continue
        identity = ("base","head","input_hash","model","model_version","ocr_revision","config_hash")
        if any(seen[a][k]!=seen[b][k] for k in identity):
            errors.append({"run":b,"error":"uncontrolled A/B comparison"})
            continue
        comparisons.append({"case_id":case_id,"mode":mode,"round":round_id,
                            "incremental_tp":max(0,scored[b]["tp"]-scored[a]["tp"]),
                            "lost_tp":max(0,scored[a]["tp"]-scored[b]["tp"])})
    for c in all_cases:
        for m in ("native","delegate"):
            for a in ("baseline","specialist"):
                k1,k2=(c,m,a,1),(c,m,a,2)
                if k1 in scored and k2 in scored:
                    identity=("base","head","model","model_version","ocr_revision","config_hash")
                    if any(seen[k1][k]!=seen[k2][k] for k in identity):
                        errors.append({"run":k2,"error":"configuration changed between rounds"})
    summaries = []
    for origin in ("synthetic","historical"):
        for mode in ("native","delegate"):
            for arm in ("baseline","specialist"):
                for r in (1,2):
                    rows = [v for k,v in scored.items() if k[1:]==(mode,arm,r) and v["origin"]==origin]
                    expected_count = sum(c["origin"]==origin for c in all_cases.values())
                    domains = {d:aggregate([x for x in rows if x["domain"]==d]) for d in DOMAINS.values()}
                    summary=aggregate(rows)
                    complete=bool(expected_count and len(rows)==expected_count)
                    passed=complete and summary["precision"] is not None and summary["precision"]>=.8 and summary["recall"]>=.75
                    if origin=="synthetic": passed=passed and all(v["tp"]>=2 for v in domains.values())
                    summaries.append(dict(summary,origin=origin,mode=mode,arm=arm,round=r,domains=domains,
                                          coverage=len(rows)/expected_count if expected_count else None,
                                          status=("PASS" if passed else "FAIL") if complete and arm=="specialist" else ("MEASURED" if complete else "BLOCKED")))
    missing=sorted(keys-seen.keys())
    missing_domains=sorted(set(DOMAINS.values())-{c["domain"] for c in history})
    blocked=bool(missing or missing_domains)
    failed=bool(errors or any(r["status"]=="FAIL" for r in summaries))
    worst_round=[]
    for origin in ("synthetic","historical"):
        for mode in ("native","delegate"):
            rows=[r for r in summaries if r["origin"]==origin and r["mode"]==mode and r["arm"]=="specialist"]
            complete=len(rows)==2 and all(r["status"] in ("PASS","FAIL") and r["precision"] is not None and r["recall"] is not None for r in rows)
            worst_round.append({"origin":origin,"mode":mode,"precision":min(r["precision"] for r in rows) if complete else None,
                                "recall":min(r["recall"] for r in rows) if complete else None})
    comparison_summary=[]
    for origin in ("synthetic","historical"):
        for mode in ("native","delegate"):
            for r in (1,2):
                pairs=[x for x in comparisons if x["mode"]==mode and x["round"]==r and all_cases[x["case_id"]]["origin"]==origin]
                comparison_summary.append({"origin":origin,"mode":mode,"round":r,"paired_cases":len(pairs),
                                           "incremental_tp":sum(x["incremental_tp"] for x in pairs),
                                           "lost_tp":sum(x["lost_tp"] for x in pairs)})
    history_ids={c["id"] for c in history}
    history_failed=any(e["run"][0] in history_ids for e in errors) or any(r["origin"]=="historical" and r["status"]=="FAIL" for r in summaries)
    history_blocked=bool(missing_domains or any(k[0] in history_ids for k in missing))
    return {"status":"FAIL" if failed else "BLOCKED" if blocked else "PASS","missing_runs":missing,"errors":errors,
            "historical":{"status":"FAIL" if history_failed else "BLOCKED" if history_blocked else "PASS","missing_domains":missing_domains},
            "summaries":summaries,"comparisons":comparisons,"comparison_summary":comparison_summary,"worst_round":worst_round,
            "case_results":[dict(v,mode=k[1],arm=k[2],round=k[3]) for k,v in sorted(scored.items())]}


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--corpus",type=Path,default=CORPUS)
    sub=parser.add_subparsers(dest="command",required=True)
    sub.add_parser("check-corpus")
    hist=sub.add_parser("check-history")
    hist.add_argument("manifest",type=Path)
    prep=sub.add_parser("materialize")
    prep.add_argument("case_id")
    prep.add_argument("destination",type=Path)
    score=sub.add_parser("score")
    score.add_argument("--runs",type=Path,required=True)
    score.add_argument("--history",type=Path)
    score.add_argument("--artifacts",type=Path,required=True)
    score.add_argument("--output",type=Path,required=True)
    args=parser.parse_args()
    cases=load_corpus(args.corpus)
    if args.command=="check-corpus":
        print(json.dumps({"synthetic_cases":len(cases),"patterns":len(PATTERNS),"status":"PASS"},indent=2))
    elif args.command=="check-history":
        history=validate_history(read_json(args.manifest))
        missing=sorted(set(DOMAINS.values())-{c["domain"] for c in history})
        print(json.dumps({"status":"BLOCKED" if missing else "READY","missing_domains":missing,
                          "cases":[{"id":c["id"],"input_hash":c["input_hash"]} for c in history]},indent=2))
        return int(bool(missing))
    elif args.command=="materialize":
        case=next((c for c in cases if c["id"]==args.case_id),None)
        require(case is not None,"unknown case")
        print(json.dumps(materialize(case,args.destination),indent=2))
    else:
        report=evaluate(cases,read_json(args.runs),args.artifacts,read_json(args.history) if args.history else [])
        args.output.write_text(json.dumps(report,indent=2)+"\n",encoding="utf-8")
        print(report["status"])
        return 0 if report["status"]=="PASS" else 1
    return 0


if __name__=="__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError, OSError, subprocess.CalledProcessError) as error:
        print(f"Invalid evaluation: {error}",file=sys.stderr)
        sys.exit(2)
