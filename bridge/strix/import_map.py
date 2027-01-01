"""021 T021-T024: map a finished Strix run's reports onto VirusAI's report schema.

Pure mapping: no database, no process, no writes. `server.py`'s `findings` tool
calls `records_for_scan`, and `server/strix_importer.go` is what writes rows. The
split is the point - the parsing sits beside the engine that produced the files,
and every row that reaches the database goes through one Go path that recomputes
CVSS and creates a candidate (021 FR-010, FR-011).

Nothing here decides whether a finding may be filed. A record that arrives short
of what 020 requires carries `missing_fields` and an `incomplete_import` note;
the finding is still a candidate, and 016/020 refuse it later (021 FR-012).
"""

import hashlib
import json
import os
import re
from urllib.parse import urlsplit

# 020 FR-001: the fields a report cannot be filed without. Repeated here rather
# than imported because this file runs under the bridge's python, which cannot
# import Go - and a field the importer does not know about would be dropped
# silently, which is the failure this list prevents.
REQUIRED_FIELDS = (
    "title",
    "description",
    "impact",
    "target",
    "technical_analysis",
    "poc_description",
    "poc_script_code",
    "remediation_steps",
    "evidence",
    "assumptions",
    "counterevidence",
    "confidence",
    "severity_change_conditions",
    "fix_effort",
    "cvss_breakdown",
)

# 020 FR-002: accepted when present, never required.
OPTIONAL_FIELDS = (
    "endpoint",
    "method",
    "cve",
    "cwe",
    "code_locations",
    "http_exchange_ids",
    "confidence_rationale",
    "fix_verification",
    "fix_pr_body",
)

# The report files a finished run leaves behind (020 FR-015), plus the two logs
# the bridge itself writes. Hashing is limited to this list on purpose: the run
# directory also holds the engine's own state, and walking it would make the
# evidence set depend on whatever the engine happened to leave on disk.
ARTIFACT_NAMES = (
    "vulnerabilities.json",
    "findings.sarif",
    "vulnerabilities.csv",
    "coverage.json",
    "run.json",
    "penetration_test_report.md",
    "strix.log",
    "strix.err.log",
)

# 020's eight metrics, keyed by the names its breakdown takes. The short CVSS
# names are accepted too because an engine may emit a vector's letters instead;
# anything else is passed through unchanged so the Go side refuses the record
# with the unknown names in the reason, rather than this file dropping them.
BREAKDOWN_ALIASES = {
    "av": "attack_vector",
    "ac": "attack_complexity",
    "pr": "privileges_required",
    "ui": "user_interaction",
    "s": "scope",
    "c": "confidentiality",
    "i": "integrity",
    "a": "availability",
}

CAIDO_NOTE = (
    "evidence source differs: http_exchange_ids are Caido exchange ids, "
    "not VirusAI traffic rows, so they are recorded and never bound"
)

_KEY_SAFE = re.compile(r"[^A-Za-z0-9._:-]+")


def _blank(value):
    """True for anything 020's trim-and-require rules would call empty."""
    if value is None:
        return True
    if isinstance(value, str):
        return value.strip() == ""
    if isinstance(value, (list, tuple, dict)):
        return len(value) == 0
    return False


def missing_fields(record):
    """The 020 required fields this record does not carry, in schema order."""
    return [name for name in REQUIRED_FIELDS if _blank(record.get(name))]


def incomplete_note(missing):
    """The note a candidate carries when the import could not fill it in."""
    if not missing:
        return ""
    return "incomplete_import: missing " + ", ".join(missing)


def _host(target):
    """The host part of a target, for the dedupe key. Never the whole URL."""
    if not isinstance(target, str):
        return ""
    raw = target.strip()
    if not raw:
        return ""
    if "://" not in raw:
        raw = "//" + raw
    try:
        host = urlsplit(raw).hostname or ""
    except ValueError:
        return ""
    return host.lower()


def external_key(vuln, index):
    """A stable identifier for one reported finding.

    The engine's own id when it has one. Falling back to a hash of title, target
    and endpoint keeps a re-import of the same report landing on the same key
    instead of creating a second candidate (021 T025, 020 dedupe).
    """
    for name in ("id", "vulnerability_id", "finding_id"):
        value = vuln.get(name)
        if isinstance(value, str) and value.strip():
            return _KEY_SAFE.sub("-", value.strip())[:200]
        if isinstance(value, int):
            return str(value)
    seed = "|".join(
        str(vuln.get(name) or "").strip().lower()
        for name in ("title", "target", "endpoint", "method")
    )
    digest = hashlib.sha256(seed.encode("utf-8")).hexdigest()[:24]
    return "strix-%s-%d" % (digest, index)


