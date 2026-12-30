# Strix skill conversion rules (005B T003)

One rule per sandbox-only token named by T003, plus the frontmatter mapping the importer (T006) and body rewriting (T007)
apply. Each rule says what the token means in the source, what it becomes in the pack, and the evidence in this
repository that the replacement exists or does not.

Two facts decide most rules:

- VirusAI agents get a fixed tool set. `agent/toolcatalog.go` registers the browser tools
  (`browser_navigate`, `browser_click`, `browser_type`, `browser_text`, `browser_dom`, `browser_console`, `browser_key`,
  `browser_network`, `browser_screenshot`, `browser_scroll`, `browser_tabs`, `browser_wait`), the intercept proxy tools
  (`proxy_inspect`, `proxy_pending`, `proxy_decide`, `proxy_replay`, `proxy_send`, `proxy_rules_add`, `proxy_rules_list`,
  `proxy_rules_remove`), the terminal tools (`term_open`, `term_run`, `term_read`, `term_resize`, `term_close`), the file
  tools (`fs_read`, `fs_write`, `fs_edit`, `fs_list`, `fs_glob`, `fs_grep`), and the lifecycle tools (`agent_finish`,
  `goal_met`, `create_agent`, `wait_for_agents`, `send_message_to_agent`).
- The image carries the recon binaries. `Dockerfile` installs `nmap` from apt, `nuclei`, `httpx`, `subfinder`, `katana`,
  `ffuf`, `dalfox`, `trivy`, `interactsh-client` and `hurl` from pinned, checksum-verified releases, `sqlmap` from a
  pinned commit with a `/usr/local/bin/sqlmap` symlink, and `bbot` in its own venv. It is built
  `FROM python:3.12-slim-bookworm`, so `python3` is present. It does **not** install `naabu` and does **not** install
  `opengrep` or `semgrep`.

Rule format: the importer rewrites the body text; it never rewrites technical content beyond the token. Where no
equivalent exists, the skill is marked `degraded` with `unmet_binary` and is not listed to an agent (FR-005).

## Rules

### 1. `Caido` and `caido_api` -> the intercept proxy tools

Where: `Caido` in 3 files (`frameworks`, `tooling`); `caido_api` in 1 file (`tooling`).

Caido is Strix's intercepting proxy plus a Python API for it. VirusAI has the same capability as tools. Rewrite:

- `Caido` as a product name -> "the intercept proxy".
- `caido_api` and its four helpers -> the specific VirusAI tool. The module's real surface, read from
  `tooling/python.md`, is `list_requests`, `view_request`, `list_sitemap` and `scope_rules`. `list_requests` and
  `list_sitemap` (the captured-traffic and discovered-surface views) -> `proxy_inspect`; `view_request` -> `proxy_inspect`
  for the request itself and `proxy_replay` to repeat it; `scope_rules` -> `proxy_rules_add`/`proxy_rules_list`/
  `proxy_rules_remove`. `proxy_pending`/`proxy_decide` cover the intercept step, `proxy_send` a crafted request.
- Python scripts that only exist to drive `caido_api` are the one case where the conversion changes the shape of a
  snippet: the module does not exist here, so the script becomes tool calls, not Python. `tooling/python.md` is the file
  affected, and its non-proxy content (running Python through the shell) survives as rule 13.
- A paragraph that only documents Caido's UI or its Python client is replaced by a sentence naming the equivalent tool,
  not by a description of Caido.

### 2. `agent-browser` -> the browser tools

Where: 1 file (`tooling/agent_browser.md`).

Strix drives a browser through the `agent-browser` CLI. VirusAI exposes the same operations as tools. Rewrite each
command that has an equivalent: `open` -> `browser_navigate`, `get text`/`get html` -> `browser_text`, `snapshot` ->
`browser_dom`, `click` -> `browser_click`, `fill`/`type` -> `browser_type`, `press`/`keyboard` -> `browser_key`, `scroll`
-> `browser_scroll`, `wait` -> `browser_wait`, `tab` -> `browser_tabs`, `screenshot` -> `browser_screenshot`, `network`
-> `browser_network`, console output -> `browser_console`.

