# VirusAI — مراجعة كود شاملة (R2)

> **تاريخ المراجعة:** 19 نوفمبر 2026
> **مراجعة عند:** HEAD `1a31098` + التعديلات غير المحفوظة الجارية في شجرة العمل (انظر §8)
> **النطاق:** Core Go Engine + Interceptor Proxy + Embedded PostgreSQL + Web App (Next.js 16) + Desktop App (Electron 45)
> **المنهجية:** مراجعة مصدرية (white-box) وفق skill `codeaudit` — جرد المدخلات، التتبع الأمامي نحو الـ sinks، ثم تحقّق. **لم يتم** أي تعديل على الكود.
> **ما تم تشغيله فعليًا:** `go build ./...` (نجح)، `tsc --noEmit` للديسكتوب (نجح)، `npm run check` للويب (فشل).
> **ما لم يتم تشغيله:** `go vet` (فشل بسبب ذاكرة الجهاز)، وأي اختبار runtime/اختراق فعلي.

---

## 1. الملخص التنفيذي

المشروع في حالة نضج هندسي عالية جدًا مقارنة بحجمه (~143,500 سطر Go + ~66,000 سطر TS/TSX، 304 ملف اختبار Go). الطبقة الأمنية الأساسية (JWT، bcrypt، تشفير الأسرار، عزل Electron، سجن الـ workspace، CORS) **سليمة ومُنفّذة باحتراف**.

لكن يوجد **مسار واحد حرج مفتوح** يجعل كل الطبقة الأمنية قابلة للانهيار عمليًا: نافذة التصفح الأمني في وضع الـ Web (`/api/browser/proxy-view`). هذه النافذة (1) تحقن رمز الجلسة JWT داخل كل صفحة هدف يتم تصفحها، و(2) تُقدّم HTML/JS الهدف من نفس أصل المحرك، و(3) فلتر الـ SSRF فيها ضعيف. أي موقع تُصفحه (أو أي موقع مخترق يوجّهك) يمكنه قراءة التوكن والوصول الكامل للـ API — بما في ذلك WebSocket للـ PTY أي تنفيذ أوامر على جهاز المشغّل.

إلى جانب ذلك: بوابة الموافقة على الأهداف (Target Gate) **اختيارية ومُعطّلة افتراضيًا** بينما التوثيق يعلن fail-closed، وأداة `update_custom_tool` تسمح للموديل بإعادة تفعيل أدوات تنفيذ أوامر دون مراجعة بشرية، وتوجد 6,727 سطر كود Mock ما زال يُحزَّم في الويب مع مفتاح تجاوز مصادقة.

### التقييم

| المحور | التقييم | ملاحظة |
| :--- | :---: | :--- |
| نظافة الكود | 8.5/10 | صفر `TODO/FIXME`، 4 حالات `any` فقط في الويب، لكن `npm run check` أحمر |
| البنية المعمارية | 8/10 | فصل ممتاز للأنظمة، لكن `server.go` = 3,665 سطر و181 ملفًا مسطّحًا |
| صحة اللوجيك | 8/10 | المنطق سليم عمومًا؛ أعطال محصورة في proxy-view |
| الأمان | **5.5/10** | أساس قوي + ثغرة توكن حرجة + SSRF + تجاوز بوابة الأدوات |
| التطهير من ARTEX | 7/10 | الكود نظيف 100%؛ التوثيق وCHANGELOG غير نظيفين |
| الاحترافية والتنظيم | 8/10 | CI ممتاز؛ لكن ملفات مراجعة قديمة مُضلِّلة وملفات 70MB في الجذر |

**الحكم:** لا يُنصح بالتشغيل على شبكة غير موثوقة أو تصفح أهداف خارجية قبل معالجة S1 و S2 و S3.

---

## 2. النتائج الأمنية (مرتّبة بالخطورة)

