# Strix skill inventory (005B T001-T004)

Measured on 2026-12-30 by reading a clone of `usestrix/strix` checked out at `a1ccf77`, not by trusting the spec's estimate.

## The source is flat files, not skill directories

The spec describes the source as `<category>/<name>/SKILL.md` directories. That is 005A's **target** layout
(`skills/<pack>/<category>/<name>/SKILL.md`), not the source layout. At `a1ccf77` every skill is a single flat file:

```
strix/skills/<category>/<name>.md
```

So the importer **converts** each file into a directory holding a `SKILL.md`; it does not copy directories. An importer
written from the spec's wording alone would walk for `SKILL.md` files, find none, and report an empty pack.

## The source path is wrong in the spec too, and this one is just as load-bearing

FR-001 says the importer reads `strix/strix/skills/**/*.md`. Read from the repository root that path has one segment too
many and matches nothing: the skills are at `strix/skills/**/*.md`. The doubled `strix/` only makes sense if the clone
itself is named `strix`, which is a property of somebody's working directory, not of the repository. An importer written
against the spec's literal glob would find zero files even after the directory-shape mistake was fixed, and would report
a clean import of an empty pack.

The fix is the same as for the shape: the importer takes `--source <path>` and resolves the skills root from that
argument, accepting a source that is the repository root (`<source>/strix/skills`) and one that already points at the
skills directory, and refusing with a named error when neither exists. It never hard-codes either glob.

The repository root also has a `skills/` directory. Those are the nine Strix CLI skills for coding agents, which the
spec puts out of scope. The importer must not read them.

## Count reconciliation (T002)

| Measure | Count |
|---|---:|
| Markdown files under `strix/skills/` | 78 |
| Skill files (one per skill, flat) | 77 |
| Category README (`strix/skills/README.md`) | 1 |
| Categories | 11 |
| Excluded as reference-only | 10 |
| **Installable after exclusions** | **67** |

The spec's numbers hold: 77 skills, 78 markdown files including the README, 67 installable. Only the directory shape was
wrong. The importer must still derive the count from the tree at import time (FR-001) and must never assert 67.

## Categories (T004)

| Category | Skills | Runtime? |
|---|---:|---|
| `analysis` | 4 | reference-only |
| `cloud` | 4 | installable |
| `coordination` | 2 | reference-only |
| `custom` | 4 | installable |
| `frameworks` | 5 | installable |
| `protocols` | 2 | installable |
| `reconnaissance` | 2 | installable |
| `scan_modes` | 4 | reference-only |
| `technologies` | 7 | installable |
| `tooling` | 13 | installable |
| `vulnerabilities` | 30 | installable |
| **total** | **77** | **67 installable** |

Reference-only categories, excluded from the runtime pack and listed in the import summary:

| Category | Skills | Files |
|---|---:|---|
| `analysis` | 4 | `counterevidence`, `fix_verification`, `severity_calibration`, `source_aware_discovery` |
| `coordination` | 2 | `root_agent`, `source_aware_whitebox` |
| `scan_modes` | 4 | `deep`, `diff`, `quick`, `standard` |

They are excluded because their content is ported as prompts and gates in 019 and 020 (spec, Out of scope). They stay in
the source tree as design references.

## Per-skill inventory (T001)