Some subcommands have no equivalent here: `eval`, `find`, `select`, `dialog`, `record`, `doctor`, `react`, and
`--session` multiplexing. The conversion does not invent tools for them and does not delete the sections that use them
(deleting content is rewriting beyond a token). It maps the subcommands it can, and each section that depends on an
unmapped subcommand gets a one-line note naming what is unavailable. If what remains is not a usable playbook, the skill
is marked `degraded` with `unmet_tool: agent-browser` rather than shipped as instructions an agent cannot follow.

### 3. `nmap` -> keep, run through the terminal tools

Where: 3 files (`technologies`, `tooling`, `vulnerabilities`).

`nmap` is installed in the image. Keep the binary name and the flags. Add that it runs through `term_run` (or `bash`),
because the agent has no dedicated nmap tool.

### 4. `sqlmap` -> keep, run through the terminal tools

Where: 1 file (`tooling`).

Installed at `/usr/local/bin/sqlmap` (pinned commit, verified at build). Keep the binary name and flags; runs through
`term_run`.

### 5. `nuclei` -> keep as a binary, do not promise a tool

Where: 7 files (`scan_modes`, `technologies`, `tooling`, `vulnerabilities`).

Installed. Keep the binary and its flags, run through `term_run`. Do **not** rewrite it to a `run_nuclei` tool: the only
`run_nuclei` in this repository is a fixture name in a test, not a registered agent tool. Naming a tool that does not
exist is exactly what FR-005 forbids.

### 6. `ffuf` -> keep, run through the terminal tools

Where: 2 files (`tooling`, `vulnerabilities`). Installed. Keep the binary and flags; runs through `term_run`.

### 7. `katana` -> keep, run through the terminal tools

Where: 2 files (`custom`, `tooling`). Installed. Keep the binary and flags; runs through `term_run`.

### 8. `subfinder` -> keep, run through the terminal tools

Where: 3 files (`reconnaissance`, `tooling`, `vulnerabilities`). Installed. Keep the binary and flags; runs through
`term_run`.

### 9. `naabu` -> degraded

Where: 3 files (`reconnaissance`, `tooling`).

Not installed in the image. Mark the skill `degraded` with `unmet_binary: naabu` and keep it out of the agent-facing
list. The conversion does **not** silently substitute `nmap`: a port scan through nmap is a different tool with different
output and a different flag set, and a skill that quietly changes tool is a skill an agent will misread. If the body's
port-scan step is incidental to a larger playbook, the importer records the degraded reason and leaves the text alone so
the skill can be fixed upstream.

### 10. `httpx` -> two different tools, decided by context

Where: 8 files (`frameworks`, `reconnaissance`, `tooling`, `vulnerabilities`).

- ProjectDiscovery's `httpx` CLI is installed. Keep it where the text uses CLI flags (`-u`, `-l`, `-silent`,
  `-status-code`, `-tech-detect`).
- Python's `httpx` library (`import httpx`, `httpx.Client`, `httpx.AsyncClient`) is a different thing. It is not the
  binary and must not be rewritten to it. Keep it as the Python library; the image's python has pip, so
  `pip install httpx` is a real option, and the skill may say so.

A rule that maps every `httpx` to the CLI would turn a Python snippet into a shell command. The importer decides per
occurrence by context, and the manifest records which decision a skill needed when it is ambiguous.

### 11. `opengrep` -> degraded

Where: 8 files across 5 categories (`coordination`, `custom`, `frameworks`, `scan_modes`, `tooling`); 6 of them are in
installable categories.

Not installed, and neither is `semgrep`, its upstream. Mark those skills `degraded` with `unmet_binary: opengrep`. The
`scan_modes` and `coordination` files are reference-only anyway, so the visible effect is 6 skills that stay out of the
pack until the binary is added or the playbook is rewritten around a capability VirusAI has.

### 12. `python` -> `python3`

Where: 20 files, all categories.