| # | الخطورة | العنوان | الموضع |
| :-- | :--- | :--- | :--- |
| S1 | 🔴 حرجة | حقن JWT في كل صفحة يتم تصفحها | `server/browser_proxy.go:201-212,295` |
| S2 | 🔴 حرجة | SSRF في proxy-view + تعطيل التحقق من TLS | `server/browser_proxy.go:113,129-131,342-352` |
| S3 | 🟠 عالية | تجاوز حارس الأدوات عبر `update_custom_tool` | `server/platform_tools.go:241-270` → `db/tools.go` |
| S4 | 🟠 عالية | مفتاح تجاوز مصادقة في الويب + كود Mock مُحزَّم | `web/src/proxy.ts:10`، `web/src/lib/mock/*` |
| S5 | 🟡 متوسطة | قبول `?token=` على كل المسارات | `server/auth.go:246` |
| S6 | 🟡 متوسطة | لا إبطال للجلسة عند الخروج + لا هوية مستخدم حقيقية | `server/auth.go:293-316,159` |
| S7 | 🟡 متوسطة | بوابة الأهداف اختيارية والتوثيق يزعم fail-closed | `server/server.go:1284`، `SECURITY.md:16` |
| S8 | 🟡 متوسطة | فحص Origin للـ PTY متساهل | `server/pty_api.go:38-53` |
| S9 | 🟢 منخفضة | غياب تحقق same-origin للطلبات المُعدِّلة | `server/middleware.go` |
| S10 | 🟢 منخفضة | أسرار على القرص بصلاحيات 0644 | `jwt.key`، `secret.key` |
| S11 | 🟢 منخفضة | `/metrics` و`/api/docs` بلا مصادقة | `server/auth.go:236-247` |
| S12 | 🟢 منخفضة | لا فحص ثغرات تبعيات في CI | `.github/workflows/ci.yml` |

### S1 — تسريب رمز الجلسة إلى كل موقع يتم تصفحه (حرجة)

`browser_proxy.go` يبني `proxyBase = proxyRoot + "/api/browser/proxy-view?" + tokQuery + "url="` حيث `tokQuery = "token="+tok+"&"`، ثم يحقن هذا داخل `<script>` في جسم صفحة الهدف. كما أن `iframe.src` نفسه يحمل `?token=` (`browser-pane.tsx:151-162`).

الـ iframe محمي بـ `sandbox="allow-scripts allow-forms allow-popups allow-modals"` بلا `allow-same-origin`، لذا **لا** يستطيع الهدف قراءة كوكي المحرك — لكنه يستطيع ببساطة قراءة `location.search` أو نص السكربت المحقون، ويحصل على JWT كامل. النتيجة: أي هدف (أو إعلان/سكربت خارجي داخل الهدف) يستخرج التوكن ويستخدمه على `/api/*`، بما في ذلك `/api/pty` (WebSocket) = تنفيذ أوامر على جهاز المشغّل.

**الإصلاح:** لا تُحقن التوكن إطلاقًا. اعتمد على الكوكي فقط لمسار proxy-view، وأضف `Referrer-Policy: no-referrer`، وقدّم المحتوى المُوكَّل من أصل/منفذ منفصل بلا كوكيز.

### S2 — SSRF وضعف فلترة المضيف (حرجة)

`isBlockedHost` فحص نصّي يغطي `localhost`, `127.*`, `::1`, `0.0.0.0`, `169.254.169.254` فقط. لا يغطي:
- `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7` (شبكة المشغّل الداخلية)
- `100.100.100.200` (Alibaba metadata) وأي metadata خارج link-local
- أسماء DNS تُحلّ إلى تلك العناوين (لا فحص بعد الـ resolution، ولا حماية DNS rebinding)
- إعادة الفحص على الـ redirect نصّية أيضًا (`:129-131`)

مع `InsecureSkipVerify: true` (`:113`). المفارقة أن المشروع يملك بالفعل مدقّقًا قويًا (`intercept/target_exempt.go` — `IsPrivate`, metadata, IPv4-mapped) لكنه **غير مستخدم** هنا.

**الإصلاح:** استخدم `ValidateExemptionHost` بعد الـ resolution، و`net.Dialer.Control` للتحقق من العنوان المتصل فعليًا، واحذف `InsecureSkipVerify` (أو اقتصره على CA البروكسي).

### S3 — تجاوز سلسلة الموافقة على الأدوات (عالية)

- `create_custom_tool` يعطّل `command`/`script` تلقائيًا (`:229-231`) ✔
- `update_custom_tool` لا يعيد الفحص، ويمرّر `toDBTool(a)` حيث `enabled` افتراضيًا `true` (`:194-198`) و`kind`/`exec` من مدخلات الموديل
- `db.UpdateCustomTool` يكتب: `UPDATE tools SET ... enabled=$5, kind=$6, exec=$7` — أي أن الموديل يستطيع إنشاء أداة ثم تحويلها إلى `command` مفعّلة بأمر عشوائي، خارج `defaultEnabledTools` فلا تُفعّل عليها قواعد الاعتراض.

**الإصلاح:** في المسارين، أجبر `Enabled=false` عند أي تغيير في `kind`/`exec` التنفيذي واطلب تأكيدًا بشريًا صريحًا؛ وأضف هذه المفاتيح لقائمة الموافقة.

### S4 — تجاوز مصادقة الويب وكود Mock (عالية)