def _text(value):
    """A field as text: the schema stores prose, and the engine may nest it."""
    if value is None:
        return ""
    if isinstance(value, str):
        return value
    if isinstance(value, (list, tuple)):
        return "\n".join(str(item) for item in value if not _blank(item))
    return json.dumps(value, sort_keys=True)


def _breakdown(value):
    """The eight CVSS metrics, and nothing that is not one of them.

    A score in the report is dropped here rather than passed on: 021 FR-010 says
    the score is recomputed, so the importer must not be able to hand a score
    forward even by accident.
    """
    if not isinstance(value, dict):
        return {}
    out = {}
    for key, metric in value.items():
        name = str(key).strip()
        canonical = BREAKDOWN_ALIASES.get(name.lower(), name)
        if not _blank(metric):
            out[canonical] = _text(metric)
    return out


def normalise(vuln, index, source):
    """One reported finding as the record the Go importer writes."""
    record = {}
    for name in REQUIRED_FIELDS:
        if name == "cvss_breakdown":
            record[name] = _breakdown(vuln.get(name) or vuln.get("cvss"))
        else:
            record[name] = _text(vuln.get(name))
    for name in OPTIONAL_FIELDS:
        if name == "code_locations":
            value = vuln.get(name)
            record[name] = value if isinstance(value, list) else []
        elif name == "http_exchange_ids":
            value = vuln.get(name)
            record[name] = [str(item) for item in value] if isinstance(value, list) else []
        else:
            record[name] = _text(vuln.get(name))

    record["external_key"] = external_key(vuln, index)
    record["source"] = source
    record["host"] = _host(record.get("target"))
    # The engine's own severity word is kept for the reviewer, but the stored
    # severity comes from the recomputed score on the Go side.
    record["reported_severity"] = _text(vuln.get("severity"))

    missing = missing_fields(record)
    record["missing_fields"] = missing
    record["incomplete_import"] = bool(missing)
    notes = []
    note = incomplete_note(missing)
    if note:
        notes.append(note)
    if record["http_exchange_ids"]:
        notes.append(CAIDO_NOTE)
    record["note"] = "; ".join(notes)
    return record


def json_records(doc):
    """Records from `vulnerabilities.json`: a list, or an object wrapping one."""
    if isinstance(doc, dict):
        for key in ("vulnerabilities", "findings", "results"):
            if isinstance(doc.get(key), list):
                doc = doc[key]
                break
        else:
            doc = [doc] if doc else []
    if not isinstance(doc, list):
        return []
    out = []
    for index, vuln in enumerate(doc):
        if isinstance(vuln, dict):
            out.append(normalise(vuln, index, "strix-json"))
    return out


def _sarif_rule(result, driver_rules):
    rule_id = result.get("ruleId")
    if isinstance(rule_id, str) and rule_id.strip():
        for rule in driver_rules:
            if rule.get("id") == rule_id:
                return rule_id, _text((rule.get("shortDescription") or {}).get("text"))
        return rule_id, ""
    if isinstance(rule_id, dict):
        return _text(rule_id.get("id")), _text(rule_id.get("text"))
    return "", ""


def _sarif_location(result):
    locations = result.get("locations")
    if not isinstance(locations, list) or not locations:
        return "", ""
    physical = (locations[0] or {}).get("physicalLocation") or {}
    uri = _text((physical.get("artifactLocation") or {}).get("uri"))
    line = (physical.get("region") or {}).get("startLine")
    return uri, "" if line is None else str(line)


def sarif_records(doc):
    """Records from `findings.sarif` (SARIF 2.1.0).

    SARIF carries the rule, the location and the message; it does not carry the
    prose 020 requires, so a SARIF-only finding is always an incomplete import.
    That is the honest reading of the file rather than a gap in the parser.
    """
    if not isinstance(doc, dict):
        return []
    out = []
    for run in doc.get("runs") or []:
        if not isinstance(run, dict):
            continue
        tool = ((run.get("tool") or {}).get("driver") or {})
        rules = [r for r in (tool.get("rules") or []) if isinstance(r, dict)]
        for index, result in enumerate(run.get("results") or []):
            if not isinstance(result, dict):
                continue
            rule_id, rule_title = _sarif_rule(result, rules)
            uri, line = _sarif_location(result)
            message = _text((result.get("message") or {}).get("text"))
            fingerprints = result.get("partialFingerprints") or {}
            key = ""
            if isinstance(fingerprints, dict):
                for value in fingerprints.values():
                    if isinstance(value, str) and value.strip():
                        key = value.strip()
                        break
            seed = {"id": key or "", "title": rule_title or message,
                    "target": uri, "endpoint": line}
            record = normalise(
                {
                    "id": key,
                    "title": rule_title or rule_id or message[:80],
                    "target": uri,
                    "endpoint": line,
                    "description": message,
                    "cwe": rule_id,
                },
                index,
                "strix-sarif",
            )
            if not seed["id"] and not key:
                # No fingerprint and no rule: the location is the only stable
                # thing left, and it has to be part of the key or two findings
                # on one file would collapse into one.
                record["external_key"] = "%s:%s" % (record["external_key"], line or "0")
            record["source"] = "strix-sarif"
            out.append(record)
    return out