The runtime image is a Python 3.12 image, so `python3` exists and `python` may or may not resolve depending on the layer.
Rewrite a bare `python` in a command line to `python3`. Leave the language name and the word "Python" in prose alone, and
leave `python -m` alone beyond the binary name, because `python3 -m` is the same invocation.

### 13. `exec_command` -> `bash` or the terminal tools

Where: 3 files (`frameworks`, `tooling`, `vulnerabilities`).

`exec_command` is Strix's shell tool. VirusAI has `bash` and the `term_*` tools. Rewrite `exec_command` to `bash` (or
`term_run` where the skill is about a long-lived session). It is not in T003's original list but it appears in the same
sentences as tokens that are, and a conversion that leaves it ships a tool name that does not exist: the agent calls it,
gets no such tool, and retries. It is part of the rule set now, not a follow-up.

### 14. `trivy` -> keep as a binary, and name the database dependency

Where: 9 files across `frameworks`, `technologies`, `tooling`, `vulnerabilities` and `custom`.

Installed (`trivy` 0.77.0, pinned and checksum-verified). Keep the binary; it runs through `bash` like `nuclei`.

One thing the text has to carry, because it is a real runtime condition: `trivy` resolves its vulnerability database
from `ghcr.io` on first use, and it is not baked into the image. When that is unreachable the wrapper exits **3** and
says the database is unavailable - it never returns an empty report, because an empty report reads as "no
vulnerabilities". A skill that uses `trivy` says what to do in that case (mount a cache, or establish the finding another
way from the manifest and lockfile with `fs_read` and `bash`), rather than presenting a failed scan as a clean one.

### 15. `interactsh-client` -> keep as a binary, and name the egress dependency

Where: 6 files across `tooling`, `vulnerabilities`, `protocols` and `cloud`.

Installed (`interactsh-client` 1.4.1, pinned and checksum-verified). Keep the binary; it runs through `bash`.

The condition to state: by default it registers with the public interactsh servers (`oast.pro`, `oast.live`,
`oast.site`, `oast.online`, `oast.fun`, `oast.me`), so out-of-band confirmation needs egress. In a closed environment
the skill says to point it at a server the tester controls with `-s`, and if neither is possible it says the OAST step
cannot be run here - a blind injection playbook whose only confirmation is a callback must not ship as if the callback
were available.

### 16. `hurl` -> keep as a binary; `proxy_send` and `proxy_replay` remain the in-product path

Where: 2 files (`tooling`).

Installed (`hurl` 8.1.0, pinned and checksum-verified). Keep the binary for playbooks that depend on hurl's own
assertion syntax, which `proxy_send` cannot express. Where the step is only "replay this request", the proxy tools are
still the better answer inside a task, because the request is recorded and attributed there.

### 17. `ripgrep` -> keep

Where: 2 files. Installed in the image. Keep the binary; runs through `bash`.

### 18. `trufflehog` -> keep as a binary

Where: 5 files (`tooling`, `vulnerabilities`, `technologies`).

Installed (`trufflehog` 3.101.0, pinned and checksum-verified). Keep the binary; it runs through `bash`. Its scanning is
local by default, so it needs no credentials and no egress for a filesystem or git-history scan.

### 19. `gitleaks` -> keep as a binary

Where: 5 files (`tooling`, `vulnerabilities`, `cloud`).

Installed (`gitleaks` 8.30.1, pinned and checksum-verified). Keep the binary; it runs through `bash`. Same as trufflehog:
a local scan needs neither credentials nor network.

### 20. `aws`, `terraform`, `kubectl`, `gcloud`, `az` -> degraded by name

Where: `aws` in 5 files, `terraform` in 3, `kubectl` in 2, `gcloud` and `az` in 1 each; mostly `cloud` and `tooling`.

Not installed, and the decision is deliberate: these are large, they are useless without credentials that a local
workspace does not hold, and each one is another surface inside the image. Mark the skill `degraded` with
`unmet_binary: <name>` and keep it out of the agent-facing list. The conversion does not replace them with `bash` calls
that would fail at the same place.

### 21. `docker` -> degraded by name

Where: 3 files (`cloud`, `tooling`, `scan_modes`).

