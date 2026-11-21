# الخطط القادمة - Future Plans

> **Status:** مقترح معماري للمناقشة - **لم يُكتب أي كود**.
> **تاريخ المراجعة:** 2026-11-19
> **المرجع:** مراجعة المشروع (PRD + README + الكود الفعلي + تقريري المراجعة بتاع 19-11).
> **تنبيه مهم:** الشجرة كانت `dirty` وقت المراجعة (شغل phase 014 على tool audit/budget + proxy tools). أي رقم سطر هنا مقيس على HEAD `84074a1` / `1a31098` - قبل ما تبدأ التنفيذ، ثبّت الـ commit وسجّل أي delta. كان فيه أكتر من session شغال على نفس الـ repo في نفس الوقت.

---

## 0. الخلاصة والترتيب

أربعة محاور اتكلمنا فيهم. الترتيب مش اختياري:

| # | المحور | الحكم | الترتيب |
|---|---|---|---|
| 1 | تقليل False Positives + الرياضيات/OR | أثمن حاجة، بس لازم تبدأ بـ gates مش بمعادلات | **أولاً** |
| 2 | labels و triage events | شرط لأي "احتمالية" صادقة | ثانياً |
| 3 | الموديل المحلي (llama-server + Qwen3-4B) | صح في الفكرة، غلط في التنفيذ | ثالثاً |
| 4 | تشغيل المحرك كخدمة + LAN + mDNS | S1-S3 أولاً، وبعدين TLS/VPN | رابعاً |

**القاعدة الحاكمة:** FP gate -> بيانات -> موديل محلي -> S1-S3/service -> LAN.

---

# 1. تقليل الـ False Positives والرياضيات (الأولوية الأولى)

## 1.1 ليه ده أولاً

- دي المشكلة اللي بتوجع كل منصات Bug Bounty والـ Red Teams فعلاً.
- أرخص حاجة في التنفيذ: مفيش hardware، مفيش تنزيل 3GB، مفيش تغيير في نموذج التهديد.
- الكود المطلوب موجود أصلاً بس موصول غلط.

## 1.2 الوضع الحالي - مفيش FP gate أصلاً

- `report_finding` بيعمل **صفر** تحقق من جودة الدليل (`agent/tools.go:1414-1488`). كل حاجة optional: `traffic_refs`, `counterevidence`, `confidence_rationale`, `evidence_hint_id`. ومع auto-binding off بيتشالوا خالص (`agent/tools.go:1436-1438`).
- التحقق بيتحسب **بعد** ما التقرير اتسجّل (`orchestration.go:742` ثم `:751`)، وبرجع `success` مع مجرد تحذير نصي (`:755-761`). التعليق صريح: "A downgrade is recorded and reported, never used to drop the report" (`:749-750`).
- مولّد التقارير بيتجاهل `verification_status` / `poe_level` / `verification_note` تماماً (`report/findings.go:38-169`)، و`/api/report` بيطلع كل findings بلا أي filter (`server/server.go:3625-3651`).
- يعني كل انضباط الـ FP عندك دلوقتي = **نصوص prompts + labels بعدية**.
## 1.3 اللي موجود فعلاً (سكافولد قوي)

- `server/finding_verification.go:140-197` - خوارزمية إيصال حاسمة: POE >= 3، quote واحد على الأقل طوله >= 8 runes، الـ quote لازم يظهر حرفياً (`strings.Contains` بعد whitespace normalization) في جسم proof/verification مرتبط بالـ finding، قراءة حتى 4MiB وفك gzip/deflate طبقة واحدة، و`not_assessed` لما الجسم مش نص أو مقطوع (fail-closed).
- `findings` عندها: `poe_level` 0-4، `verification_status` (verified/unverified/blocked/not_assessed/false_positive)، `counterevidence`، `confidence_rationale` (`db/schema.sql:1264-1275`).
- `finding_retests` سجل غير قابل للتعديل بـ `verdict` = reproduced/fixed/inconclusive (`schema.sql:1233-1250`).
- `rsi_lessons` بـ positive/negative/caution + `rsi_lesson_usage` بـ `mode` = shadow/inject (`schema.sql:1548-1591`) - سابقة جاهزة لـ shadow mode.
- `coverage_ledger` بيحسب ثغرات التغطية (needs_follow_up / unrecorded_risk_class / missing evidence) (`db/coverage_ledger.go:276-312`) - أقرب حاجة لـ "أضعف نقطة".
- `guard` gates + `intercept/risk.go` (score 0-100 بس على tool calls مش على findings).

