"""021 T021-T026: the importer's mapping, tested where it lives.

Run by `server/strix_import_py_test.go` so `go test ./...` covers it: the repo
has no python test runner of its own, and a map nobody runs is a map that rots.
"""

import hashlib
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import import_map


def full_vulnerability(**overrides):
    vuln = {
        "id": "STRIX-0001",
        "title": "SQL injection in /login",
        "description": "The username parameter reaches the query unsanitised.",
        "impact": "Authentication bypass.",
        "target": "https://lab.example.test",
        "endpoint": "/login",
        "method": "POST",
        "technical_analysis": "The parameter is concatenated into the query.",
        "poc_description": "Send a quote in the username field.",
        "poc_script_code": "curl -d \"username=' OR 1=1--\" https://lab.example.test/login",
        "remediation_steps": "Use a parameterised query.",
        "evidence": "Response 200 with the admin dashboard.",
        "assumptions": "The lab database is reachable.",
        "counterevidence": "A WAF in front of the target would block the payload.",
        "confidence": "observed",
        "severity_change_conditions": "If the WAF blocks the payload, severity drops.",
        "fix_effort": "low",
        "cwe": "CWE-89",
        "cvss_breakdown": {
            "AV": "N", "AC": "L", "PR": "N", "UI": "N",
            "S": "U", "C": "H", "I": "H", "A": "N",
        },
        "cvss_score": 9.8,
        "severity": "critical",
    }
    vuln.update(overrides)
    return vuln


class NormaliseTest(unittest.TestCase):
    def test_complete_report_is_not_incomplete(self):
        record = import_map.normalise(full_vulnerability(), 0, "strix-json")
        self.assertEqual(record["missing_fields"], [])
        self.assertFalse(record["incomplete_import"])
        self.assertEqual(record["note"], "")

    def test_missing_counterevidence_is_named(self):
        vuln = full_vulnerability()
        del vuln["counterevidence"]
        record = import_map.normalise(vuln, 0, "strix-json")
        self.assertEqual(record["missing_fields"], ["counterevidence"])
        self.assertTrue(record["incomplete_import"])
        self.assertIn("incomplete_import: missing counterevidence", record["note"])

    def test_blank_counterevidence_counts_as_missing(self):
        record = import_map.normalise(full_vulnerability(counterevidence="   "), 0, "strix-json")
        self.assertEqual(record["missing_fields"], ["counterevidence"])

    def test_report_score_is_dropped_not_carried(self):
        # 021 FR-010: the score is recomputed by 020. A record that still holds
        # the engine's number is a score waiting to be copied.
        record = import_map.normalise(full_vulnerability(), 0, "strix-json")
        self.assertNotIn("score", record)
        self.assertNotIn("cvss_score", record)
        self.assertEqual(record["cvss_breakdown"]["attack_vector"], "N")
        self.assertEqual(len(record["cvss_breakdown"]), 8)

    def test_short_metric_keys_become_the_names_020_takes(self):
        record = import_map.normalise(full_vulnerability(), 0, "strix-json")
        self.assertEqual(record["cvss_breakdown"]["attack_vector"], "N")
        self.assertEqual(record["cvss_breakdown"]["scope"], "U")
        self.assertNotIn("AV", record["cvss_breakdown"])

    def test_an_unknown_metric_is_passed_on_not_dropped(self):
        # The Go side refuses a record with a metric it does not know; dropping
        # it here would compute a score from seven metrics and call it a score.
        vuln = full_vulnerability(cvss_breakdown={"attack_vector": "N", "made_up": "X"})
        record = import_map.normalise(vuln, 0, "strix-json")
        self.assertIn("made_up", record["cvss_breakdown"])

    def test_caido_ids_are_recorded_and_marked_different(self):
        vuln = full_vulnerability(http_exchange_ids=["caido-1", "caido-2"])
        record = import_map.normalise(vuln, 0, "strix-json")
        self.assertEqual(record["http_exchange_ids"], ["caido-1", "caido-2"])
        self.assertIn("evidence source differs", record["note"])
        self.assertIn("never bound", record["note"])

    def test_host_comes_from_the_target(self):
        record = import_map.normalise(full_vulnerability(target="http://Lab.Example.Test:8080/x"), 0, "strix-json")
        self.assertEqual(record["host"], "lab.example.test")

    def test_key_is_stable_across_identical_reports(self):
        first = import_map.normalise(full_vulnerability(), 0, "strix-json")
        second = import_map.normalise(full_vulnerability(), 7, "strix-json")
        self.assertEqual(first["external_key"], second["external_key"])

    def test_key_without_an_id_is_derived_from_the_content(self):
        vuln = full_vulnerability()
        del vuln["id"]
        first = import_map.normalise(vuln, 0, "strix-json")
        second = import_map.normalise(dict(vuln), 3, "strix-json")
        self.assertTrue(first["external_key"].startswith("strix-"))
        self.assertNotEqual(first["external_key"], second["external_key"],
                            "the index is part of the fallback key, so two "
                            "different findings cannot share one")

    def test_non_string_prose_is_flattened(self):
        record = import_map.normalise(full_vulnerability(evidence=["line one", "line two"]), 0, "strix-json")
        self.assertEqual(record["evidence"], "line one\nline two")


