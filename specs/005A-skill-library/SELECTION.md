# Selection - 50 skills for VirusAI

**Target**: 40 new + the 10 already bundled. **Status**: proposed, awaiting owner approval.

## Rules applied

1. Changes what an agent does on a target we actually test.

2. Carries payloads, tables or a concrete procedure, not principles alone.

3. No duplicate of a bundled skill.

4. Declares no unavailable MCP server, or is imported degraded with a stated requirement.

5. License acceptable for local use.

## Already bundled - keep (10)

Roles and requirements below feed the `first-party` entries in `skills/library.json` (T-05 addition).

| Name | Roles | Requirements |
|---|---|---|
| `api-recon` | recon, api | mcps: ScopeSentry, browser |
| `api-security` | web, api | mcps: ScopeSentry, browser |
| `bbot-recon` | recon | - |
| `codeaudit` | critic, validator | - |
| `edr-bypass-re` | infra | - |
| `patch-diff` | critic, validator | - |
| `php2shell` | web | - |
| `playwright-cli` | web | - |
| `rea` | mobile, infra | mcps: rea |
| `scopesentry` | recon | mcps: ScopeSentry |

## New selection (40)

Paths are relative to `D:\skills\Skills-Repos\`. `aih` = `Ai-Hunting\opencode\skills\`, `cbh` = `Claude-BugHunter\skills\`.

The Requirements column is what `skillimport` records and resolves (FR-004): `bins:` entries are checked against `PATH`, `mcps:` against the registered MCP servers; anything unresolved marks the skill `degraded`. `-` means the skill is pure procedure over HTTP-level tools the platform already ships — no hard external requirement.

| # | Name | Source | Roles | Requirements | Why it earns a slot |
|---|---|---|---|---|---|
| 1 | `aih-recon` | aih `aih-recon` | recon | - | the recon gate, scope lock and evidence standard the other playbooks assume |
| 2 | `aih-subdomain-enumeration` | aih `aih-subdomain-enumeration` | recon | - | passive and active enumeration with dedupe and wildcard handling |
| 3 | `hunt-source-leak` | cbh `hunt-source-leak` | recon, web | - | source maps, `.git`, dotenv files, build manifests - unlocks surface nothing else finds |
| 4 | `hunt-spa-api` | cbh `hunt-spa-api` | recon, api | - | maps an SPA bundle to its backend routes, then tests them for missing auth |
| 5 | `aih-idor` | aih `aih-idor` | web, api | - | object-level authorization with two-account proof |
| 6 | `aih-auth-bypass` | aih `aih-auth-bypass` | web | - | forced browsing, header and path tricks, legacy endpoint matrix |
| 7 | `aih-xss` | aih `aih-xss` | web | - | server and DOM sinks, context-aware payloads |
| 8 | `aih-sqli` | aih `aih-sqli` | web, api | - | error, union and time-based with ORM and WAF notes |
| 9 | `aih-ssrf` | aih `aih-ssrf` | web, api, cloud | - | metadata endpoints and filter bypass tables, OOB confirmation |
| 10 | `aih-file-upload` | aih `aih-file-upload` | web | - | extension, magic-byte and polyglot bypass table |
| 11 | `aih-business-logic` | aih `aih-business-logic` | web | - | workflow, quantity and state-machine abuse |
| 12 | `hunt-http-smuggling` | cbh `hunt-http-smuggling` | web, infra | bins: curl | CL.TE and H2 variants with a confirmation procedure |
| 13 | `hunt-host-header` | cbh `hunt-host-header` | web | - | reset-link poisoning and cache-key routing, chain to ATO |
| 14 | `hunt-cache-poison` | cbh `hunt-cache-poison` | web, infra | - | unkeyed input discovery and cache deception |
| 15 | `aih-api-testing` | aih `aih-api-testing` | api | - | the API-first playbook: schema, auth map, object checks |
| 16 | `aih-graphql` | aih `aih-graphql` | api | - | introspection, field authorization, batching abuse |
| 17 | `aih-jwt` | aih `aih-jwt` | api, web | - | alg confusion, key handling and claim trust |
| 18 | `aih-oauth` | aih `aih-oauth` | api, web | - | redirect_uri, state and PKCE failure modes |
| 19 | `hunt-springboot` | cbh `hunt-springboot` | plat, web | - | actuator surface and SpEL paths, common in enterprise targets |
| 20 | `hunt-nodejs` | cbh `hunt-nodejs` | plat, web | - | prototype pollution to sink, Express trust-proxy mistakes |
| 21 | `hunt-laravel` | cbh `hunt-laravel` | plat, web | - | debug-mode leakage, Ignition, signed-URL abuse |
| 22 | `hunt-nextjs` | cbh `hunt-nextjs` | plat, web | - | server actions, middleware bypass, image-proxy SSRF |
| 23 | `hunt-aspnet` | cbh `hunt-aspnet` | plat, web | - | ViewState and machineKey, trace and elmah disclosure |
| 24 | `hunt-saml` | cbh `hunt-saml` | infra, idn | - | signature wrapping, comment injection, audience gaps |
| 25 | `hunt-deserialization` | cbh `hunt-deserialization` | infra, web | - | the gadget-chain decision tree per runtime |
| 26 | `hunt-k8s` | cbh `hunt-k8s` | infra, cloud | - | kubelet and API-server primitives, token abuse |
| 27 | `hunt-cloud-misconfig` | cbh `hunt-cloud-misconfig` | cloud | - | bucket, serverless and metadata checks with validation rules |
| 28 | `hunt-cicd` | cbh `hunt-cicd` | cloud, infra | - | workflow injection, runner poisoning, OIDC trust abuse |
| 29 | `hunt-websocket` | cbh `hunt-websocket` | web | - | CSWSH and missing per-message authorization |
| 30 | `hunt-llm-ai` | cbh `hunt-llm-ai` | ai | - | prompt injection, tool exfiltration, system-prompt extraction |
| 31 | `hunt-rag-vector` | cbh `hunt-rag-vector` | ai | - | corpus poisoning and cross-tenant vector access |
| 32 | `hunt-ato` | cbh `hunt-ato` | idn, web | - | the nine takeover paths and how to prove each |
| 33 | `hunt-mfa-bypass` | cbh `hunt-mfa-bypass` | idn | - | enforcement gaps and OTP weaknesses |
| 34 | `hunt-session` | cbh `hunt-session` | idn, web | - | fixation, invalidation, token rotation |
| 35 | `apk-redteam-pipeline` | cbh `apk-redteam-pipeline` | mobile | bins: jadx | acquisition, decompile, secrets, exported components |
| 36 | `cloud-iam-deep` | cbh `cloud-iam-deep` | cloud | bins: aws, az, gcloud | what a leaked key grants and how to escalate |
| 37 | `triage-validation` | cbh `triage-validation` | critic, validator, rep | - | the 7-question gate; the standard phase 016 enforces in code |
| 38 | `report-writing` | cbh `report-writing` | rep | - | impact-first structure, CVSS, title formula |
| 39 | `evidence-hygiene` | cbh `evidence-hygiene` | rep, validator | - | cookie and PII redaction before any screenshot or HAR |
| 40 | `security-arsenal` | cbh `security-arsenal` | web, api, infra | - | payload and bypass tables in one place, used by the class skills |

## Adjacent skills consulted, not imported

These inform prompts or the role split, but adding them to the `Skill` list would duplicate a bundled skill or blur a role:

- `hunt-misc`, `hunt-rce`, `hunt-xss`, `hunt-sqli`, `hunt-ssrf`, `hunt-oauth`, `hunt-graphql`, `hunt-idor`, `hunt-file-upload`, `hunt-open-redirect`: the `aih-*` versions own the workflow; importing both would give the model two competing procedures for one class.

- `bb-methodology`, `bug-bounty`, `bb-local-toolkit`: workflow orchestrators that assume a human-driven session; VirusAI has its own planner.

- `triage-validation` is imported; `28-triage-validation` in the numbered set is the same content and is not.

- `osint-methodology`, `offensive-osint`, `recon-scope-triage`: strong, but they describe an operator workflow; the recon role gets `aih-recon` plus the platform tools instead. Re-open if recon quality is judged insufficient.

- `SecuritySkills/*` (50): defensive engineering. Useful to the product as hardening guidance, not as agent behaviour on a live target. Three are worth a second look later: `threat-modeling`, `secrets-management`, `sbom-analysis`.

## Excluded outright

- `meme-coin-audit`, `web3-audit`: no smart-contract scope in this product.

- `enterprise-vpn-attack`, `vmware-vcenter-attack`, `m365-entra-attack`, `okta-attack`: appliance-specific and high-collateral; they belong behind an explicit engagement decision, not in the default library.

- `hunt-clickjacking`, `hunt-html-injection`, `hunt-captcha-bypass`, `hunt-ntlm-info`, `hunt-exceptional-conditions`: low-value alone; their useful parts are already inside the class skills.

- `ios-redteam-pipeline`: no iOS host toolchain on this machine.