`web/src/proxy.ts:10`: `if (process.env.NEXT_PUBLIC_MOCK === "1") return NextResponse.next();`
مع `lib/auth.ts:18` (`return "mock-demo"`) و`lib/mock/handler.ts` (2,496 سطر) و`data.ts` (4,228 سطر) و`core.ts:11` الذي يعيد بيانات مزيفة عبر `mockHandle` بدل أي طلب شبكي.

المشكلة ليست في وضع العرض التجريبي نفسه، بل في أنه:
1. يُشغَّل بمتغير build-time يمكن أن يتسرّب إلى صورة إنتاج فتصبح بلا بوابة صفحات.
2. الكود كله يُحزَّم في الإنتاج (~6.7k سطر) ويزيد الحزمة ويشوّش القراءة.

**الإصلاح:** احصر الـ mock في `NODE_ENV !== "production"` أو انقله إلى حزمة dev منفصلة، وأزل فرع التجاوز من `proxy.ts` نهائيًا.

### S5–S8 (متوسطة)

- **S5:** `extractToken` يقبل `?token=` لكل المسارات لا للـ SSE فقط؛ التوكن يظهر في سجلات البروكسي التي يسجّلها التطبيق نفسه، وفي history/referer.
- **S6:** `authLogout` يمسح الكوكيز فقط؛ التوكن المسروق يبقى صالحًا 7 أيام. `signJWT` يضع `Subject:"VirusAI"` دائمًا، و`authMe` يعيد `role:"operator"` ثابتًا — أي أن RBAC المذكور في PRD غير منفّذ وتوقيع `decided_by` في سجل التدقيق بلا معنى.
- **S7:** `TargetGate *bool // opt-in; omitted/null = off` — بوابة موافقة الأدوات معطّلة افتراضيًا وتعود فورًا بلا تدقيق. بوابة البروكسي (MITM) فعلًا fail-closed (`traffic/scope_gate.go`)، لذا التوثيق نصف صحيح فقط.
- **S8:** `CheckOrigin` يقبل أي `file://` وأي `localhost` بأي منفذ، وOrigin فارغ.

### ما تم التحقق من سلامته (يُحسب للكود)

- توكن إعداد 128-bit، مقارنة ثابتة الزمن، يُستهلك مرة واحدة، و`ON CONFLICT DO NOTHING` يمنع race الاستيلاء.
- JWT HS256 مع قفل الخوارزمية على HMAC فقط (يمنع `alg:none` وRS256→HS256)، مفتاح 256-bit، ملف 0600، تدوير فوري عند تغيير كلمة المرور.
- bcrypt cost 10 + سياسة كلمة مرور 12 حرفًا/72 بايت مفروضة على الخادم.
- تشفير AES-256-GCM `enc:v1:` مع nonce عشوائي وAAD مربوط بالعمود، وفشل مغلق عند مفتاح خاطئ (`db/secrets.go`).
- سجن الملفات: `filepath.Clean` + فحص البادئة + مشي `EvalSymlinks` (`server/workspace.go:34-63`)؛ ونفس المنطق في `desktop/src/main/fsbridge.ts`.
- Electron: `contextIsolation`, `sandbox`, `nodeIntegration:false`, بلا preload في تبويبات المتصفح، حارس `senderFrame` للـ IPC (`index.ts:239-250`)، منع `file:/javascript:/vbscript:`، `setCertificateVerifyProc`.
- CORS بقائمة حرفية بلا wildcard مع `Vary: Origin`، و`nosniff`/`X-Frame-Options`/HSTS.
- كل استعلامات SQL المفحوصة مُعاملة (parameterized) — `db/guard_audit.go`, `db/asset_dsl.go`, `db/tools.go`. لا يوجد بناء SQL من مدخلات المستخدم.
- محدّد معدل الطلبات على login/init/change-password مع `Retry-After` وXFF واعٍ بالـ trusted proxies.

---

## 3. صحة اللوجيك

- **البناء:** `go build ./...` ينجح (go1.27.0 على ويندوز، والموديول يعلن `go 1.26.10`).
- **الديسكتوب:** `tsc --noEmit` ينجح بلا أخطاء.
- **`browser_proxy.go`:** إعادة كتابة الجسم بـ `strings.ReplaceAll(bodyStr, "crossorigin", "")` تُطبَّق على النص كله (بما فيه JS/JSON) وقد تُفسد محتوى الصفحات؛ كما أن قراءة الجسم محدودة بـ 8MB بلا معالجة للـ `Content-Encoding` غير المتوقّع.
- **`handleRoute`:** يضاعف كل مسار تحت `/api` و`/api/v1` — يعمل، لكنه يضاعف جدول التوجيه بلا سياسة إهمال (deprecation)، ودالة `registerRoutes` بطول 364 سطرًا.
- **`web/src/proxy.ts`:** يصدّر `proxy` **و** `middleware` معًا — يجب التأكد من أيّهما يُستدعى فعليًا في Next 16 (يحتاج تحققًا)؛ عمليًا الحماية الحقيقية في Go `requireAuth`، والملف طبقة توجيه صفحات فقط.