## 1.4 الخطوة 1 - حوّل الـ verdict الموجود لـ gate حاسم

**الإدراج الأنظف:** `server/orchestration.go:749-761`.

1. قدّم `assessFindingVerification` (السطر 751) **قبل** كتابة التقرير (السطر 742) - غير كده هترجع error والتقرير لسه متسجّل.
2. بدل ما التحذير يتبعت كـ `actool.Text(msg)`، رجّع `actool.Errorf` أو اعتبر الـ finding غير قابل للإرسال.
3. القيم المانعة موجودة أصلاً: `VerificationBlocked` / `VerificationFalsePositive` / `VerificationNotAssessed` (`db/finding_verification.go:11-15`).
4. مفتاح تشغيل على نمط `rsiLessonsMode()` (`server/lessons.go:25-34`): `off` (افتراضي) / `shadow` / `enforce`. في shadow اتكتب النتيجة بس من غير منع، وقارن النتائج قبل ما تفعّل.

**مش `report_finding`:** هناك مفيش traffic مرتبط لسه والـ refs ممكن يتشالوا. **ومش الـ export:** الـ finding يكون دخل بالفعل في كل تقرير من لحظة التسجيل.

**توافق مع phase 016:** الـ spec بيخطط لـ `draft -> candidate -> critiqued -> validated/rejected -> reported` ومنع الوصول لـ `reported` من غير review row (`specs/016-agent-squad/spec.md:127-135`)، وبيقول صراحة "`update_finding_report` refuses a non-validated finding" (`tasks.md:23`). يعني اللي هتعمله دلوقتي هو **نفس المكان** اللي 016 مخطط له - مش تعارض.

## 1.5 الخطوة 2 - البيانات (شرط لأي رياضيات صادقة)

الوضع الحالي: `findings.status` بيتعدّل في مكانه من غير تاريخ/وقت/actor/سبب (`db/findings.go:720-726`)، ومفيش **`informative`** في الـ repo إطلاقاً - ودي بالظبط اللي قفّلت بيها McGraw Hill و Netflix reports. يعني الأدوات مش قادرة تتعلم من أسباب الفشل الفعلية.

الحد الأدنى المطلوب:

1. `finding_triage_events` (append-only): `finding_id, from_status, to_status, actor, reason, created_at` + `findings.triaged_at/triaged_by/triage_reason`.
2. `findings.label_survived_triage BOOLEAN` + `label_source` (human/retest/verification) - target صريح بدل ما يتعاد اشتقاقه من `status` المتغير.
3. `findings.feature_snapshot JSONB` يُكتب ذرياً وقت `RecordFindingTx` - عشان منع post-hoc leakage لما التقرير يتعدّل.
4. حقول منظّمة بدل النص الحر: `findings.confidence` (observed|inferred - موجود أصلاً في `exploration_nodes.payload`) و`findings.proof_basis` (executed-live|executed-lab|static-analysis-unexecuted - موجود كنص في `worker.go:292` بس).
5. `guard_audit.intent_id` / nullable `finding_id` عشان تربط block/error history بالـ finding.
6. features من الإيصال: `proof_binding_count`, `evidence_quote_count`, `body_bytes_read`, `verification_checked_at`.
7. `findings.updated_at` (غير موجود)، و`cvss_vector` / `cvss_score` / `cwe_id` (PRD:370 بيطلبهم، صفر كود موجود).

## 1.6 الخطوة 3 - الرياضيات (بعد الخطوتين 1 و2 بس)

- **`P(survives triage)` معايرة:** logistic regression / naive Bayes على features من 1.5، وبعدها Platt/isotonic calibration. قِس **precision عند threshold**، مش accuracy.
- **Base-rate fallacy:** لو 95% من الـ findings بتتقفل Informative، مصنّف بـ 90% accuracy بيقول "valid" غالباً بيكذب. الـ score لازم يتعرض كـ `confidence` مش "احتمالية" لحد ما يتعاير.
- **أضعف نقطة:** `coverage_ledger` كمدخل + attack graph بحواف حقيقية من مخرجات الـ skills (مش تخمين)، وبعدين belief propagation / min-cut.
- **اللي يتختبر أولاً (triage):** MCDA / Pareto frontier بدل weighted sum عشوائي - `Expected Value = P(valid) x impact x exploitability / cost`، مع Pareto بدل أوزان ثابتة.
- **Impact:** محتاج CVSS (مش موجود في الكود) - يبقى حقل منظّم قبل أي حساب.
---

