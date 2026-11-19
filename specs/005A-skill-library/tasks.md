# Tasks - phase 005A: skill library

---

owner: chief

created: 2026-11-19

status: pending

---

One line per task. Fields: owner | input files | exact output path | done-criteria | out-of-bounds.

T-01 starts after 016 T-01 (roles). T-05 needs the selection reviewed first.

- [ ] T-01 builder | in: `skills/`, `server/assembly.go:31-99` | out: `skills/library.json`, `specs/005A-skill-library/manifest.schema.json` | done: every bundled skill has an entry with trust `first-party` and a real hash; schema validates the file | OOB: no skill content edit |

- [ ] T-02 builder (security-sensitive) | in: `skill.LoadDir`, T-01 schema | out: `cmd/skillimport/` (import, verify, remove, dry-run), `cmd/skillimport/*_test.go` | done: name regex, size caps, dedupe, frontmatter check, requirement resolution, secret scan without printing values, temp-dir copy | OOB: no network fetch, no auto-execution of skill scripts |

- [ ] T-03 builder | in: `server/assembly.go`, T-01 | out: degraded filtering, 200 cap, description-byte budget, `server/skill_manifest_test.go` | done: a degraded skill is absent from the agent list; cap warning at startup; description bytes under the budget | OOB: no change to the `Skill` tool contract |

- [ ] T-04 builder then UI owner | in: `web/src/components/skills/*`, platform skill endpoints | out: `specs/005A-skill-library/UI-HANDOFF.md` | done: page spec names widgets, fields and endpoints; remove and re-sync flows described | OOB: builder must not edit `web/**` |

- [ ] T-05 chief | in: corpus at `D:\skills`, phase 016 role list | out: `specs/005A-skill-library/SELECTION.md` | done: 40 selected with source, reason, roles, requirements; excluded candidates listed with reasons | OOB: no skill copied before the selection is approved |

- [ ] T-06 builder | in: T-05 | out: imported `skills/<name>/`, updated manifest | done: 50 total present, importer summary clean, second run idempotent | OOB: no edits inside an imported skill |

- [ ] T-07 builder | in: T-01..T-06 | out: `specs/005A-skill-library/verify/*.md` | done: one note per gate with command and output; includes the three bad-skill refusals and the traversal refusal | OOB: no claim without captured output |

- [ ] T-08 chief + qa | in: verify notes | out: `specs/005A-skill-library/QA.md` | done: every FR and SC evidenced or gap-listed | OOB: no ship claim while a gate is red |