---

## 4. ARTEX — البقايا

**الكود (Go/TS/TSX): نظيف تمامًا — صفر إشارة.** لا توجد أي متغيرات `ARTEX_*` في الشيفرة (المستخدم `VIRUSAI_*`).

البقايا كلها في التوثيق والمواصفات:

| الملف | العدد | التقييم |
| :--- | :--: | :--- |
| `CHANGELOG.md` | 41 | **الأخطر** — سجل إصدارات منتج آخر، يذكر `github.com/BaaRai/ARTEX` في تعليمات attestation و`ARTEX_*` env vars |
| `sidequestion/README.md` | 2 | العنوان حرفيًا `# ARTEX /btw` |
| `sidequestion/CONTEXT_BUDGET.md` | 2 | مسارات `/private/tmp/artex-*` |
| `sidequestion/validation-2026-09-10.json` | 2 | نتائج اختبار منتج آخر |
| `specs/001, 009, 011, 012, README` | 27 | مواصفات مبنية على أساس ARTEX |
| `VirusAI_Code_Review.md` / `..._2026-11-19.md` | 20 | تقارير مراجعة (ميتا) |

**التوصية:** أعد كتابة `CHANGELOG.md` بالكامل لتاريخ VirusAI، وانقل `sidequestion/` إلى توثيق داخلي بلا اسم قديم أو أعد تسمية مفاهيمه، ونظّف ملفات `specs/` التاريخية أو ضعها تحت `specs/archive/` مع تنويه.

---

## 5. البنية والتنظيم

### نقاط القوة
- فصل واضح للأنظمة: `traffic` (بروكسي + بوابة)، `intercept` (موافقات وأهداف)، `guard` (سياسة)، `agent` (تخطيط/تنفيذ)، `db` (طبقة بيانات)، `server` (HTTP)، `desktop` (Electron)، `web` (Next).
- 304 ملف اختبار Go، و`egress` مُختبر بـ race tests.
- CI محترم: `gofmt` + `go build` + `go vet` + `go test -p 1` + `go test -race` + `shellcheck` + `biome check` + `next build`، مع خدمة Postgres حقيقية واختبار المايغريشن.

### نقاط الضعف
1. **`npm run check` أحمر حاليًا:** 329 خطأ / 229 تحذيرًا / 180 ملفًا (الغالب `format` ثم `useSortedClasses` ثم `useTemplate`/`noNestedTernary`، و`noUnusedVariables`/`noUnusedImports`). بما أن CI يشغّل نفس الأمر، فالبوابة معطّلة عمليًا.
2. **ملفات ضخمة:** `server/server.go` 3,665 سطر؛ `server/` 181 ملفًا مسطّحًا؛ `db/` 135 ملفًا مسطّحًا. يُنصح بتقسيم إلى حزم فرعية (`server/api/tasks`, `server/ws`, `db/assets`, `db/agents`).
3. **كود Mock:** 6,727 سطرًا مستوردة استيرادًا ثابتًا في `api/core.ts` → تُحزَّم في الإنتاج.
4. **تقارير مراجعة قديمة مُضلِّلة في الجذر:** `VirusAI_Code_Review.md` (18-Nov) يوصي بحذف `proxy.ts` (توصية معكوسة) ويزعم "ARTEX نظيف 100%" وهو غير صحيح. يجب نقلها إلى `docs/reviews/` ووسمها `superseded`.
5. **مخلفات في مجلد العمل:** `virusai.exe` و`virusai-new.exe` (70MB لكل منهما، غير متتبعة لكنها في الجذر)، وملفات أعلى المستوى `debug.log`, `hs_err_pid20412.log`, `hs_err_pid8652.log`, `bb_nginx_*`, ومجلدات `go_cache/go_path/go_build/build` — يجب نقلها خارج المستودع.
6. **انحراف الإصدارات:** README يقول "Go 1.22+" و`go.mod` يقول `go 1.26.10`؛ `web` بإصدار 2.2.0 و`desktop` 0.1.0.
7. **مواصفات 014/015/016** موجودة كتخطيط فقط بلا تنفيذ — يجب توضيح ذلك في `specs/README.md`.

---

## 6. التوصيات — بترتيب الأولوية