# 2. الموديل المحلي - llama-server + Qwen3-4B-Instruct-2507 (GGUF Q4_K_M)

## 2.1 اللي صح في الاقتراح

- **إضافة provider بتغيّر صفر سطر Go.** عندك `format=ollama` (`agent/provider.go:134-152`) = OpenAI wire format + `Bearer ollama` + `NeedsAPIKey()==false`، والـ pool filter بيسمح الـ keyless (`db/config.go:158-167`). بروفايل بـ `base_url=http://127.0.0.1:8793/v1` ومفيش مفتاح -> شغال. llama-server بيقدّم `/v1/chat/completions` و`/v1/models`.
- **الـ license نظيف:** أوزان Qwen3-4B-Instruct-2507 **Apache-2.0** (HF model card)، llama.cpp و llama-server **MIT**. الاتنين متوافقين مع AGPL-3.0. المطلوب: أضف Apache-2.0 + MIT notices ونسخة من أي NOTICE file لـ `NOTICE` بتاع المشروع، وتوضيح التغييرات، ومن غير ما توحي بـ endorsement من Qwen/Alibaba.
- الـ `enc:v1:` AES-GCM مش هيتكسر: `sealSecret("")` بيرجّع "" (`db/secrets.go:144-147`)، والـ pool بيقبل الـ keyless ollama.

## 2.2 اللي غلط