def merge(json_list, sarif_list):
    """One record per finding, with the JSON report winning on every field.

    The JSON export carries the 020 prose; SARIF carries the rule and the code
    location. A key present in both is the same finding, so the SARIF copy only
    fills fields the JSON record left empty.
    """
    merged = []
    index = {}
    for record in json_list:
        key = record["external_key"]
        if key in index:
            # A report that lists the same id twice is one finding, not two.
            continue
        index[key] = len(merged)
        merged.append(dict(record))
    for record in sarif_list:
        key = record["external_key"]
        if key in index:
            target = merged[index[key]]
            for name, value in record.items():
                if name in ("external_key", "source", "note", "missing_fields",
                            "incomplete_import", "sources"):
                    continue
                if _blank(target.get(name)) and not _blank(value):
                    target[name] = value
            target["sarif_seen"] = True
            continue
        index[key] = len(merged)
        merged.append(dict(record))
    for record in merged:
        missing = missing_fields(record)
        record["missing_fields"] = missing
        record["incomplete_import"] = bool(missing)
        notes = []
        note = incomplete_note(missing)
        if note:
            notes.append(note)
        if record.get("http_exchange_ids"):
            notes.append(CAIDO_NOTE)
        record["note"] = "; ".join(notes)
    return merged


def records_for_scan(json_doc, sarif_doc):
    """What the `findings` tool returns: the merged records and their counts."""
    from_json = json_records(json_doc)
    from_sarif = sarif_records(sarif_doc)
    records = merge(from_json, from_sarif)
    return {
        "records": records,
        "counts": {
            "json": len(from_json),
            "sarif": len(from_sarif),
            "merged": len(records),
            "incomplete": sum(1 for r in records if r.get("incomplete_import")),
        },
    }


def artifact_hashes(base_dir, opener, names=ARTIFACT_NAMES):
    """The run's report files with sha256 and size (021 FR-013).

    `opener` is the bridge's contained open (server.py's `open_contained`), so a
    symlinked report is refused here exactly as it is refused by `scan_status`:
    the evidence hash must be of the file in the run directory, not of whatever
    it points at.

    Returns (artifacts, errors). A missing artifact is not an error - a run that
    stopped early legitimately has fewer files - but a refused open is, because
    that is either a symlink or a permission problem the operator has to see.
    """
    artifacts = []
    errors = []
    for name in names:
        handle, err = opener(base_dir, name)
        if err:
            errors.append(err)
            continue
        if handle is None:
            continue
        try:
            digest = hashlib.sha256()
            size = 0
            while True:
                chunk = handle.read(65536)
                if not chunk:
                    break
                size += len(chunk)
                digest.update(chunk)
        finally:
            handle.close()
        artifacts.append({"path": name, "sha256": digest.hexdigest(), "size": size})
    return artifacts, errors


def main(argv=None):
    """Read one scan's reports from a run directory and print the records.

    Kept as a command so the mapping can be exercised against a real run
    directory without the MCP server in the way.
    """
    import sys

    argv = list(sys.argv[1:] if argv is None else argv)
    if len(argv) != 1:
        print("usage: import_map.py <run-dir>", file=sys.stderr)
        return 2
    run_dir = argv[0]

    def _open(base, name):
        path = os.path.join(base, name)
        try:
            return open(path, "rb"), None
        except FileNotFoundError:
            return None, None
        except OSError as exc:
            return None, str(exc)

    def _json(name):
        handle, err = _open(run_dir, name)
        if err or handle is None:
            return None
        with handle:
            try:
                return json.loads(handle.read().decode("utf-8"))
            except (ValueError, UnicodeDecodeError):
                return None

    out = records_for_scan(_json("vulnerabilities.json"), _json("findings.sarif"))
    artifacts, errors = artifact_hashes(run_dir, _open)
    out["artifacts"] = artifacts
    out["artifact_errors"] = errors
    print(json.dumps(out, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
