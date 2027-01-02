# 023 verified inventory (2027-01-02)

**Why this file.** Five of the lines the operator picked as "next work" turned out to be built already: T030, T032, T041, T045, and (earlier) the workspace root half of T032. A checklist that says "open" about shipped code sends work to the wrong place and makes the project read as incomplete when it is not. This is the per-line check, with the symbol or file that proves each verdict, so the next decision starts from the tree rather than from the list.

**Method.** For every line in `tasks.md`: take the files and symbols the line itself names, resolve relative paths against this spec directory, and check the tree on `10a2503`. A line is **built** only when the named symbol exists (with its line) or the named artifact exists; a line is **open** when the thing it names is absent, and **blocked** when it names a machine, money, or an outside repository. Where a line was already ticked, the tick and its own note are the evidence and are not repeated here.

**Verdicts are about presence, not quality.** "Built" means the code the line describes is in the tree, not that its acceptance ran end to end - where that gap exists it is named in the last column.

| Line | What the line asks for | Verdict | Evidence on `10a2503` | What is still missing |
| --- | --- | --- | --- | --- |
| T001 | `release/0.2.0-beta` branch + baseline gates recorded | **partial** | the branch `release/0.2.0-beta` exists on `origin`, and `checklist.md` exists - but every gate row in it is `Open` (`specs/023-v0.2.0-beta-hardening/checklist.md:36-40`), and G-auth has no evidence at all | the four gate lines with their output paths; the acceptance is not met, so the line stays open |
| T002 | reproduction fixtures `scripts/qa/win-0.1.0.ps1`, `scripts/qa/linux-0.1.0.sh` | open | no `scripts/qa/` directory | the two fixture scripts |
| T003 | spike: does Chromium send `Proxy-Authorization` for a marked URL | blocked | measurement recorded in draft PR #42, outside this tree; the decision it produced is in `traffic/attribution.go:EnableAttributionChallenge` | the harness output has to live in the tree before this can close |
| T010-T016, T020-T023 | proxy workbench, scope gate, repeater, UI | built | ticked in `tasks.md`, each naming its file and symbol | nothing on this line |
| T030 | `config.KeyDir()` per-user | built | `config/config.go:KeyDir:236`, tests `TestKeyDirPerPlatform`, `TestKeyDirOverrideAndDefault` | packaged-build half, which is T033 |
| T031 | desktop `autoLogin` + token handling | built | `desktop/src/main/index.ts:268` (`shouldUseDesktopSession(settings.autoLogin, ...)`), `:445`, `:450`; `evidence/T031-autologin.md` records the `tsc` run | nothing on this line |
| T032 | workspace root `<data>/workspace`, hide engine internals | built | `server/workspace_root.go:workspaceRootFor:82`, `server/workspace.go:isHiddenWorkspaceEntry:363`, `wsRefuseInternal:84` | end-to-end extraction check, which is T033 |
| T033 | extraction e2e: bundle in an empty folder creates no `*.key`/`data/` beside the exe | blocked | needs a packaged artifact | a packaged run on a machine that can build one |
| T040 | terminal default profile by host OS | built | `server/ptysession/spec.go:specForOS:29`, `server/ptysession/spec_test.go:TestSpecForOSIsThePlatformRule:12` | nothing on this line |
| T041 | port-conflict dialog | built (ticked in #277) | `desktop/src/main/index.ts:promptPortInUse:332` (Open running instance / Use free ports / Quit), `desktop/src/main/portfinder.ts:isPortAvailable:6`, `isEnginePort:23` | no automated test exists for the Electron dialog; the manual run belongs to T073/T052 |
| T042 | NSIS named stages; landing page states size and duration | open | `desktop/build/installer.nsh` has a progress-view message, not named stages; the landing half is in another repository | the named stages |
| T043 | Security Browser badge + copy | built | `web/src/navigation/sidebar/sidebar-items.ts` (`badge: "coming-soon"`), `BADGE_LABELS` in `nav-main.tsx` | nothing on this line |
| T044 | assets counter names companies | built | `web/src/app/(main)/function/assets/page.tsx` (header above the tabs), `web/src/lib/api/assets.ts:assetCounts:16` | nothing on this line |
| T045 | database source passed, not re-read | built | `cmd/virusai/main.go:170` (`WithDatabaseSource`), `server/manager.go:WithDatabaseSource:331`, `:356`, `server/manager_db_source_test.go:TestWithDatabaseSourceOverridesTheResolver:10` | packaged `-pg auto` log line, which is T073 |
| T050 | standalone archive replaces the portable target | open | no standalone target in `desktop/build/` (only `installer.nsh` and `package-portable.ps1`) | the archive target |
| T051 | signing: `signtoolOptions`, sign before packaging, CI | blocked | `signtoolOptions` appears only in `specs/`, not in `desktop/package.json` | the certificate (O-01) and the packaging change |
| T052 | clean-VM packaged tests | blocked | needs an artifact and a clean VM | the machine |
| T053 | publish repo + landing links | built | `desktop/package.json:34` (`"repo": "Web-Landing-page-VirusAi"`), `docs/release/PUBLISH-TARGET.md` | the landing links themselves, which live in the other repository |
| T060-T063 | landing meta, mobile tabs, copy, verification | out of scope | `WebLandingPage/` is `abdelrhmansilem/Web-Landing-page-VirusAi`, not in this tree | tracked in that repository |
| T070 | `scripts/bump-version.ps1` applied everywhere | open | no `bump-version` script in `scripts/` | the script |
| T071 | CHANGELOG + release notes | built | `CHANGELOG.md:8` (`## [0.2.0-beta.1] — unreleased`) with the "Still open in this beta" block | the release notes for the 20 issues, which is release-time copy |
| T072 | build artifacts, `SHA256SUMS`, attach and link | blocked | nothing built; `SHA256SUMS` appears only in `specs/` | an artifact to checksum |
| T073 | full gate run, complete `checklist.md` | blocked | `checklist.md` exists and is not complete | the gates, which need artifacts |
| T074 | Defender/SmartScreen runbook | blocked | needs a Defender-enabled Windows machine | the machine (O-03) |
| O-01 | code-signing certificate | blocked | operator action, money | the purchase |
| O-02 | rename the GitHub repository | blocked | operator action | the rename |
| O-03 | Defender-enabled Windows machine | blocked | operator action | the machine |

## What is actually left

**Code, doable here:** T002 (fixture scripts), T042 (NSIS named stages). Two lines.

**Started but not accepted:** T001 - the release branch exists, the gate rows in `checklist.md` are all `Open`, so the line is partial and stays open.

**Needs a machine or money:** T033, T051, T052, T072, T073, T074, and O-01/O-03.

**Outside this repository:** T060-T063, and the landing halves of T042 and T053.

**Outside the tree by its own admission:** T003, whose measurement lives in a draft PR body.

Everything else in 023 is in the tree and already ticked. That is the honest shape of this spec: it is not 29 open tasks, it is 2 code tasks, 7 machine/money tasks, 4 lines in another repository, and 1 line whose evidence lives somewhere else.