- **الـ 4B مش بديل عن محرك التفكير.** الـ agent بيرسل system prompts 8-14KB صينية كثيفة القواعد + 10-30 tool schema بـ JSON صارم + replay لـ `tool_use`/`thinking`/signature. والـ `ContextWindowK` مقفول **[32K, 1M]** (`agent/provider.go:125-132`) - مش هتقدر تحط 8K/16K. واختبار الاتصال بيطلب 8192 tokens ومخرج حرفي `OK` (`provider.go:597-652`). على 7.9GB مع Postgres + Chromium، 3GB GGUF + KV cache معناها تجميد (5 tok/s على الـ i7-4700MQ). وده مخالف لقرار 2026-10-30 المقفول: local inference = privacy/offline fallback بس. وPRD:446 بيقول 350MB base، وPRD:442 بيقول cold start <45s.
- **تشبيه pgkit سطحي.** pgkit بيست outsourcing الـ detach/status/pidfile/graceful stop لـ `pg_ctl` (`pgkit.go:142-153,262,270-293`). llama-server مفيش عنده حاجة زيها: هتكتب pidfile بنفسك وتتحقق منه مقابل PID + `/health`، readiness بHTTP مش TCP dial (الـ dial بيقول "up" قبل تحميل الـ GGUF)، وstop محتاج أطول من الـ 4s اللي الـ desktop بيقتل بيها الـ child (`backend.ts:216`). و FR-B decision B1 (stop even adopted) مش منطقي مع سيرفر موديل مشترك ممكن يتعاد استخدامه.
- **مفيش بنية تحتية للتحميل.** `fetch-postgres.ps1` بدون checksum/توقيع/resume. المفيد الموجود: `evidence/store.go:62` (temp file -> sha256 -> length check -> `f.Sync` -> atomic rename) و`Dockerfile:75-82` (مقارنة checksum). تحميل 3GB موثّق قابل للاستئناف = كود جديد.
- **Binary يتنزّل ويُشغّل وقت التشغيل = شكل malware لـ Defender/SmartScreen**، ومفيش code signing أصلاً (`specs/006-distribution/spec.md:7,62-63,90`). الـ SBOM/SHA256SUMS/Sigstore بيغطوا الـ release zips بس.
- **`%APPDATA%\VirusAI\` مش عنوان Go.** Electron هو اللي بيحقنه (`app.getPath("userData")` -> `%APPDATA%\VirusAI`). Go مفيش عنده `os.UserConfigDir` خالص؛ `BaseDir()` = exe dir (`config/config.go:45-55`). في headless لازم تمرر صراحة `-data`, `VIRUSAI_JWT_KEY_DIR`, `VIRUSAI_CONFIG` وإلا هتعمل cluster تاني + `secret.key` تاني وتنكسر مفاتيح `enc:v1` (`db/secrets.go:275-284`). ولو الـ exe نفسه في `bin/`، الـ `-data` الافتراضي يبقى `<bin>/data`.
- **السابقة القديمة مش cross-platform:** `pgsql/` على الدسك Windows-amd64 فقط (~104MB) رغم إن release بيبني 5 OS/arch.
## 2.3 التصميم المقترح

- **الـ 4B يفضل خارج الـ Omni pool.** استخدمه كـ classifier صغير بـ context 2-4K، ونداء مباشر.
- **أنظف hook موجود:** حكم الـ guard الاحتياطي - `guard/guard.go:170-173` -> `intercept.Judge` -> `server/intercept.go:71-86`. ليه بروفايل مستقل (`llm_judge_profile_id`)، provider بيتعمل fresh من الـ config، نداء واحد حرارة 0 و`Thinking:"disabled"` ومخرج 1024/1536، بيتجاوز الـ failover pool، و lane خاص في `llmrec` (`WithWorker("judge")`). وجّه الـ `ProfileID` لبروفايل ollama محلي.
- **مش `sidequestion/`:** رغم إن الخدمة provider-agnostic، السيرفر بيثبّتها على بروفايل الـ agent الرئيسي عبر snapshot identity hash (`server/side_questions.go:188-208,376`) ومفيش endpoint مستقل.
- **مش `identities/`:** كله regex/heuristic (`identities/extract.go:163-377`)، صفر LLM imports - تصنيف OTP بالـ 4B greenfield.
- **الاستخدام:** FP pre-scoring، تصنيف الأدلة/proof basis، تلخيص terminal output، مساعدة الـ judge. الـ hosted يفضل للـ reasoning والـ exploit planning.
- **التوزيع:** "حزمة موديل" اختيارية بتتنزّل عند الطلب، SHA256 مثبّت + توقيع + atomic rename + progress + resume، مش متبعتة في الـ installer. المنفذ 8793 loopback فقط، وما يتعرضش على اللان أبداً.

## 2.4 الـ cost/benefit

`/metrics` بيطلع uptime/CPU/memory/task counts بس - مش tokens. القياس الحقيقي في `llmrec` + جداول `llm_usage`/cost (`db/llm_usage_cost_test.go`, `server/cost_ledger_test.go`). الـ harness جاهز: `scripts/virusai-005-e2e.ps1` بيشغّل محرك معزول على 8890/8891/8892 من غير live target، و`llmpool/pool_test.go` فيه `fakeProv`، و`server/llm_ollama_test.go:58` فيه httptest fake server للـ wire.
---

# 3. تشغيل المحرك كخدمة + LAN + mDNS

## 3.1 السيرفس مش خطوة تجميل

- تقرير المراجعة R2 بيقيّم security **5.5/10** ويقول "do not run on an untrusted network before S1-S3 are fixed".
- **S1** = JWT بيترحقن في كل صفحة proxied -> تنفيذ أوامر PTY (`browser_proxy.go:201-212,295`). دلوقتي exploit محلي، على LAN يبقى **remote RCE**.
- **S2** = SSRF + `InsecureSkipVerify` مع وجود validator أقوى مش مستخدم (`intercept/target_exempt.go`).
- **S3** = `update_custom_tool` بيسمح للـ model يعيد تفعيل أدوات الأوامر من غير مراجعة بشرية.
- **(S4)** = `NEXT_PUBLIC_MOCK` auth-bypass branch + 6727 سطر mock في الإنتاج.

## 3.2 "افتح الـ Web App من التليفون" مش متعمل أصلاً

- PTY WS بيرفض أي Origin غير `127.0.0.1`/`localhost` (`server/pty_api.go:47`)؛ المتصفح مش قادر يبعت `X-VirusAI-Client` في WebSocket handshake. يعني حتى لو الـ bind اتوسّع، الـ terminal مش هيتفتح.
- 12 أداة `browser_*` بترجع `desktop_unavailable` من غير Electron bridge socket (`server/bridge.go:402-412`, `server/tools_browser/tools.go:14-18`).
- folder picker بيعمل 403 لغير loopback (`server/workspace.go:321`)، والمودال البديل مش قادر يختار مجلد جديد - بس يتصفح الـ workspace الحالي.
- reverse proxy مش هيحل المشكلة، الفحص بيقرأ `Origin`/`RemoteAddr` حرفياً.
- README:116 و PRD:146/154 بيدّعوا "Accessible via LAN/VPN" - ادعاء مش متحقق في الـ repo، ومفيش TLS/reverse proxy config أصلاً.

## 3.3 تعريض الـ LAN

- مفيش TLS في الـ engine (`cmd/virusai/main.go:170-181`) -> `__Host-`/`Secure` مش بتتفعل، والتوكين يتشم على الـ WiFi.
- `-proxy 0.0.0.0:8791` = **MITM open proxy بلا أي credentials** (`traffic/pace.go:19-25`) + سجل traffic + CA محلي.
- `/metrics` و`/api/metrics` بلا auth (`server/auth.go:365-369`).
- مفيش CSRF token - SameSite=Strict بس، ومفيش Origin/Host allowlist عام.
- الـ setup token 128-bit وموجود في الـ log فقط، و`/api/auth/status` + `/api/auth/init` قبل الـ auth. سجلات السيرفس تبقى مخزن أسرار.

## 3.4 فخاخ Service mode

- التوكن **memory-only + stderr** (`server/auth.go:410-423`)، قبل `logSink.SetDB` (`server.go:175` مقابل `:257`) -> مش بيوصل لـ `server_logs`.
- `engine.log` بتاع Electron بس (`backend.ts:260`) - Go ما بيكتبهوش. مفيش flag لإعادة الطباعة ولا endpoint، والـ fallback هو `reset-password.sh`.
- Windows SCM stop / `TerminateProcess` مش SIGTERM -> `cluster.Stop()` (defer في `main.go:102-106`) قد ما يتناداش. systemd SIGTERM بيوصل. nssm قادر يوصّل console control events.
- ConPTY مش محتاج desktop تفاعلي، بس الـ browser bridge والـ folder picker محتاجين Electron/جلسة تفاعلية.
## 3.5 mDNS - الحقائق

- `.local` reserved TLD (RFC 6762/6761) -> **مفيش شهادة عامة ممكنة**، ACME مش هتشتغل. `__Host-` + Secure على `.local` مستحيل من غير تثبيت CA مخصص على كل تليفون (iOS: config profile + trust settings؛ Android: CA installer). و`foo.local` مش داخل استثناء secure context اللي بياخده `localhost`.
- stock Windows 11 مش بيحل `.local` بثقة من غير Bonjour (مفيش service افتراضي، والـ mDNS بتاع Windows مرتبط باكتشاف الأجهزة مش resolver عام). iOS نعم، Android غالباً بس Private DNS/VPN بيكسّره.
- `something-random.virusai.local` هو **service instance name** مش hostname - المتصفح بيطلب A record لـ `virusai.local` بالظبط. لازم تعلن A/AAAA + `_http._tcp` service records.
- مكتبة الإعلان: `github.com/brutella/dnssd` (الأفضل، maintained، cross-platform، Bonjour conformance). `grandcat/zeroconf` متوقف شوية ومش متوافق تماماً. `hashicorp/mdns` غالباً client بس.
- **OPSEC:** الإعلان على `224.0.0.251:5353` link-local وكل حد على نفس الـ WiFi يشمه. `_virusai._tcp.local` أو TXT فيه version/OS/user = إفشاء إن فيه أداة اختبار اختراق على الشبكة.
- لو عملتها: مغلقة افتراضياً، `_http._tcp` عام، اسم/host عشوائي، TXT فاضي، واجهة LAN بس (مفيش VPN/virtual adapters)، ويفضل نافذة pairing قصيرة.

## 3.6 التوصية

خلي الـ engine على loopback. لو محتاج remote -> WireGuard/Tailscale + reverse proxy بـ TLS، **بعد** تعديل الفحوصات الحرفية في `pty_api.go`/`bridge.go`/`workspace.go`. mDNS اختياري ومغلق افتراضياً. قبل أي daemon: S1-S3، توكن مت storing، SCM handler، ومسارات صريحة.

---

# 4. تعارضات PRD و ADRs مطلوبة

لازم تتكتب كـ ADRs قبل الكود (مش drift):

1. **دور الـ local inference:** classifier/offline fallback فقط - مش محرك الـ Omni agent. (تثبيت قرار 2026-10-30).
2. **نموذج التعرض للشبكة:** loopback افتراضياً، remote عبر VPN/TLS مش mDNS/HTTP مكشوف.
3. **دلالات الـ FP gate:** إيه اللي يمنع الإرسال، وإيه اللي يتسجّل بس، ومن يملك تجاوزه.
4. **تعارضات PRD تتحل صراحة:**
   - `PRD:446` 350MB مقابل 3GB GGUF.
   - `PRD:127-136` "isolated to 127.0.0.1" مقابل `0.0.0.0`.
   - جدول المنافذ 8790/8791/8792 مقابل 8793.
   - `PRD:442-443` cold start <45s/warm <3s مقابل تحميل موديل.
   - `README:116` / `PRD:146,154` ادعاء "remote web" غير متحقق.
5. `NOTICE` محتاج Apache-2.0 + MIT + source offer محدّث.
---

# 5. خطة التنفيذ المقترحة

| المرحلة | العمل | اللي يقبله | الأثر |
|---|---|---|---|
| 1 | FP gate في `orchestration.go:749-761` بـ off/shadow/enforce | الـ gate الموجود + test `server/finding_verification_test.go` | منع delivery findings بغير دليل |
| 2 | triage events + feature snapshot + `informative` + CVSS | numbered migration `db/migrations/NNNN_*.sql` | بيانات تكفي معايرة |
| 3 | حزمة الموديل المحلي (اختيارية) عبر judge profile | `server/intercept.go:71-86` + `llmrec` | classifier رخيص من غير تضخيم الـ installer |
| 4 | S1 + S2 + S3 | تقرير R2 + review files | إغلاق remote RCE قبل أي LAN |
| 5 | متطلبات السيرفس: توكن مت storing + SCM handler + مسارات صريحة | `server/auth.go`, `cmd/virusai/main.go` | daemon مش هيكسر أول تشغيل |
| 6 | LAN عبر TLS/VPN + تعديل الفحوصات + mDNS مغلق | `pty_api.go`, `bridge.go`, `workspace.go` | وصول التليفون بأمان |

الشغل لازم يدخل في خطة `specs/PLAN-2026-11-19.md` الحالية (`017 -> 002 -> 015 S1/S2 -> 014 -> 016 -> 005A -> 015 S3/S4`) مش جنبها. الـ phase 016 بالذات بيخطط لـ finding state machine ومنع self-validation - الـ FP gate لازم يتن-agreed معاه.

---

# 6. دروس منهجية للتنفيذ

- **Finder ما ينبّش validator:** الـ score الـ deterministic بيقول "مش متأكد"، مش "مؤكد". الـ critic/validator أدوار منفصلة.
- **مفيش severity من غير impact:** أي feature/score لازم يوصف principal + resource + consequence.
- **Evidence قبل synthesis:** الـ gate هيحكم على نص الأدلة، مش على نية الموديل.
- **النتيجة السلبية مقبولة:** لو مفيش findings تعدت الـ gate، ده delivery صحيح مش فشل.
- **الـ tree dirty:** ثبّت الـ commit واكتب أي deltas في ملف منفصل قبل ما تبدأ - الـ review files القديمة على الـ root بالفعل فيها تناقضات (R2 على `1a31098` + تعديلات غير commit).


---

# 7. الأساس العلمي لتقليل الـ False Positives (مرجع بحثي)

> داعم للقسم 1 - مضاف كمرجع بحثي عند الطلب. الترتيب هنا متوافق مع اللي العلم والخبرة العملية بتقوله.

## 7.1 إيه اللي العلم بيقوله عن تقليل الـ False Positives؟

من مراجعة أبحاث في الـ Program Analysis، Vulnerability Management، Attack Graphs، و Decision Theory، الطرق اللي ليها أساس علمي قوي بتتقسم لثلاث طبقات:

### الطبقة 1 (الأهم حالياً): Verification Gates + Evidence Quality

الأبحاث العملية (زي FailSafe protocol للـ Agentic Pentest، ودراسات triage في Bug Bounty) بتأكد إن أكبر مصدر للـ FP هو:

- تسجيل الـ Finding قبل ما يكون فيه دليل قابل للتكرار.
- الاعتماد على وصف الـ LLM من غير فحص الـ evidence الفعلي.

الطريقة العلمية هنا مش معقدة:

- حوّل التحقق لـ **gate** مش خطوة بعدية.
- كل Finding لازم يعدي على معايير أدلة واضحة: وجود transaction خام، نجاح Retest، تطابق الـ quote مع الـ response، عدم وجود counter-evidence.
- سجّل قرارات الـ triage بشكل immutable: مين قرر، ليه، وإيه الحالة النهائية (Confirmed / Informative / FP / Duplicate...).

من غير البيانات دي، أي نموذج احتمالي بعدين هيبقى مبني على هوا.

### الطبقة 2: Bayesian & Probabilistic Graphical Models

دي أكثر طريقة متكررة في الأبحاث القوية:

- **Bayesian inference على derivation graphs** (ورقة Bingo من PLDI): بتحوّل قواعد التحليل لشبكة بايزية، كل alarm بياخد confidence، ولما المستخدم (أو الـ retest) يدي feedback، الاحتمالات بتتحدث. النتيجة: تقليل عدد الـ alarms اللي محتاجة مراجعة بنسبة كبيرة عشان توصل لكل الـ true positives.
- **Bayesian Attack Graphs**: بتربط احتمالية نجاح كل خطوة في المسار، وتحدث الاحتمالات مع الأدلة الجديدة (زي ما في أبحاث CVSS Temporal + Bayesian Networks).
- استخدام الـ **uncertainty** نفسه (epistemic uncertainty من نماذج Bayesian) عشان تقرر أنهي Finding تستحق اهتمام، خصوصاً تحت قيود FP منخفضة جداً.

في VirusAI الأساس جاهز تقريباً:

- الـ Exploration Graph = derivation / attack graph.
- الـ Retest + Traffic Evidence + POE = evidence للـ update.
- Hermes RSI lessons = historical prior.

تقدر تبدأ بـ Bayesian update بسيط على مستوى الـ Finding، من غير شبكة معقدة من أول يوم.

### الطبقة 3: Operations Research والتحسين

OR مش بيحل مشكلة الـ FP لوحده، لكنه مفيد **بعد** ما يبقى عندك درجات ثقة وتكلفة:

- اختيار مجموعة الـ Findings اللي تستحق Retest عميق تحت ميزانية (tokens / وقت / عدد الـ Workers) -> مشكلة Knapsack أو Resource Allocation.
- إيجاد الـ minimal set من الإجراءات اللي بتكسر أكبر عدد من المسارات الخطرة في الـ Graph -> Hitting Set (مشكلة كلاسيكية في OR).
- ترتيب الأولويات تحت قيود متعددة (ثقة x تأثير x تكلفة) -> Multi-criteria decision أو weighted ranking.

يعني الـ OR هنا طبقة قرار فوق الثقة، مش بديل عنها. وفي أبحاث Attack Graph Analysis، بيتعاملوا مع الـ Graph أحياناً كـ Markov Decision Process ويحسبوا احتمالية النجاح بـ value iteration. ده قريب من OR / Dynamic Programming.

## 7.2 إزاي نطبق ده في VirusAI بطريقة علمية مش هبد؟

الترتيب المنطقي (متوافق مع القسم 1 والخبرة العملية):

**المرحلة 1 - Hard Gate (أعلى عائد فوري):** خلّي التحقق يحصل **قبل** ما الـ Finding يتسجل كـ "قابل للإرسال". لو فشل التحقق -> حالة غير قابلة للإرسال أو Informative، مع سبب واضح. ده لوحده بيقلل كمية الـ FP اللي بتوصل للتقارير بشكل كبير.

**المرحلة 2 - جمع Labels حقيقية:** كل قرار triage (Confirmed / FP / Informative / Duplicate) يتسجل مع snapshot من الأدلة وقت القرار، ونتيجة الـ Retest، وسياق الـ Graph. من غير الكمية دي من البيانات المصنفة، أي "نموذج احتمالي" هيبقى تخمين.

**المرحلة 3 - Confidence كمي + Bayesian Update:** بعد ما يبقى عندك بيانات: احسب prior من Hermes (نسبة النجاح التاريخية حسب نوع الثغرة / التقنية)، وكل دليل جديد (نجاح Retest، قوة الـ evidence، اتساق المسار في الـ Graph) يحدّث الـ posterior، واعرض الـ Confidence جنب كل Finding.

**المرحلة 4 - Optimization (OR) لو احتجت:** لما يكون عندك ثقة + تكلفة واضحة، استخدمها عشان تقرر أنهي Finding تعيد اختبارها بعمق، وترتب الـ Intents حسب القيمة المتوقعة مقابل التكلفة.

## 7.3 خلاصة الرأي العلمي

- أقوى وأرخص خطوة دلوقتي: **بوابة تحقق حاسمة + تسجيل triage سليم**.
- الاحتمالات (Bayesian) ليها أساس بحثي قوي جداً، وتناسب الـ Graph والأدلة اللي عندك.
- Operations Research مفيد كطبقة قرار لاحقة، مش كحل أول للـ FP.
- Dempster-Shafer (نظرية الأدلة) موجودة في الأبحاث لما الاحتمالات الدقيقة صعبة، لكنها أثقل وأقل ضرورة في المرحلة دي.

لو بدأت بالـ Gate + Labels، هتكون بتبني على علم حقيقي، وهتقدر بعدين تقيس التحسن (Precision عند thresholds مختلفة) بدل ما تدّعي تحسن من غير قياس.

---

# 8. Recon Workflow (من الرسم المرفق)

> نسخ نصي/Mermaid للرسم. الحلقة المتقطعة من خطوة 8 راجعة لخطوة 2 هي الجزء المهم: كل API/Host جديد يرجع يتدمج ويتكرر منه.

```mermaid
flowchart TD
    S0["0. Scope"]
    S0 --> PR["Passive Reconnaissance"]

    PR --> A1["ASN"]
    PR --> A2["SSL certificate / CT logs"]
    PR --> A3["DNS history"]
    PR --> A4["Google / GitHub dorks"]
    PR --> A5["Passive subdomains"]
    PR --> A6["Historical URLs"]

    A1 --> T1["amass intel / bgp.he.net"]
    A2 --> T2["crt.sh / censys"]
    A3 --> T3["SecurityTrails"]
    A4 --> T4["Shodan / GitHub search"]
    A5 --> T5["subfinder / assetfinder / amass"]
    A6 --> T6["gau / waybackurls"]

    T1 --> S2["2. Consolidate and Dedupe (new / soft-4u)"]
    T2 --> S2
    T3 --> S2
    T4 --> S2
    T5 --> S2
    T6 --> S2

    S2 --> AR["Active Reconnaissance"]
    AR --> B1["DNS / Subdomain Enumeration"]
    AR --> B2["Port Scanning"]
    AR --> B3["Service Enumeration"]
    B1 --> U1["puredns / dnsx / alterx"]
    B2 --> U2["naabu / nmap"]
    B3 --> U3["nmap -sV / banners"]

    U1 --> S4["4. Live Host Probing and Fingerprinting (httpx, screenshots)"]
    U2 --> S4
    U3 --> S4

    S4 --> S5["5. Prioritize Targets (admin, api, dev, staging, old)"]
    S5 --> C1["Katana (crawling)"]
    S5 --> C2["Burp Professional"]
    S5 --> C3["ffuf + wordlists (brute force)"]

    C1 --> D1["Content Discovery"]
    C2 --> D1
    C3 --> D1
    C1 --> D2["Endpoint Discovery"]
    C2 --> D2
    C3 --> D2

    D1 --> S7["7. JavaScript Analysis (LinkFinder, jsIuice)"]
    D2 --> S7
    S7 --> S8["8. API and Parameter Extraction (arjun, paramspider)"]
    S8 -. "new hosts / subdomains / APIs" .-> S2
    S8 --> S9["9. Authentication and Session Mapping"]
    S9 --> S10["10. WebSocket and Special Endpoints"]
    S10 --> S11{"11. Targeted Scan (nuclei)"}
    S11 --> S12["12. Manual Testing"]