### فوري (قبل أي استخدام على شبكة)
1. **S1:** أزل `token=` من `proxyBase` ومن `iframe.src`؛ اعتمد الكوكي فقط + `Referrer-Policy: no-referrer`.
2. **S2:** أعد كتابة `isBlockedHost` ليعتمد على `netip` بعد الـ resolution مستخدمًا `intercept/target_exempt.go`، وافحص العنوان في `Dialer.Control`، واحذف `InsecureSkipVerify`.
3. **S3:** أجبر `Enabled=false` ومنع تغيير `kind`/`exec` في `update_custom_tool` بلا تأكيد بشري.
4. **S4:** احذف فرع `NEXT_PUBLIC_MOCK` من `proxy.ts`، وانقل الـ mock خلف حزمة dev.
5. **S10:** اضبط صلاحيات `jwt.key`/`secret.key` على 0600 (أو DPAPI على ويندوز).

### قصير المدى (1–2 أسبوع)
6. **S5/S6:** اقتصر `?token=` على SSE/WS برمز مؤقت أحادي الاستخدام؛ أضف `jti`/token-version للإبطال الفوري عند الخروج.
7. **S7:** اجعل `TargetGate` افتراضيًا `true` للمهام الجديدة، أو صحّح `SECURITY.md` و`README` لوصف السلوك الفعلي.
8. **S8:** اربط Origin للـ PTY بأصل المحرك المضبوط وارفض `file://`.
9. أصلح `npm run check` (`biome check --write`) وأضف `go vet` محليًا كـ pre-commit.
10. راجع كود المحرك: `web/src/lib/mock/`، وتقارير المراجعة القديمة إلى `docs/reviews/`.

### متوسط المدى (1–3 أشهر)
11. أضف `govulncheck` + `npm audit`/Dependabot إلى CI (S12).
12. قدّم proxy-view من أصل منفصل (منفذ/دومين بلا كوكيز) لإنهاء انهيار حدود الثقة.
13. نفّذ RBAC فعليًا (جدول `users` موجود) بدل `Subject:"VirusAI"` الثابت، ليعود سجل التدقيق ذا معنى.
14. فكّك `server/server.go` و`server/` و`db/` إلى حزم فرعية.
15. أعد كتابة `CHANGELOG.md` ونظّف `sidequestion/` و`specs/` من ARTEX.

---

## 8. التعديلات غير المحفوظة أثناء المراجعة

ظهرت أثناء المراجعة تعديلات غير محفوظة (بدأت بعد بدء الفحص) — روجعت كلها ولم تُعدَّل:

| الملف | التغيير | التقييم |
| :--- | :--- | :--- |
| `desktop/src/main/certpin.ts` (جديد) | استخراج تثبيت شهادة CA البروكسي في وحدة مستقلة، مقارنة DER، رموز سبب للرفض (`no-ca`/`parse-error`/`issuer-mismatch`/`verify-failed`) | ✅ تحسين أمني جيد ومكتوب باحتراف |
| `desktop/src/main/index.ts` | إزالة الفحص المضمّن واستخدام `installCertPinning` | ✅ تبسيط سليم |
| `desktop/src/main/browser.ts` | ثابت `BROWSER_PARTITION` + تمرير سبب رفض الشهادة في `did-fail-load` | ✅ تشخيص أفضل |
| `web/src/components/ide/browser-pane.tsx` | إضافة شارة `PREVIEW` وتسمية أوضح للـ iframe | ℹ️ تحسين واجهة فقط |
| `specs/*.md` | تحديث حالة المواصفات إلى "approved – no code written" | ℹ️ توثيق |

**مهم:** لا شيء من هذه التعديلات يعالج S1 أو S2 أو S3 أو S4. حقن التوكن في `proxyBase` و`iframe.src` لم يتغيّر، و`isBlockedHost` لم يتغيّر، و`update_custom_tool` لم يتغيّر.

**تحقق بعد التعديلات:** `tsc --noEmit` للديسكتوب ينجح (exit 0) مع الملفات الجديدة.

---

## 7. حدود المراجعة

- لا اختبار runtime للبروكسي أو الـ PTY أو الـ WebSocket؛ النتائج الأمنية مبنية على تتبّع مصدري مؤكَّد، لا على PoC مُنفَّذ.
- `go vet` لم يُكمل: فشل بيئي (`The paging file is too small` / out of memory) وليس خطأ كود.
- لا فحص CVE/SCA للتبعيات (`norma`, Electron 45, Next 16).
- `WebLandingPage` مستودع متداخل منفصل ولم يُراجع.
- لا اختبار واجهة/تصفح فعلي.