Not installed, and installing it would not help: a container cannot build or run containers here without a host daemon
and privileges the image does not have. Mark the skill `degraded` with `unmet_binary: docker`. A skill that says
"docker build" in this environment is a skill that cannot finish.

### 22. `jwt_tool`, `smbclient`, `impacket`, `hashcat`, `enum4linux`, `dirsearch`, `arjun` -> degraded by name

Where: one file each, across `protocols`, `tooling` and `vulnerabilities`.

Not installed. Each has a rule here so that none of them can reach a skill without a decision: mark the skill `degraded`
with `unmet_binary: <name>`. Adding any of them later is the same shape as the tools above - pinned, checksum-verified,
and its rule flips to "keep as a binary" in the same change.

### 23. `ps`, `nslookup` -> keep as binaries

Where: `ps` in 2 files (`vulnerabilities`, `cloud`), `nslookup` in 3 (`technologies`, `tooling`).

Both are installed through apt (`procps` provides `ps`, `dnsutils` provides `nslookup`), so keep them and let the
terminal tools run them. `ps -axo pid,ppid,user,command` is how the process-enumeration playbook reads a host, and
`nslookup` is the quick DNS check several skills use before reaching for `dig`.

### 24. `nxc`, `certipy`, `pipx` -> degraded by name

Where: `nxc` in 1 file (`technologies`), `certipy` in 1 (`technologies`), `pipx` in 3 (`cloud`, `frameworks`).

Not installed. `nxc` (netexec) and `certipy` are the Active Directory tooling the AD skill is built around, and `pipx`
is only used to install another tool at run time - neither a playbook that needs the binary nor an install step that
can be assumed to reach the network. Mark the skill `degraded` with `unmet_binary: <name>`.

`ntlmrelayx.py` in the same AD skill belongs to `impacket`, which rule 22 already degrades; it does not need a rule of
its own.

### 25. `uv`, `xargs` -> one keep, one degraded

Where: `uv` in 1 file (`tooling`), `xargs` in 1 (`tooling`).

- `xargs` is in the base image (`findutils`), so keep it; the terminal tools run it like any other shell utility.
- `uv` is not installed, and it is not a drop-in rewrite either: the only line that uses it is
  `uv pip install --python /app/.venv/bin/python <package>`, and that venv path does not exist here. Mark the skill
  `degraded` with `unmet_binary: uv` rather than rewriting it to a `pip install` that would install into a different
  interpreter than the line promises.

`view_image` in the agent-browser skill is that skill's own SDK call, covered by rule 2, not a binary.

## On rules 14-16 becoming fallbacks

The image now carries `trivy`, `interactsh-client` and `hurl` (2026-12-30), so rules 14-16 read "keep as a binary".
Nothing in the pack changed by hand to make that happen: the degraded decision is made from `PATH` at import time
(FR-005), so a binary that appears turns a rule from "unavailable" into a plain keep, and removing one again takes the
skills back out by the same mechanism. That is why the rules still spell out the runtime condition - database, egress,
assertion syntax - instead of stopping at "installed": a binary being present is not the same as its data being
reachable, and a skill that hides that difference is a skill an agent retries until it gives up.

## Rules that apply to every token

- **Code fences are rewritten too.** The spec's edge case is explicit: a tool reference inside a fence gets the same
  treatment as prose. There is no exemption for examples.
- **`finish_scan` and `agent_finish` are left as they are.** VirusAI provides `agent_finish`, and 018 owns the finish
  path; the importer must not rename them.
- **The degraded decision is made at import time from `PATH`, not from this document.** These rules say what to expect;
  if the binary is absent when the importer runs, FR-005 applies whatever this file says. If it is present, a skill this
  document calls degraded still imports as available, and the import summary says so.
- **Frontmatter mapping** (T006): `name` -> `id` (namespaced by category), `description` -> `description`, and the pack
  adds `pack: strix`, `source: usestrix/strix`, `source_ref: a1ccf77`, `license: Apache-2.0`, `sha256` of the source
  file, `imported_at`, plus `tags` and `roles` from the selection rules. The source `template:` key has no 005A field and
  is dropped, recorded in the import summary.