```

## 8.1 الخريطةTools

| الخطوة | الأدوات |
|---|---|
| ASN | amass intel / bgp.he.net |
| SSL / CT | crt.sh / censys |
| DNS history | SecurityTrails |
| Dorks | Shodan / GitHub search |
| Passive subdomains | subfinder / assetfinder / amass |
| Historical URLs | gau / waybackurls |
| DNS / Subdomain enum | puredns / dnsx / alterx |
| Port scanning | naabu / nmap |
| Service enum | nmap -sV / banners |
| Live probing | httpx / screenshots |
| Crawling | Katana |
| Proxy | Burp Professional |
| Brute force | ffuf + wordlists |
| JS analysis | LinkFinder / jsIuice |
| API / params | arjun / paramspider |
| Targeted scan | nuclei |

## 8.1.1 الربط بباقي الملف

مخرجات خطوة 2 (Consolidate and Dedupe) وخطوة 8 (API / Parameter Extraction) هي اللي بتغذّي الـ Exploration Graph و`coverage_ledger` في القسم 1.3 و1.6 - يعني هي نفسها مدخلات "أضعف نقطة" والـ prior في القسم 7.2. الحلقة الراجعة من 8 إلى 2 هي اللي بتخلي الـ dedupe مش خطوة واحدة.
---

> **End of document.** هذا ملف تفكير/تخطيط - لا يحتوي على كود ولم يُنفّذ أي منه.