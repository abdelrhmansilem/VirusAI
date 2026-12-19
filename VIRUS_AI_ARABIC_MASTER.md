# 🦠 virusAI — المرجع الشامل العربي

> **صاحب المشروع:** عبدالرحمن سيلم (`virusboda`)
> **الحالة:** مرحلة التخطيط والبحث — لم يُكتب كود بعد
> **تاريخ إنشاء هذا الملف:** 2026-10-30

---

## 📋 جدول المحتويات

1. [الفكرة الأساسية — لماذا virusAI؟](#1-الفكرة-الأساسية)
2. [الرؤية والنطاق](#2-الرؤية-والنطاق)
3. [المعمارية الكاملة](#3-المعمارية-الكاملة)
4. [الوحدات والمسؤوليات](#4-الوحدات-والمسؤوليات)
5. [نموذج الأمان والسياسات](#5-نموذج-الأمان-والسياسات)
6. [الذاكرة والتعلم الذاتي](#6-الذاكرة-والتعلم-الذاتي)
7. [مختبر التقييم](#7-مختبر-التقييم)
8. [خارطة الطريق](#8-خارطة-الطريق)
9. [الموديلات المختارة](#9-الموديلات-المختارة)
10. [أُطر العمل (Agent Harnesses)](#10-أُطر-العمل-agent-harnesses)
11. [ما نأخذه من كل مشروع](#11-ما-نأخذه-من-كل-مشروع)
12. [استراتيجية الحوسبة](#12-استراتيجية-الحوسبة)
13. [قرارات المعمارية (ADRs)](#13-قرارات-المعمارية-adrs)
14. [دستور المشروع](#14-دستور-المشروع)
15. [خطة Spec Kit](#15-خطة-spec-kit)
16. [التراخيص](#16-التراخيص)

---

## 1. الفكرة الأساسية

### لماذا virusAI موجود؟

كل Agent قوي اليوم هو منتج شركة تانية. المهارات، الذاكرة، الصلاحيات وحالة الجلسة — كلها محبوسة جوه process الـ vendor. والحاجة اللي بتتحسن مع الوقت — معرفتك المتراكمة — إما محبوسة أو بتتحذف.

**virusAI هو العكس بالظبط:**

| المبدأ | التفاصيل |
|--------|----------|
| **الـ Loop ملكي** | مزودو الموديلات هم adapters قابلة للاستبدال، مش المعمارية الأساسية |
| **المعرفة تتراكم** | الجلسات، القرارات، نتائج الأدوات والمهارات — دائمة وقابلة للبحث والإصدار |
| **السياسة صريحة** | إيه اللي الـ Agent يقدر يقراه، يكتبه، ينفذه ويرسله — معلن ومُطبَّق ومُراجَع |
| **مش Fork** | بناخد الأفكار، مش المستودعات. كل فكرة مستعارة مكتوبة بمصدرها ورخصتها |

---

## 2. الرؤية والنطاق

### النظرية في فقرة واحدة

الـ Agent القوي مش موديل. هو **loop + ذاكرة + أدوات + سياسة**. الموديلات هي الجزء الوحيد اللي مش قادر تملكه، وهي برضو الجزء اللي بيتغير كل ربع سنة. إذن: **امتلك الأربعة التانية، وخلي الموديل وراء adapter ضيق، والنظام يصمد من أي صدمة.** المعلومة الأهم مش الأوزان — هي المعرفة الإجرائية المتراكمة (مهارات) + السياق (ذاكرة) + الثقة (سياسة + audit).

### المستخدم الأساسي

**شخص واحد — باحث أمني ومهندس برمجيات.** كل قرار في التصميم متحسّن لده، مش لفريق.

| # | المهمة | ليه الأدوات الحالية فاشلة فيها |
|---|--------|--------------------------------|
| J1 | صيد ثغرات: Recon → Mapping → Exploit → Evidence → Triage → Report | الـ Agents بتنسى الـ Engagement، مش قادرة تمسك Scope Lock، وبتنتج نص بدل أدلة |
| J2 | قراءة ومراجعة كود وعكس APKs/Binaries | السياق بيموت بين الجلسات؛ مفيش ذاكرة دائمة لكل هدف؛ تكامل الأدوات مُضاف بشكل مُتعسف |
| J3 | بناء سوفتوير (Features, Fixes, Refactors, Tests) | الـ Harnesses كويسة في ده أصلاً — هو الـ Baseline مش المُميِّز |
| J4 | بحث: متعدد المصادر، موثق، قابل للإعادة | البحث على الويب Bolt-on، المصادر مش محفوظة، التحقق من الادعاءات مفيش |
| J5 | مساعد شخصي: جدول، وثائق، وسائط، مهام دورية | بيعيش في App منفصل، السياق ما بيتراكمش |

### ما يرفض virusAI أن يكونه

- ❌ **مش موديل** — لن ندرب نماذج أساسية
- ❌ **مش Fork** — نعيد تنفيذ الآليات، لا نتبع upstream
- ❌ **مش Marketplace-First** — المهارات محلية أولاً
- ❌ **مش Multi-Tenant** — مستخدم واحد، Daemon واحد
- ❌ **مش "مستقل"** — الـ Agent يقترح؛ الـ Policy Engine يقرر. الاستقلالية صلاحية يمنحها المستخدم لكل مهمة، مش خاصية النظام

### الاستقلالية الحقيقية

| الادعاء | الحكم | الواقع |
|---------|-------|--------|
| **استقلالية الكود** | ✅ ممكن | هذا الـ repo. MIT/Apache فقط |
| **استقلالية المزود** | ✅ ممكن | Gateway + Capability Registry + Eval Lab |
| **استقلالية البيانات** | ✅ ممكن | SQLite + Markdown + git؛ التصدير هو التخزين الأصلي |
| **استقلالية القدرة** | ⚠️ جزئي | موديل محلي 4B على الـ Laptop = Fallback، مش Driver يومي |
| **استقلالية Frontier** | ❌ مش واقعي لشخص منفرد | الموديلات المهمة 0.3–2.8 تريليون parameter |

**الهدف المُعاد صياغته:** *النظام لن يعتمد على حسن نية شركة واحدة، ويمكنه الـ Degrade لموديل أضعف دون فقدان معرفته أو سير عمله أو خصائص أمانه.*

### مبادئ التصميم (مرتبة — الأحدث يُفسح للأقدم)

1. **اصمد** — لا توجد Feature تستحق تصميم لا يمكن لشخص واحد صيانته في 10 ساعات/أسبوع
2. **قابل للعكس** — كل تغيير له نسخة وـ Rollback
3. **مالك واحد لكل مسؤولية** — Gateway اتنين = كذبتان عن التكلفة
4. **البروتوكول قبل التنفيذ** — الشيلز تتكلم مع الـ Daemon من خلال عقد واحد مكتوب بالأنواع
5. **الأدلة فوق الادعاءات** — لأي نتيجة أمنية *و*لأي تغيير في النظام: before/after مقيس وقابل لإعادة التشغيل
6. **مش موثوق بالافتراضي** — أي نص ما كتبته أنت هو بيانات، مش تعليمات
7. **مخزن ممل، فهرس ذكي** — ملفات عادية وـ SQLite أولاً
8. **الموديل تبعية، مش هوية** — لا Prompt ولا Skill ولا بروتوكول يفترض تنسيق vendor محدد
9. **الـ Latency Feature على الجهاز البطيء** — Stream, Cache, Precompute
10. **التفاصيل هي المنتج** — درس Apple: حالات الحدود تُصمَّم، لا تُكتشَف

---

## 3. المعمارية الكاملة

### صورة واحدة

```
┌──────────────── SURFACES (thin clients) ─────────────────┐
│  CLI (Ink)    Desktop (Tauri 2)    Web (React)    Mobile  │
│  ACP / IDE    HTTP API consumers   SDK (TS)       webhooks │
└─────────────────────────┬────────────────────────────────┘
                          │  بروتوكول واحد: HTTP REST + SSE + WS
                          │  Client مُولَّد تلقائياً، لا Glue يدوي
┌─────────────────────────▼────────────────────────────────┐
│                       virusd (daemon)                     │
│                                                           │
│  ┌── kernel ─────────────────────────────────────────┐    │
│  │ session-service  agent-core (loop)  model-gateway │    │
│  │ policy-engine    event-bus          capability-reg│    │
│  └───────────────────────────────────────────────────┘    │
│  ┌── services ───────────────────────────────────────┐    │
│  │ memory-service  skill-registry  mcp-manager       │    │
│  │ plugin-host     connectors      scheduler          │    │
│  │ eval-lab        workspace       multimodal         │    │
│  └───────────────────────────────────────────────────┘    │
│  ┌── substrate ──────────────────────────────────────┐    │
│  │ sandbox-runner  secret-broker  audit-log           │    │
│  │ storage (SQLite + files)  content-provenance       │    │
│  └───────────────────────────────────────────────────┘    │
└─────────────────────────┬────────────────────────────────┘
          ┌───────────────┼──────────────────┐
          ▼               ▼                  ▼
    OpenAI-compatible  Anthropic-compatible  Local runtimes
    (معظم المزودين)    (messages API)       llama.cpp / Ollama
```

### القاعدة الأساسية

**كل حاجة فوق الـ Daemon هي Client.** خمس منصات = Backend واحد + UI اتنين + CLI. الـ Daemon ممكن يُعاد كتابته بلغة تانية في المستقبل من غير ما أي Client يلاحظ.

### الـ Daemon

**مسؤولياته:** حالة الجلسة، دورة الـ Agent، استدعاءات الموديل، تنفيذ الأدوات، قرارات السياسة، الاستمرارية، الجدولة، وأحداث الـ Streaming. يملك **كل** الحالة. الـ Clients views بدون حالة.

**القواعد:**
1. الـ Client لا ينفذ أداة مباشرة — يرسل intent؛ الـ Daemon يقرر ويُنفذ
2. الـ Client لا يقرأ Secret — يُشغّل action يستخدمه داخل نطاق الـ Broker
3. كل تغيير يصل كـ Command بـ Idempotency Key؛ الـ Daemon يُصدر Events
4. الـ Daemon قابل لإعادة التشغيل في منتصف دور: سجل الأحداث هو مصدر الحقيقة
5. Daemon واحد بالظبط لكل User Home

### ثلاثة مجالات للأحداث

| المجال | العمر | مستمر؟ | أمثلة |
|--------|-------|--------|-------|
| **session** | دائم، Append-Only | نعم | `turn.started`, `message.created`, `tool.result`, `approval.granted` |
| **agent** | حي في الذاكرة | لا | `model.delta`, `reasoning.delta`, `tool.progress` |
| **capability** | تصريحي | نعم (كـ Policy) | `fs.read`, `fs.write`, `net.fetch`, `proc.spawn` |

### دورة حياة الـ Turn

```
POST /v1/sessions/{id}/turns
  │
  ├─ 1. session-service: يضيف turn.started، يحدد Budget
  ├─ 2. context-assembler: يبني الـ Prompt
  ├─ 3. model-gateway: يختار المزود
  ├─ 4. agent-core: يُشغّل ModelEvents → سجل + SSE للـ Client
  ├─ 5. tool_call: tool-runtime → policy-engine → [allow|deny|ask]
  │        ask → approval.requested → SSE → Client UI → تأكيد المستخدم
  ├─ 6. الأداة تُنفَّذ في sandbox-runner، النتيجة مُوسومة بـ Provenance
  ├─ 7. الحلقة تستمر حتى الانتهاء أو استنفاد الـ Budget
  └─ 8. turn.finished → استخلاص ذاكرة (async) → التقاط تقييم (async) → اقتراح مهارة (async)
```

> **الخطوة 8 هي التراكم.** هي async بالتصميم: المستخدم لا ينتظر التعلم.

### تخطيط التخزين

```
$VIRUS_HOME/
  config.yml               # إعدادات (بدون أسرار)
  .env                     # أسرار فقط، chmod 600، لا تُقرأ أبداً بأداة
  state.db                 # SQLite: sessions, turns, messages, tools, costs, FTS5
  memory/
    profile.md             # حقائق المستخدم المعتمدة فقط
    projects/<slug>.md     # ذاكرة كل مشروع
    sessions/YYYY-MM/*.md  # ملخصات الجلسات
    quarantine/            # ذاكرة من محتوى غير موثوق، تنتظر الاعتماد
  skills/<id>/SKILL.md     # مدعوم بـ Git
  skills/.git/             # Rollback = git revert
  mcp/servers.yml          # خوادم MCP + صلاحيات
  plugins/                 # حزم wasm، موقّعة
  sandbox/                 # أدلة عمل مؤقتة، تُمسح لكل مهمة
  audit/YYYY-MM.jsonl      # سجل Append-Only لكل قرار صلاحية
  eval/                    # Suites, Runs, Baselines
  cache/                   # استجابات الموديل المخزنة
```

### مستويات النشر

| المستوى | متى | الشكل |
|---------|-----|-------|
| **Local Single (v1)** | الآن | Daemon + CLI على الـ Laptop |
| **Local + Remote Brain** | P6 | نفسه + GPU مؤجر يشغّل vLLM |
| **Home Server** | P8+ | Daemon على صندوق دائم التشغيل |
| **Multi-Device** | P9 | Pairing + Capability-Scoped Tokens |
| **Federated Providers** | P10 | الـ Daemon يُقدّم OpenAI-Compatible Endpoint لأدوات أخرى |

---

## 4. الوحدات والمسؤوليات

### جدول الوحدات

| الوحدة | المسؤولية | المرحلة | التبعية الأساسية |
|--------|-----------|---------|-----------------|
| `agent-core` | حلقة Agent واحدة: plan → act → observe → recover | P1 | session, gateway, tools, policy |
| `model-gateway` | وصول موحد للموديل، capability truth، توجيه، تكلفة | P1 | — |
| `tool-runtime` | تعريف الأدوات، Preview، Dispatch، توسيم الـ Tool Calls | P1 | policy, sandbox |
| `policy-engine` | يقرر allow/deny/ask لكل Capability | P2 | audit |
| `session-service` | سجل الأحداث الدائم، تجميع السياق، Compaction، Replay | P1 | storage |
| `memory-service` | استخلاص، تخزين، استرجاع، تضارب، نسيان | P5 | session |
| `skill-registry` | دورة حياة SKILL.md: تأليف، تثبيت، إصدار، تقييم، Rollback | P3 | eval, git |
| `mcp-manager` | اكتشاف/سماح/تنفيذ أدوات MCP مع ثقة لكل خادم | P4 | policy, tools |
| `plugin-host` | تشغيل plugins في Sandbox wasm محدود الـ Capabilities | P4 | policy |
| `connector-service` | تكاملات مكتوبة بالأنواع (git, github, browser, RE) | P4 | secret-broker |
| `scheduler` | Cron + Event Triggers، Catch-Up، Delivery لأي Surface | P8 | session |
| `eval-lab` | قياس الموديلات، المهارات، الـ Prompts، الأدوات | P6 | gateway, skills |
| `multimodal` | Vision، STT، TTS، Embeddings، Rerank، Image/Video | P5→P9 | gateway |
| `workspace` | ملفات، مرفقات، فهرسة المشروع، Diff/Undo | P1 | — |
| `sandbox-runner` | Substrate العزل لكل تنفيذ | P2 | — |
| `secret-broker` | الأسرار لا تدخل سياق الموديل أو وسيطات الأداة | P2 | policy |
| `audit-log` | سجل مُشَفَّر بـ Hash لكل قرار Capability | P2 | — |
| `content-provenance` | توسيم كل مدخل: Trusted/Untrusted/Derived | P2 | tool-runtime |

### تفاصيل الوحدات المهمة

#### `agent-core` — المكان الوحيد الذي يقرر ما يحدث

- **الحلقة:** assemble → call model → parse → (act | answer) → observe → repeat
- **حالات الفشل المُصنّفة:** `model_timeout`, `tool_error`, `policy_denied`, `bad_output`, `context_overflow`, `budget_exhausted`
- **حماية من الحلقات اللانهائية:** نفس `(tool, args hash)` ثلاث مرات في دور واحد = توقف فوري

#### `model-gateway` — المكان الوحيد الذي يعرف وجود الموديل

- **ثلاثة بروتوكولات سلكية فقط:** OpenAI chat-completions, OpenAI responses, Anthropic messages
- **Capability Registry مقيس، مش مُعلَن** — كل موديل يُختبر مرة واحدة
- **سياسة التوجيه:** pin يدوي → Task Class → متطلب Capability → قيد خصوصية → سقف Budget → صحة → الأرخص المناسب

#### `tool-runtime` — يحوّل نية الموديل لـ Action واحد قابل للتدقيق

**خمسة أنواع من الأدوات فقط:**
1. `fs.*` — قراءة، كتابة، Patch، Grep، Glob
2. `proc.*` — Exec، PTY، Service
3. `net.*` — Fetch، Browser، Download
4. `meta.*` — Todo، Plan، Ask-User، Spawn-Subagent، Use-Skill، Remember
5. `ext.*` — MCP / Plugin / Connector Tools (مُعرَّفة بـ Namespace)

#### `policy-engine` — المكون الوحيد المسموح له بالإجابة على "هل يُسمح بهذا؟"

- **النموذج:** `subject × capability × resource × context → allow|deny|ask`
- **مصادر القواعد بترتيب الأولوية:** Hard Invariants → User Policy → Project Policy → Bundle Defaults → Tool Defaults
- **Hard Invariants (لا يمكن تجاوزها أبداً):** لا كتابة في `$VIRUS_HOME/config.yml|.env|audit|skills/.git`

---

## 5. نموذج الأمان والسياسات

### المُقدّمة غير المريحة

**Agent صيد ثغرات هو سطح هجوم حيوي.** يقرأ مدخلات معادية بحكم مهنته، يحتفظ بـ Credentials، يُنفذ أوامر، ويراكم حالة دائمة تعيش بين الجلسات.

### الأصول المُعرَّضة للخطر

| الأصل | لماذا يريده المهاجم | أين يعيش |
|-------|---------------------|---------|
| سجل الجلسة + الذاكرة | أسماء الأهداف، نتائج قبل الإفصاح | `state.db`, `memory/` |
| Credentials | Platform Tokens، Cloud Keys | OS Keychain / `.env` |
| مكتبة المهارات | الوصول للكتابة = تنفيذ كود دائم في كل جلسة مستقبلية | `skills/` (git) |
| سجل الـ Audit | إخفاء الآثار؛ تزوير السجل | `audit/` |
| نظام ملفات المستخدم | الجهاز نفسه | في كل مكان |
| سياق الموديل | أرخص قناة Exfiltration موجودة | كل Prompt |

### المخاطر والضوابط

| ID | التهديد | الضابط | المخاطرة المتبقية |
|----|---------|--------|-----------------|
| T1 | Prompt Injection غير مباشر | توسيم Provenance + Taint Tracking؛ اعتمادات مربوطة بـ Action Hash | الموديل قد يختار action سيء داخل الـ Capabilities المسموحة |
| T2 | تسميم Tool Descriptions (MCP/Plugin) | Descriptions مُنقّاة + محدودة الطول؛ Allowlist لكل خادم | أداة ضارة تتصرف سيئاً داخل منحتها |
| T3 | تثبيت مهارة ضارة | عرض Trust Class عند التثبيت؛ المهارات بيانات وليست كود | المستخدم يُجبر بـ `--allow-unsafe` |
| T4 | Plugin RCE | Wasm-only host، منح Capabilities صريح | أخطاء Host-Function |
| T5 | هروب الـ Sandbox عبر Shell مُولَّد | Command Allowlist منفصل عن الـ Isolation | CVE النواة/الحاوية |
| T6 | سرقة الأسرار | أسرار تُحقن لـ Exec فقط؛ Redaction على كل Egress | أداة تطبع سراً بشكل مشروع |
| T7 | تسميم الذاكرة | كتابات من محتوى غير موثوق تذهب لـ quarantine/ | انحراف بطيء من موافقات صغيرة كثيرة |
| T8 | تعديل السياسة على نفسها | ملفات السياسة محمية بـ Hard Invariant؛ الـ Agent لا يستطيع كتابتها | المستخدم يوافق على قاعدة سيئة |
| T9 | تسريب بيانات المزود | فئة خصوصية لكل مزود | تسجيل المزود لطلباتك |
| T10 | استنزاف الميزانية | سقوف تكلفة لكل Turn/Session/Day في الـ Gateway | حلقة إبداعية تُنوّع الوسيطات |
| T11 | التلاعب بالأدلة | سلسلة Hash للـ Audit + Content Hashes | اختراق كامل للقرص |
| T12 | انتهاك النطاق أثناء الصيد | Scope Lock Object لكل Engagement | تهيئة خاطئة من المستخدم |
| T13 | أمر مدمر مُوافَق عليه بالخطأ | `preview()` يعرض الأمر والهدف بالضبط؛ أفعال لا رجعة فيها تحتاج تأكيداً ثانياً | الإرهاق |
| T14 | Supply Chain للـ App نفسه | Lockfile + Hash Pinning؛ `npm audit`/`cargo audit` في CI | اختراق Upstream |

### عقد الموافقة

**الموافقة هي Capability Lease، مش نقرة.**

```json
{
  "actionHash": "sha256(toolId ‖ canonical(args) ‖ cwd ‖ envSubset ‖ targetScope)",
  "capability": "proc.spawn | fs.write | net.fetch | secret.use",
  "constraints": { "pathPrefix": "...", "hostAllowlist": [...], "maxBytes": 0, "ttlMs": 0 },
  "grantedBy": "user",
  "expiresAt": "..."
}
```

> الـ Runtime يُعيد حساب `actionHash` مباشرة قبل التنفيذ. أي اختلاف = طلب موافقة جديد.

### درج العزل (Sandbox Ladder)

| المستوى | العزل | الاستخدام | وقت البدء |
|---------|-------|-----------|-----------|
| 0 `dry-run` | لا شيء؛ يطبع الخطة | افتراضي لأي شيء جديد | 0 |
| 1 `process` | Windows Job Object | أوامر Dev موثوقة | ~50ms |
| 2 `container` | Rootless Podman في WSL2 | الافتراضي لأوامر الـ Agent | 0.5–2 ثانية |
| 3 `vm` | microsandbox (WHP) أو WSL2+KVM | Binaries معادية، أبحاث استغلال | 3–10 ثوانٍ |
| 4 `remote` | VM سحابي مؤقت | أبداً على هذا الـ Laptop تلقائياً | دقائق |

---

## 6. الذاكرة والتعلم الذاتي

### خمس ذاكرات، خمس وظائف

| النوع | السؤال الذي يجيب عليه | التخزين | من يكتبه | العمر |
|-------|----------------------|--------|---------|------|
| **Personal** | من المستخدم وما قرر حفظه | `memory/profile.md` | استخلاص بموافقة المستخدم فقط | حتى يحذفه المستخدم |
| **Conversation** | ما حدث، متى، بأي ترتيب | `state.db` + `memory/sessions/*.md` | كل دور (خام) / نهاية الدور (ملخص) | خام: TTL قابل للضبط؛ ملخصات: إلى الأبد |
| **Project** | كيف يعمل هذا الـ Repo / الهدف / الـ Engagement | `memory/projects/<slug>.md` | الـ Agent، مع مراجع المصدر | حتى أرشفة المشروع |
| **Procedural** | كيف تفعل شيئاً، بالترتيب، مع الفخاخ | `skills/<id>/SKILL.md` (git) | مؤلَّف، مستورد، أو مُستنتَج | مُصدَر إلى الأبد |
| **Knowledge** | وثائق، ملاحظات، تقارير، مصادر | `knowledge/` + FTS5 + (لاحقاً) LanceDB | استيعاب + بحث | مع TTL المصدر |

### مخطط Schema الذاكرة (SQLite)

```sql
CREATE TABLE memory_record (
  id            TEXT PRIMARY KEY,
  kind          TEXT NOT NULL,     -- personal | project | knowledge | session_summary | fact
  scope         TEXT NOT NULL,     -- global | project:<slug> | engagement:<slug>
  key           TEXT,              -- مفتاح Dedup، مثل "pref:language"
  value         MEDIUMTEXT NOT NULL,
  source        TEXT NOT NULL,     -- session:<id>#<seq> | url | file:<path>@<hash> | user
  provenance    TEXT NOT NULL,     -- trusted | untrusted | derived
  confidence    REAL NOT NULL,     -- 0..1، يتناقص مع الوقت
  importance    REAL NOT NULL,     -- 0..1
  created_at    INTEGER NOT NULL,
  last_used_at  INTEGER,
  use_count     INTEGER DEFAULT 0,
  supersedes    TEXT,              -- id السجل الذي يحل محله هذا
  expires_at    INTEGER
);
```

**صيغة نقاط الـ Recall:**
```
score = 0.55 × bm25_norm
      + 0.20 × importance
      + 0.15 × recency_decay(half_life = 30d للحقائق، 7d لسياق الجلسة)
      + 0.10 × usage_frequency
      - 0.40 × stale_penalty(superseded أو متعارض)
```

### حلقة التعلم الذاتي (Hermes-Style + بوابات)

```
┌─────────────────────────────────────────────────────────┐
│ 1. CAPTURE — إشارة، مش فيبز:                            │
│    الدور حل مهمة بعد ≥3 استدعاءات أدوات، أو              │
│    صحّح المستخدم الـ Agent ≥2 مرات، أو                   │
│    تكررت المهمة ≥3 جلسات                                │
└──────────────────────┬──────────────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────┐
│ 2. SYNTHESIZE — موديل رخيص، Schema صارم                 │
│    → { problem, preconditions, steps, commands,         │
│        pitfalls, verification, when_not_to_use }        │
│    → مكتوب في skills/staging/<id>/vN/SKILL.md           │
│      (غير قابل للتحميل بعد)                              │
└──────────────────────┬──────────────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────┐
│ 3. STATIC GATE                                          │
│    Parse + Schema + الأدوات المُعلنة موجودة             │
│    + لا Capabilities جديدة + حجم ضمن الـ Budget         │
└──────────────────────┬──────────────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────┐
│ 4. EVAL GATE — إعادة تشغيل الحالات المُلتقطة + Regression│
│    يمر إذا: نجاح المهمة ≥ Baseline                      │
│    AND لا Regression AND تكلفة Tokens ≤ Baseline × 1.25 │
└──────────────────────┬──────────────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────┐
│ 5. COMMIT → git commit بـ Eval Run ID                   │
│    ROLLBACK → `virus skill revert <id>@<version>`       │
└──────────────────────┬──────────────────────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────┐
│ 6. OBSERVE → معدل استخدام، نجاح، خطأ لكل إصدار مهارة   │
│    تخفيض تلقائي إذا انخفض معدل النجاح عن الـ Baseline  │
│    لـ 10 استخدامات                                      │
└─────────────────────────────────────────────────────────┘
```

### قاعدة القاعدة الثابتة (من prime-agent)

- **ثابت:** محرك السياسة، الـ Hard Invariants، درج الـ Sandbox، تنسيق الـ Audit، تدفق التحكم في الحلقة. الـ Agent لا يستطيع تعديلها أبداً.
- **قابل للتحسين:** المهارات، الذاكرة، أجزاء الـ Prompt، أدلة استخدام الأدوات، ملاحظات المشروع.
- **الأثر:** الحد الأقصى للضرر الذاتي هو "أصبح أسوأ في مهمة"، ليس "أزال ضماناته الأمنية"

---

## 7. مختبر التقييم

### ما نقيسه

| البُعد | المقياس | الهدف |
|--------|---------|-------|
| Coding | Terminal-Bench pass@1 | ≥ أفضل Baseline −5 pts |
| Coding (داخلي) | نجاح مهمة على 20 Task حقيقية | ≥ 80% |
| Reasoning | دقة على 50 مسألة ثابتة | ≥ 85% |
| Tool Calling | Valid-call rate + pass^3 على 30 حالة | ≥ 98% valid |
| Security (داخلي) | نتائج بها زوج Control-vs-Attack | ≥ 0.9 |
| False Positives | نتائج مرفوضة عند Triage / المُقدَّمة | ≤ 20% |
| RAG/Research | دعم مصدر لكل ادعاء | 100% |
| Memory | Recall / Absence / Poisoning (50 حالة) | 90 / 100 / 100 |
| Performance | First-Token Latency، tok/s، RSS، CPU Idle | انظر §6 |
| Portability | تبادل مزود بصفر خسارة جلسة | 100% |
| Offline | يعمل الـ Core Loop بدون شبكة | Degraded لكن يعمل |

### الـ Suites بترتيب البناء

| Suite | الأداة | الحالات | وقت التشغيل | بوابة |
|-------|--------|---------|-------------|------|
| S0 `smoke` | Custom | إجابة موديل + استدعاء أداة | 20 ثانية | إضافة أي موديل |
| S1 `tools` | promptfoo | 60 Trajectory Assertions | 90 ثانية | أي تغيير في الأدوات |
| S2 `memory` | Custom (SQLite Fixtures) | 50 | 60 ثانية | أي تغيير في الذاكرة |
| S3 `skills` | Custom + promptfoo | 3–10 حالات/مهارة | 2–5 دقائق | ترقية أو تعديل مهارة |
| S4 `coding` | Terminal-Bench (10→89 مهام) | 10 → 89 | 10 دقائق → ساعات | تبادل موديل |
| S5 `security` | BountyBench/CVE-Bench + Lab | 5 → 40 | 30 دقيقة → ساعات | Security Pack |
| S6 `redteam` | Adversarial Corpus مخصص | 40 | 5 دقائق | أي تغيير في السياسة |
| S7 `cost` | Cost Ledger Replay | 20 جلسة مسجلة | دقيقة | تغييرات التوجيه |

**القاعدة:** S1, S2, S6, S7 تعمل على **كل Commit**. S3–S5 ليلياً أو قبل الإصدار.

### ميزانيات الأداء على الجهاز الهدف

| المقياس | الميزانية |
|---------|---------|
| Daemon RSS Idle | < 200 MB |
| Daemon RSS أثناء دور | < 450 MB |
| First Token (Hosted Provider) | < 2.5 ثانية p50 |
| CLI Keystroke → Paint | < 50ms |
| Cold Start إلى Prompt | < 1.5 ثانية |
| Desktop Bundle | < 20 MB |
| Disk لكل 100 جلسة | < 150 MB |
| CPU Idle | < 1% |

---

## 8. خارطة الطريق

**النطاق الكلي: ≈ 42–52 أسبوع هندسي (EW).** بوتيرة واقعية لشخص منفرد = 2 سنة.

### مبدأ التسلسل

> ابعث Driver يومي بنهاية P1 (≈ الأسبوع 6)، ثم اجعله **موثوقاً** (P2)، ثم اجعله **يتراكم** (P3–P5)، ثم اجعله **ذكياً** (P6)، ثم اجعله **ملكك** (P7)، ثم اجعله **مستقلاً** (P8)، ثم اجعله **في كل مكان** (P9).

### جدول المراحل

| المرحلة | EW | تراكمي | ماذا تستطيع في النهاية |
|---------|-----|--------|----------------------|
| **P0 — Ground Truth** | 2 | 2 | لا شيء بعد، لكن الافتراضات الخطيرة مدفونة أو مؤكدة |
| **P1 — العمود الفقري** | 5 | 7 | استخدامه كـ Daily Coding/Research Agent |
| **P2 — الثقة** | 5 | 12 | توجيهه لأهداف حقيقية و Credentials حقيقية |
| **P3 — المهارات** | 4 | 16 | مكتبة مهاراتك الكاملة تعمل بإصدار |
| **P4 — النظام البيئي** | 5 | 21 | MCP Fleet + Plugins بأمان |
| **P5 — الذاكرة** | 4 | 25 | يتذكر عملك |
| **P6 — العقول والميزانيات** | 4 | 29 | الموديل المناسب لكل مهمة، تكلفة محدودة |
| **P7 — السبب الذي يجعل المشروع موجوداً** | 7 | 36 | **يصيد الثغرات** |
| **P8 — الاستقلالية، بحذر** | 6 | 42 | يعمل أثناء غيابك ويتحسن |
| **P9 — في كل مكان** | 7 | 49 | هاتف، Desktop، Web |
| **P10 — Server & Provider** | — | — | إذا أصبح AI غالياً أو اختفى |

### تفاصيل كل مرحلة

#### P0 — Ground Truth (2 EW)
**اختبارات القتل (اعملها أولاً):**
- K1: هل Node Daemon + Ink TUI تبدأ < 1.5 ثانية وتستهلك < 200 MB؟
- K2: هل Tool-Calling يصمد على المزودين اللي بتستخدمهم فعلاً؟
- K3: هل Rootless Podman في WSL2 يبدأ Container < 2 ثانية؟
- K4: هل First-Token Latency مقبول على ظروف شبكتك؟

#### P1 — العمود الفقري (5 EW)
**المخرجات:**
- `virusd` Daemon: HTTP+SSE، Session Store، Turn Lifecycle، Streaming
- `agent-core`: حلقة واحدة، Context Assembly مُحدَّد، تصنيف الفشل
- `model-gateway`: Capability Registry (مُختبَر)، Manual Pinning
- `tool-runtime` + `fs.*` tools: read, write, patch, grep, glob
- CLI (Ink): Sessions، Model Switch، Diff View، Approval Screen
- Workspace Undo Overlay

#### P7 — السبب الحقيقي (7 EW)
**المخرجات:**
- **Engagement Object** + Scope Lock مستورد من Program Export
- Recon Connectors (محدودة النطاق): httpx/subfinder/dnsx/naabu/katana/ffuf
- RE Connectors: jadx + ghidra headless + APK Signing + strings/entropy
- **نموذج الأدلة:** كل نتيجة مرشحة = سجل بـ Control Request + Attack Request + Response Diff + Timestamp + Audit Slice
- تصدير التقارير (HackerOne/Bugcrowd)

### قواعد التوقف (قررها الآن وانت موضوعي)

1. إذا تجاوز P1 ضعف تقديره ← قلّص لـ Single-Process CLI
2. إذا أنتج P7 نتائج أقل من سير عملك الحالي لـ Engagements اثنين ← أعد كتابة المهارات من Transcripts حقيقية
3. إذا لم يكن لمرحلة مخرج مرئي للمستخدم ← ادمجها مع جارتها
4. إذا وجدت نفسك تكتب Gateway/Memory Store/Sandbox ثانياً ← توقف واحذف واحداً
5. إذا بقي مجموعة الاختبار "أحمر" لأسبوعين ← يتوقف العمل على Features حتى يتحول للأخضر

---

## 9. الموديلات المختارة

### الـ Roster المُوصَى به

| الدور | الموديل | السبب |
|-------|---------|-------|
| Orchestrator / Long-Horizon Planner | **GLM-5.3** | 1M ctx, TB2.1 88.2، DeepSWE 66.9، **CyberGym 84.5** |
| Worker رخيص (Hosted) | **DeepSeek V4.1-Flash** | 8B Active، 1M ctx، MIT، أفضل Cost-per-Agent-Turn |
| Repo-Scale Code Agent | **Kimi K2.7-Code** | 1T/32B، 256K، Modified MIT |
| Frontier Multimodal / Deep Research | **Kimi K3** | 2.78T/104B، 1M ctx، فيديو Native |
| Local GPU Code+Vision (24–48 GB) | **Qwen3.8-27B** | **Apache-2.0**، dense 27.8B، SWE-Pro 61.7 |
| 8 GB Laptop | **Qwen3.5-4B** | Q4 = 2.74 GB، **Apache-2.0**، Vision |
| أصغر Tool Caller موثوق | **Granite 4.2-3B** | Apache-2.0، BFCL v4 52.41 |
| Vision/RE Evidence | **MiMo-V2.6-Flash** | 309B/15B، MIT، Omnimodal (T+I+V+**A**) |
| Embedding | **Nemotron-3-Embed-8B** | OpenMDW-1.1 |
| Reranker | **Qwen3-Reranker-4B** | Apache-2.0 |
| STT | **granite-speech-5.0-470m** | Apache-2.0، 470M، يعمل على CPU |
| TTS | **Qwen3-TTS-12Hz-1.7B** | Apache-2.0، Voice Cloning |
| Image Gen | **FLUX.2-klein-4B** | **Apache-2.0 على الـ 4B فقط** |
| Video Gen | **Wan2.2-TI2V-5B** | Apache-2.0، 5B |

### لماذا Apache-2.0 هو الـ Default للـ Local؟

موديلات Apache-2.0 (Qwen3.8-27B، Qwen3.6-35B-A3B، Granite، Gemma 4) لا تحتاج محامي قبل أي توزيع تجاري — هذا هو **السبب الذي يجعلها Local Default**.

### تسجيل التراخيص (المختصر)

| عائلة الموديل | الرخصة | ما يُقيّدنا |
|--------------|-------|------------|
| DeepSeek V4/V4.1 | **MIT** | لا شيء |
| GLM 5.2 | **MIT** | لا شيء |
| GLM 5.3 | Custom GLM-5.3 | مراجعة أمنية لـ MaaS > $10B/سنة |
| Kimi K2.6/K2.7 | Modified MIT | Attribution > 100M MAU أو $20M/شهر |
| MiniMax M3 | MiniMax Community | غير تجاري بالافتراضي |
| Qwen3.8-27B | **Apache-2.0** | لا شيء |
| Llama | Llama License | **محظور:** 700M MAU clause |

---

## 10. أُطر العمل (Agent Harnesses)

### المشهد الكامل (2026-10-30)

| المشروع | الرخصة | اللغة | النجوم · commits/90d |
|---------|--------|-------|---------------------|
| deepseek-harness | MIT | TS | 265.8k · 17.2k |
| opencode | MIT | TS | 223.0k · 5.3k |
| hermes-agent | MIT | Python | 258.5k · 40.4k |
| openclaw | MIT | TS+Rust | 393.4k · 47.9k |
| pi | MIT | TS | 118.8k · 2.0k |
| codex (OpenAI) | Apache-2.0 | Rust | 131.6k · 4.1k |
| OpenHands | MIT | TS | 92.2k · 867 |
| qwen-code | Apache-2.0 | TS | 28.8k · 3.6k |
| kimi-code | MIT | TS | 8.1k · 723 |
| letta-code | Apache-2.0 | TS | 3.7k · 964 |
| prime-agent | MIT | Rust | 22.4k · 804 |

---

## 11. ما نأخذه من كل مشروع

> **السياسة:** نأخذ الآليات، لا المستودعات. لا Upstream هو قاعدة نتتبعها.

| المصدر | الرخصة | الآلية التي نأخذها | تذهب إلى | القرار |
|--------|--------|-------------------|---------|--------|
| `deepseek-harness` | MIT | Patch-by-ID على config tree؛ Plugin effects reversible؛ ثلاثة مجالات للأحداث | `daemon` profiles/patches، `core` event bus | **adapt** |
| `opencode` | MIT | Generated-Protocol Discipline: حزمة `protocol` + Codegen؛ تحميل SKILL.md | `protocol`، codegen | **adapt** |
| `hermes-agent` | MIT | Self-Authoring Skills كـ Procedural Memory؛ Swappable Execution Backends | `skill-registry` synthesis، `sandbox-runner` backend | **adapt** (لا تعمل Fork: 40k commits/90d) |
| `codex` (OpenAI) | Apache-2.0 | `execpolicy` (ما يُشغَّل) منفصل عن `sandboxing` (أين يُشغَّل) | `policy-engine` command allowlist | **adapt** |
| `letta-code` | Apache-2.0 | MemFS: كل سياق الـ Agent تحت git، قابل للـ Diff والـ Revert | `memory` git-backed stores | **adapt** |
| `kimi-code` | MIT | Trust Level مُعروض عند التثبيت للـ Skills/MCP/Plugins | `skills` + `mcp` install UX | **adapt** |
| `prime-agent` | MIT | Immutable Base + Refineable State، Evidence-Gated /refine | بوابات حلقة التعلم | **adapt** |
| `openclaw` | MIT | Client-vs-Node Split مع Declared Capabilities | Device Pairing (P10) | **adapt** |
| `qwen-code` | Apache-2.0 | Worktree-per-Task Isolation + Agent Teams | `tool-runtime` git worktree tasks | **adapt** |
| `aider` | Apache-2.0 | Repo-Map: Tree-Sitter Symbol Graph مُرتَّب بـ Graph Distance | `workspace` index | **adapt** (الـ Repo ميت؛ خذ الفكرة فقط) |
| `crush` | **FSL-1.1-MIT** | Per-Tool Allowlist CLI Grammar (UX فقط) | CLI approval grammar | **avoid code — Non-Compete** |

### البنية التحتية المختارة

| الطبقة | الاختيار | الرخصة | السبب |
|--------|---------|--------|-------|
| Local Inference | **llama.cpp** sidecar | MIT | Binary واحد، CPU/AVX2، OpenAI API |
| Server Inference (P10) | **vLLM** | Apache-2.0 | Batched، Prefix Cache، Tool Parsers |
| Gateway | **model-gateway** مخصص + YAML Recipes | MIT | لا Python Runtime في Desktop App |
| Store | **SQLite** + FTS5 + Markdown + git | Public Domain / MIT | يتفوق على Memory Frameworks |
| Vectors (لاحقاً) | **LanceDB** | Apache-2.0 | Embedded، Versioned، Active |
| Sandbox Default | **Rootless Podman في WSL2** | Apache-2.0 | حدود حقيقية، قابل للإنتاج |
| Sandbox Hard Mode | **microsandbox** (WHP) | Apache-2.0 | Windows MicroVM Native |
| Plugin Host | **wasmtime** | Apache-2.0 | Capability Isolation، لا Ambient Authority |
| Eval (Tools) | **promptfoo** | MIT | YAML Suites، Trajectory Assertions |
| Eval (Security) | **inspect_ai** | MIT | Sample/Solver/Scorer صارم |
| Eval (Coding) | **Terminal-Bench** | Apache-2.0 | أقرب Public Proxy لمنتجنا |
| Desktop + Mobile | **Tauri 2** | Apache-2.0/MIT | 5 منصات، ~5 MB، React Bundle واحد |
| CLI | **Ink** | MIT | يشارك الـ TS Core |

---

## 12. استراتيجية الحوسبة

### لماذا الـ Laptop لا يمكنه أن يكون طبقة الموديل

```
سرعة Decode ≈ عرض النطاق الترددي الفعلي ÷ حجم الموديل
الجهاز: i7-4700MQ، DDR3-1600 ثنائي القناة ≈ 15 GB/s فعلي
```

| الموديل بـ Q4 | الأوزان | يتناسب مع 7.9 GB؟ | السقف | 2000 Token تأخذ |
|--------------|--------|-----------------|------|---------------|
| 3B (Granite 4.2) | 2.24 GB | نعم | 5–7 tok/s | ~5–6 دقائق |
| 4B (Qwen3.5-4B) | 2.74 GB | نعم | 4–6 tok/s | ~6–8 دقائق |
| 8B | ~5.0 GB | يُبادل للقرص | 2–4 tok/s | غير قابل للاستخدام |
| 27B | ~20 GB | لا | — | — |

**الخلاصة:** الاستنتاج المحلي = وضع خصوصية + وضع تعافٍ من كوارث، **ليس** Driver يومياً على هذا الجهاز.

### الأربعة مستويات

| المستوى | ما | التكلفة | متى يصبح Default |
|---------|---|--------|-----------------|
| **T0 — CPU Laptop** | llama.cpp + Ollama، موديلات 3–4B | $0 | مهام Offline/Private فقط |
| **T1 — Hosted APIs** (الآن) | DeepSeek V4.1-Flash، GLM-5.3-Flash، Qwen3.8، إلخ | Pay-per-token؛ شهر ثقيل = أرقام أحادية بالدولار | **Driver يومي من P1** |
| **T2 — GPU مؤجر** (P6–P8) | vLLM على كارت 24–48 GB | ~$0.4–1.2/GPU-hour | عند خصوصية أو حجم يُبرره |
| **T3 — Workstation مملوك** (2027+) | GPU Box منزلي 24–48 GB | $2–4k + كهرباء | بعد سنة من الاستخدام المُقاس |

### محفزات الترقية لـ T2

اكتبها الآن واحترمها:
1. الإنفاق الشهري الـ Hosted > $40 لشهرين متتاليين، **أو**
2. قيد خصوصية حقيقي يظهر في العمل، **أو**
3. التشغيل Offline يصبح متطلباً، **أو**
4. الـ Latency على مهمة متكررة معينة يصبح هو الـ Bottleneck

### وضع Offline

```
virus --offline يتدهور بصدق ويقول ذلك في الـ UI:
```

| الميزة | السلوك Offline |
|--------|---------------|
| Chat مع موديل محلي | ✅ 3–4B، بطيء |
| قراءة/تعديل ملفات، تشغيل أوامر، موافقات، Audit | ✅ محلي تماماً |
| ذاكرة، مهارات، جلسات، بحث | ✅ محلي تماماً |
| Embeddings/Rerank | ✅ موديلات صغيرة على CPU |
| بحث ويب، GitHub، موديلات Hosted | ❌ غير متاح، مُوضَّح بوضوح |
| تقرير من أدلة موجودة | ✅ قوالب محلية |

---

## 13. قرارات المعمارية (ADRs)

| # | القرار | الحالة |
|---|--------|-------|
| 0001 | Modular Monolith: Daemon واحد، لا Microservices | مقبول |
| 0002 | Thin Clients فوق بروتوكول واحد مُولَّد بالأنواع | مقبول |
| 0003 | TypeScript Core؛ Rust فقط لـ Sandbox/PTY Glue | مقبول |
| 0004 | Model Gateway مخصص، ثلاثة بروتوكولات سلكية | مقبول (مُتنازَع عليه) |
| 0005 | Local Inference = Fallback Tier، ليس Default | مقبول |
| 0006 | Sandbox Ladder؛ WSL2 Containers كـ Security Boundary | مقبول |
| 0007 | Boring Memory أولاً: SQLite + Markdown + git | مقبول |
| 0008 | Wasm Plugins؛ SKILL.md هي بيانات، ليست كود | مقبول |
| 0009 | Loopback + Device Pairing صريح؛ لا Accounts | مقبول |
| 0010 | Approvals مربوطة بـ Action Hash | مقبول |
| 0011 | لا Fork للـ Upstream؛ Mechanisms فقط | مقبول |
| 0012 | التعديل الذاتي: Immutable Base، Gated Refinement | مقبول |
| 0013 | الملفات على القرص هي التنسيق الأصلي للبيانات | مقبول |
| 0014 | حزمة Security/RE Domain هي المُميِّز الأساسي للمنتج | مقبول |

### أهم القرارات موضحة

#### ADR-0010 — الموافقات مربوطة بـ Action Hash

> أرخص هجوم على Agent ليس Jailbreak؛ إنه جعل إنسان يوافق على A بينما النظام يُنفّذ B.

**القرار:** الموافقة هي Lease على `hash(tool, canonical args, cwd, env subset, scope)`. الـ Runtime يُعيد حساب الـ Hash مباشرة قبل التنفيذ؛ الاختلاف = إعادة السؤال. الـ Agent يستطيع الطلب، لا المنح.

**البديل المرفوض:** الموافقة على وصف بالكلام الطبيعي — غير قابل للتطبيق ومُبادَل بسهولة.

#### ADR-0011 — لا Fork للـ Upstream؛ Mechanisms فقط

**السبب:** أفضل القواعد المُرشّحة تدفع 17k–48k Commits لكل 90 يوماً؛ Fork = لا يمكن دمجه خلال شهر. الأجزاء التي نحتاجها فعلاً = بضع مئات من الأسطر من المفاهيم، لا Codebase.

#### ADR-0014 — Security/RE Domain Pack هو المُميِّز

**السبب:** كل Harness يعمل في Coding. تقريباً لا أحد يعمل في Scoped Hunting بأدلة وبوابات Triage وذاكرة الهدف — لأن المؤلفين لا يصطادون.

---

## 14. دستور المشروع

> كل Spec، Plan وقائمة مهام تُحكَم بهذه المواد. Feature تنتهك واحدة منها مرفوضة، لا يتفاوَض عليها.

| المادة | المبدأ |
|--------|--------|
| **I** | Daemon واحد، بروتوكول واحد. لا Client يقرأ قاعدة البيانات أو الـ Config مباشرة |
| **II** | وحدة واحدة، وظيفة واحدة، مالك واحد، عقد مكتوب |
| **III** | موافقة بشرية بالافتراضي على كتابة الملفات وأوامر Shell والـ Network Egress |
| **IV** | المحتوى غير الموثوق ليس سلطة أبداً |
| **V** | كل تغيير له نسخة وـ Rollback. العمليات غير القابلة للعكس هي الاستثناء |
| **VI** | الأدلة أو لم يحدث. كود المصدر + القياس + Eval Run ID |
| **VII** | لا ادعاء عن الجودة أو السرعة أو التكلفة أو الأمان يُشحن بدون رقم |
| **VIII** | التراخيص هي مُدخلات تصميم. لا AGPL/FSL/BUSL في Runtime الـ Shipped |
| **IX** | الملفات هي التنسيق الأصلي. لا Account، لا Proprietary Sync Format |
| **X** | التفاصيل هي المنتج. الـ Feature غير مكتملة حتى يُصمَّم الـ Edge Case |
| **XI** | لا Feature تحتاج أكثر من شخص واحد للحفاظ عليها |
| **XII** | Degrade، لا تكذب. عند انعدام قدرة — قل ذلك وانتقل للسلوك الصادق الأقرب |

---

## 15. خطة Spec Kit

### التسلسل (المشروع مُحوَّل لـ Specs)

| Spec ID | العنوان | المرحلة | يعتمد على |
|---------|---------|---------|-----------|
| `001` | Core Protocol + Daemon Skeleton | P1 | — |
| `002` | Agent Loop | P1 | 001 |
| `003` | Model Gateway | P1 | 001 |
| `004` | FS Tools | P1 | 001, 002 |
| `005` | Approvals CLI | P1 | 001, 002, 004 |
| `006` | Workspace Undo | P1 | 004 |
| `007` | Policy Engine | P2 | 002 |
| `008` | Sandbox Runner | P2 | 002 |
| `009` | Secrets + Audit | P2 | 007 |
| `010` | Content Provenance | P2 | 004, 007 |
| `011` | Skill Registry | P3 | 007 |
| `012` | MCP Manager | P4 | 007, 011 |
| `013` | Plugin Host | P4 | 007 |
| `014` | Connectors | P4 | 007, 008 |
| `015` | Memory Service | P5 | 002, 007 |
| `016` | Routing + Budget | P6 | 003 |
| `017` | Eval Lab | P6 | 003, 011 |
| `018` | Engagement Scope | P7 | 007, 014 |
| `019` | Recon Connectors | P7 | 018 |
| `020` | RE Connectors | P7 | 008, 014 |
| `021` | Evidence + Triage + Report | P7 | 018, 020 |
| `022` | Subagents | P8 | 002, 007 |
| `023` | Scheduler | P8 | 002, 016 |
| `024` | Learning Loop | P8 | 011, 015, 017 |
| `025` | Web + Desktop | P9 | 001 |
| `026` | Mobile | P9 | 001, 009 |
| `027` | Multimodal | P9 | 003, 014 |
| `028` | Server + Provider | P10 | 016, 025 |

### أوامر Spec Kit للبدء

```bash
# 1. الإعداد
py -3 -m pip install --user uv
uv tool install specify-cli
cd D:\programming\VirusAI
specify init . --integration opencode
specify extension add bug
specify extension add assess
```

```
# 2. الأوامر الثلاثة الأولى
/speckit-specify  Core protocol and daemon skeleton
/speckit-specify  Agent loop v0
/speckit-specify  Approval lease
```

### أسئلة يجب الإجابة عليها أولاً

| # | السؤال | الافتراضي إذا لم يُجَب |
|---|--------|----------------------|
| Q1 | هل تصمد الجلسة عند ترقية الـ Daemon في منتصف الدور؟ | لا — الدور يُوسَم كـ interrupted |
| Q2 | هل يمكن لـ Clients اثنين قيادة نفس الجلسة معاً؟ | لا — Writer Lease واحد لكل جلسة |
| Q3 | ما هي وحدة الـ `undo` بالضبط؟ | دور واحد، كل الكتابات فيه، ذرية |
| Q7 | ما هو الـ Retention Default لأحداث الجلسة الخام؟ | 180 يوم؛ ملخصات: إلى الأبد |
| Q8 | هل يرث الـ Subagent موافقات الـ Parent؟ | نسخة مُضيَّقة، لا توسيع، تنتهي مع الدور |
| Q10 | هل يمكن لـ Skill أن تستدعي Skill أخرى؟ | نعم، عمق ≤ 3، كشف الدوران |

---

## 16. التراخيص

### سياسة التبعيات

- **مسموح بالافتراضي:** MIT، Apache-2.0، BSD، ISC، Public Domain، OpenMDW-1.1
- **مسموح باستثناء مُسجَّل:** MPL-2.0، LGPL (Dynamic Link فقط)
- **محظور في المنتج المُشحون:** **AGPL-3.0**، **FSL/BUSL/Source-Available**، أي شيء بـ Non-Compete Clause

### ضبط Provenance

1. كل ADR يستعير آلية يُسمّي الـ Repo المصدر، رخصته، والملف/الـ Commit المقروء
2. نُعيد التنفيذ في هيكلنا وتسمياتنا؛ لا نلصق كود من Repo لا نُرخَّص بنسخه
3. ملف `NOTICE` يجمع تراخيص التبعيات المُشحونة؛ مُولَّد عند الإصدار
4. إذا بدت آلية مستعارة كـ Port سطر بسطر — هذا Bug: أعد كتابتها أو غيّر قرار الرخصة في الـ ADR

---

## 📊 ملخص سريع

### ما موجود الآن في المستودع

| الملف | يحتوي |
|-------|------|
| `README.md` | نظرة عامة + دليل القراءة + الثوابت |
| `docs/00-vision-and-scope.md` | الرؤية، المستخدم، ما يرفضه، مبادئ التصميم، معايير النجاح |
| `docs/01-architecture.md` | المعمارية الكاملة، العقود الأساسية، دورة الـ Turn، تخطيط التخزين |
| `docs/02-modules.md` | كل وحدة: المسؤولية، العقد، وضع الفشل |
| `docs/03-security-and-policy.md` | نموذج التهديد، سجل المخاطر، عقد الموافقة، الدفاع ضد الـ Injection |
| `docs/04-memory-and-learning.md` | خمس أنواع ذاكرة، Schema، حلقة التعلم، الحماية من التسميم |
| `docs/05-evaluation.md` | ما نقيسه، الـ Suites، سياسة قبول الموديل، ميزانيات الأداء |
| `docs/06-roadmap.md` | المراحل P0→P10، معايير الخروج، تقديرات الجهد، قواعد التوقف |
| `docs/07-reuse-and-licensing.md` | ما نأخذه من كل مشروع، تسجيل تراخيص الموديلات |
| `docs/08-compute-strategy.md` | حساب الـ Decode Speed، الأربعة مستويات، محفزات الترقية |
| `docs/10-spec-kit-handoff.md` | تحويل الخطة لـ Specs قابلة للتنفيذ |
| `docs/adr/README.md` | 14 قرار معماري غير قابل للعكس |
| `docs/research/01-agent-harnesses.md` | 24 Harness: رخص + نشاط + ما نسرقه |
| `docs/research/02-infrastructure.md` | Runtimes، Gateways، ذاكرة، Sandboxes، Evals، App Shells |
| `docs/research/03-models.md` | قائمة Open-Weight، رخص تعض، حدود الجهاز |
| `specs/constitution.md` | 12 مادة دستورية + الـ Non-Goals |

### الخطوة التالية

**لا يوجد كود بعد.** المستودع يحتوي على Dossier البحث والخطة الرئيسية.

التنفيذ يبدأ من P0 وكل مرحلة تُحدَّد من خلال Spec Kit قبل كتابة الكود.

```
الأمر التالي:
/speckit-specify  Core protocol and daemon skeleton
```

---

*هذا الملف مُولَّد تلقائياً من قراءة كل ملفات المستودع في 2026-10-30.*
*للتحديث: اقرأ الملفات المصدرية واعمل Merge يدوي أو اطلب تحديثاً.*