class SarifTest(unittest.TestCase):
    def sarif(self, results, rules=None):
        return {"runs": [{
            "tool": {"driver": {"name": "strix", "rules": rules or []}},
            "results": results,
        }]}

    def test_fingerprint_is_the_key(self):
        doc = self.sarif([{
            "ruleId": "sqli",
            "message": {"text": "SQL injection"},
            "partialFingerprints": {"primaryLocationLineHash": "abc123"},
            "locations": [{"physicalLocation": {
                "artifactLocation": {"uri": "app/login.py"},
                "region": {"startLine": 42},
            }}],
        }])
        records = import_map.sarif_records(doc)
        self.assertEqual(len(records), 1)
        self.assertEqual(records[0]["external_key"], "abc123")
        self.assertEqual(records[0]["endpoint"], "42")
        self.assertEqual(records[0]["target"], "app/login.py")
        self.assertEqual(records[0]["source"], "strix-sarif")

    def test_sarif_only_finding_is_incomplete(self):
        doc = self.sarif([{"ruleId": "xss", "message": {"text": "Reflected XSS"}}])
        record = import_map.sarif_records(doc)[0]
        self.assertTrue(record["incomplete_import"])
        self.assertIn("incomplete_import", record["note"])

    def test_rule_title_is_used_when_the_message_is_empty(self):
        doc = self.sarif(
            [{"ruleId": "sqli", "message": {"text": ""}}],
            rules=[{"id": "sqli", "shortDescription": {"text": "SQL injection"}}],
        )
        self.assertEqual(import_map.sarif_records(doc)[0]["title"], "SQL injection")

    def test_two_findings_without_keys_do_not_collapse(self):
        doc = self.sarif([
            {"ruleId": "sqli", "message": {"text": "one"},
             "locations": [{"physicalLocation": {"artifactLocation": {"uri": "a.py"}, "region": {"startLine": 1}}}]},
            {"ruleId": "sqli", "message": {"text": "two"},
             "locations": [{"physicalLocation": {"artifactLocation": {"uri": "a.py"}, "region": {"startLine": 9}}}]},
        ])
        keys = [r["external_key"] for r in import_map.sarif_records(doc)]
        self.assertEqual(len(set(keys)), 2)


class MergeTest(unittest.TestCase):
    def test_json_wins_and_sarif_fills_the_rule(self):
        json_doc = {"vulnerabilities": [full_vulnerability(cwe="")]}
        sarif_doc = {"runs": [{"tool": {"driver": {"name": "strix"}}, "results": [{
            "ruleId": "STRIX-0001",
            "message": {"text": "SQL injection"},
            "partialFingerprints": {"primaryLocationLineHash": "STRIX-0001"},
        }]}]}
        out = import_map.records_for_scan(json_doc, sarif_doc)
        self.assertEqual(out["counts"]["merged"], 1)
        record = out["records"][0]
        self.assertEqual(record["description"], "The username parameter reaches the query unsanitised.")
        self.assertEqual(record["cwe"], "STRIX-0001")
        self.assertTrue(record.get("sarif_seen"))

    def test_duplicate_ids_in_one_report_are_one_finding(self):
        json_doc = {"vulnerabilities": [full_vulnerability(), full_vulnerability()]}
        out = import_map.records_for_scan(json_doc, None)
        self.assertEqual(out["counts"]["json"], 2)
        self.assertEqual(out["counts"]["merged"], 1)

    def test_counts_report_incomplete_after_the_merge(self):
        incomplete = full_vulnerability(id="STRIX-0002")
        del incomplete["poc_script_code"]
        out = import_map.records_for_scan({"vulnerabilities": [full_vulnerability(), incomplete]}, None)
        self.assertEqual(out["counts"]["merged"], 2)
        self.assertEqual(out["counts"]["incomplete"], 1)


class ArtifactTest(unittest.TestCase):
    def opener(self, base, name):
        """The real file, like server.py's open_contained, or (None, None)."""
        path = os.path.join(base, name)
        if not os.path.exists(path):
            return None, None
        return open(path, "rb"), None

    def test_hash_and_size_per_artifact(self):
        body = b'[{"id":"STRIX-0001"}]'
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "vulnerabilities.json"), "wb") as fh:
                fh.write(body)
            artifacts, errors = import_map.artifact_hashes(tmp, self.opener,
                                                            names=("vulnerabilities.json", "findings.sarif"))
        self.assertEqual(errors, [])
        self.assertEqual(len(artifacts), 1)
        self.assertEqual(artifacts[0]["path"], "vulnerabilities.json")
        self.assertEqual(artifacts[0]["size"], len(body))
        self.assertEqual(artifacts[0]["sha256"], hashlib.sha256(body).hexdigest())

    def test_a_refused_open_is_reported_not_skipped(self):
        def refusing(base, name):
            return None, "%s resolves outside the run root" % name

        artifacts, errors = import_map.artifact_hashes("/tmp", refusing, names=("run.json",))
        self.assertEqual(artifacts, [])
        self.assertEqual(len(errors), 1)
        self.assertIn("outside the run root", errors[0])


if __name__ == "__main__":
    unittest.main()