| Category | Skill | Bytes | `name` + `description` |
|---|---|---:|---|
| `analysis` | `counterevidence` | 9,265 | yes |
| `analysis` | `fix_verification` | 22,695 | yes |
| `analysis` | `severity_calibration` | 5,620 | yes |
| `analysis` | `source_aware_discovery` | 10,895 | yes |
| `cloud` | `aws` | 10,417 | yes |
| `cloud` | `azure` | 20,611 | yes |
| `cloud` | `gcp` | 7,938 | yes |
| `cloud` | `kubernetes` | 12,176 | yes |
| `coordination` | `root_agent` | 6,819 | yes |
| `coordination` | `source_aware_whitebox` | 2,154 | yes |
| `custom` | `api_spec_testing` | 3,233 | yes |
| `custom` | `dependency_cve_scanning` | 20,814 | yes |
| `custom` | `npx_confusion` | 16,748 | yes |
| `custom` | `source_aware_sast` | 8,350 | yes |
| `frameworks` | `django` | 10,895 | yes |
| `frameworks` | `fastapi` | 8,366 | yes |
| `frameworks` | `nestjs` | 12,273 | yes |
| `frameworks` | `nextjs` | 10,593 | yes |
| `frameworks` | `springboot` | 11,639 | yes |
| `protocols` | `graphql` | 8,923 | yes |
| `protocols` | `oauth` | 9,592 | yes |
| `reconnaissance` | `asset_discovery` | 10,436 | yes |
| `reconnaissance` | `infrastructure_lifecycle` | 14,500 | yes |
| `scan_modes` | `deep` | 7,355 | yes |
| `scan_modes` | `diff` | 4,102 | yes |
| `scan_modes` | `quick` | 3,104 | yes |
| `scan_modes` | `standard` | 4,024 | yes |
| `technologies` | `active_directory` | 16,412 | yes |
| `technologies` | `auth0` | 8,462 | yes |
| `technologies` | `electron_desktop_apps` | 10,826 | yes |
| `technologies` | `firebase` | 11,988 | yes |
| `technologies` | `grafana_prometheus` | 17,602 | yes |
| `technologies` | `llm_applications` | 23,732 | yes |
| `technologies` | `supabase` | 11,561 | yes |
| `tooling` | `agent_browser` | 21,081 | yes |
| `tooling` | `ffuf` | 3,347 | yes |
| `tooling` | `httpx` | 3,488 | yes |
| `tooling` | `hurl` | 4,832 | yes |
| `tooling` | `hypothesis` | 5,059 | yes |
| `tooling` | `katana` | 5,939 | yes |
| `tooling` | `naabu` | 2,911 | yes |
| `tooling` | `nmap` | 2,867 | yes |
| `tooling` | `nuclei` | 2,839 | yes |
| `tooling` | `opengrep` | 3,881 | yes |
| `tooling` | `python` | 4,102 | yes |
| `tooling` | `sqlmap` | 2,876 | yes |
| `tooling` | `subfinder` | 2,577 | yes |
| `vulnerabilities` | `agentic_system_security` | 16,690 | yes |
| `vulnerabilities` | `argument_injection` | 8,823 | yes |
| `vulnerabilities` | `authentication_jwt` | 8,447 | yes |
| `vulnerabilities` | `broken_function_level_authorization` | 6,720 | yes |
| `vulnerabilities` | `browser_security` | 13,793 | yes |
| `vulnerabilities` | `business_logic` | 9,269 | yes |
| `vulnerabilities` | `csrf` | 8,681 | yes |
| `vulnerabilities` | `header_injection` | 16,244 | yes |
| `vulnerabilities` | `http_request_smuggling` | 12,931 | yes |
| `vulnerabilities` | `idor` | 10,917 | yes |
| `vulnerabilities` | `information_disclosure` | 9,355 | yes |
| `vulnerabilities` | `insecure_deserialization` | 12,454 | yes |
| `vulnerabilities` | `insecure_file_uploads` | 9,544 | yes |
| `vulnerabilities` | `llm_prompt_injection` | 11,074 | yes |
| `vulnerabilities` | `mass_assignment` | 6,289 | yes |
| `vulnerabilities` | `nosql_injection` | 15,270 | yes |
| `vulnerabilities` | `open_redirect` | 6,673 | yes |
| `vulnerabilities` | `path_traversal_lfi_rfi` | 10,965 | yes |
| `vulnerabilities` | `prototype_pollution` | 7,424 | yes |
| `vulnerabilities` | `query_language_injection` | 10,091 | yes |
| `vulnerabilities` | `race_conditions` | 7,845 | yes |
| `vulnerabilities` | `rce` | 8,449 | yes |
| `vulnerabilities` | `semantic_confusion` | 15,074 | yes |
| `vulnerabilities` | `sql_injection` | 8,477 | yes |
| `vulnerabilities` | `ssrf` | 8,479 | yes |
| `vulnerabilities` | `ssti` | 19,294 | yes |
| `vulnerabilities` | `subdomain_takeover` | 8,481 | yes |
| `vulnerabilities` | `weak_password_detection` | 10,642 | yes |
| `vulnerabilities` | `xss` | 9,600 | yes |
| `vulnerabilities` | `xxe` | 7,385 | yes |

## Facts the importer can rely on

- **Frontmatter**: all 77 files open with a `---` block carrying `name` and `description`. Five files also carry a
  `template:` key: `analysis/counterevidence.md`, `analysis/source_aware_discovery.md`, `coordination/root_agent.md`,
  `scan_modes/diff.md`, `tooling/agent_browser.md`. 005A's manifest has no field for it, so the importer drops it and
  records the dropped key in the import summary rather than inventing a field.
- **Names**: no two skills share a basename across categories, so today no namespacing collision exists. FR-007 still
  requires case-insensitive uniqueness after namespacing; it is future-proofing, not a present problem.
- **Sizes**: the largest skill is 23,732 bytes (`technologies/llm_applications.md`), well under the 64 KB per-file cap.
  The whole tree is 755,299 bytes, and the largest category is `vulnerabilities` with 30 skills.
- **Reference-only overlap**: of the 10 reference-only skills, several are the only place certain tool tokens appear
  (for example `scan_modes` and `coordination` reference opengrep). Conversion rules therefore apply to the whole tree
  even though only 67 files ship.
