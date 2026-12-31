# الفجوات بين main و0.2.0-beta — snapshot

**Snapshot بتاريخ 2026-12-31 12:50 EET، على `main` عند `a67dbe1`.**
الملف ده صورة لحظتها، مش وثيقة حيّة: الأرقام والفروع والـstatus اتقاسوا في الوقت ده وبتتغير بعديه. اللي بيقراه بعد كده يعيد القياس لو محتاج القيمة الحالية، ويعتبر اللي مكتوب هنا تاريخ.
**الترتيب**: باللي بيمنع الـtag، مش برقم الـspec. كل بند جنبه دليله من الشجرة.

## أ. بيمنع الـtag نفسه

1. **النسخة بقت في مكان واحد، بس الـrelease لسه من غير tag.** بعد #221 على main: `VERSION` = `0.2.0-beta.1`، و`web/package.json` و`desktop/package.json` وأحدث سكشن في `CHANGELOG.md` كلهم بيطابقوها، و`scripts/check-version.sh` بيفشل لو حد اختلف. الفجوة الباقية أضيق: **التاج الوحيد في الريبو لسه `v0.1.0-beta.1`**، فاللي بيتنزّل من الـtags مش هو اللي على main. عمل الـtag مالك في لحظة الإصدار، والـCHANGELOG بيفضل `unreleased` لحد ما `checklist.md` يكتمل.
   فرع `chore/023-t070-version-bump` **متدمج بالكامل** (`git rev-list --count a67dbe1..origin/chore/023-t070-version-bump` = 0) ومتأخر عن `a67dbe1` بـ315 commit (`git rev-list --count origin/chore/023-t070-version-bump..a67dbe1` = 315). ادماجه هيرجّع ملفات قديمة؛ الصح يتشال، مش يتدمج.
   الـengine (`cmd/virusai/main.go`) بيفضل `dev` بقصد لحد ما `build.sh` تحقن `VIRUSAI_BUILD_VERSION` بـ`-ldflags`، فده تصميم مش تعارض.
2. **الـbinaries مش موقّعة** (issue 3، T051). التوقيع محتاج شهادة، ودي action مالك (O-01)، مش شغل وكيل. beta عام بأربع تحذيرات SmartScreen = أسوأ انطباع أول ممكن.
3. **الـpackaged build عمره ما اتجرّب.** T052 وT073 لسه. `checklist.md` نفسه بيقول "not exercised in a packaged build" على issues 1 و2، و"not verified: a real Windows extraction" على 15. الـCI بيبني ويختبر الـengine والـweb، ومابيشغّلش الـinstaller.
4. **البند الأمني الأول اتقفل، والتاني طلع متعمل أصلًا.** (issue 7) الـworkspace file API كان بيخفي `pg`/`traffic`/`bridge.json`/`keys` من الـlist بس، وكل الـsurfaces التانية كانت بتخدمهم بالمسار — اتصلح في #224: `wsRefuseInternal` بيشتغل على list/read/download/write/mkdir/delete/upload وبيرفض 403 برسالة مسمّاة، ومتسكوب على الـengine root عشان مجلد `keys` بتاع المشروع يفضل شغال. (issue 8) المفاتيح **مش** بتتكتب جنب الـexe في وضع التنصيب: `config.KeyDir()` بيرجع مكان per-user (`%APPDATA%\VirusAI\keys`, `~/Library/Application Support/VirusAI/keys`, `$XDG_DATA_HOME/virusai/keys`)، و`VIRUSAI_JWT_KEY_DIR` بيغيّره، والمفاتيح القديمة بتتنسخ مش بتتنقل — والتلاتة متغطيين بـ`TestKeyDirOverrideAndDefault` و`TestKeyDirPerPlatform` و`TestKeyDirMigrationKeepsExistingKey` اللي شغالين على main. اللي لسه: التحقق على build متنصّب حقيقي (T033/T052)، وده محتاج جهاز Windows (بند 3 في قايمة اللي محتاج المالك).
   ملاحظة: وضع portable بيحط المفاتيح في `BaseDir()/keys` جنب الـexe **بقصد** — الـportable كله جنب الـexe، وده تعريفه مش عيب.
5. **كلام الصفحة مش مطابق للسلوك**: "run directly from any folder" على الـexe القديم (15)، ورقم cold-start واحد (16)، وسطر المدعوم (12) — T062 لسه.

## ب. مكتوب وأخضر، بس على فرع مش على main

- **#75** (scope matrix 5/5) و**#42** (proxy attribution challenge) — الاتنين لسه open، والـ`checklist.md` بيستشهد بيهم كدليل على إغلاق issues 1 و6. يعني الدليل بيشاور على كود مش في main.
- **18 فرع** عندهم commit مش في main، من إجمالي **170** فرع remote — مقاسين 2026-12-31 12:50 EET بعد `git fetch --prune` (`git branch -r --no-merged origin/main | grep -v HEAD | wc -l` = 18، و`git branch -r | grep -v HEAD | wc -l` = 170). الفروع بتزيد طول الليل، فالرقم بتاع اللحظة دي بس. أمثلة منهم: `fix/016-t02..t05-verify` (أربعة)، `feat/022-verify`, `feat/005B-importer`, `fix/018-scope-attacks`, `test/023-t041-port-decisions`, `integration/016`. مش كلهم يستاهزوا الدمج، بس كل واحد فيهم شغل مدفوع ومش محسوب.

## ج. متدمج وأخضر، بس مش متجرّب فعليًا

- **الـfalse-positive gate (020b) شغال off افتراضيًا.** `VIRUSAI_FINDING_GATE` لازم يتظبط `enforce` عشان يرفض. فالـbeta بتطلع للناس من غير الحماية اللي 020b اتبنت عشانها، والتستات بتاعة enforce شغالة في CI بس مش الحالة اللي المستخدم هيشوفها.
- **SARIF: الشكل مضمون، الـconformance لأ.** فحص الـschema تست ورا flag و خطوة الـCI لسه معلّقة (مسجّل في `verify/G-ship.md`).
- **الـdesktop/Electron مفيش له تشغيل حقيقي.** proxy attribution، الـportable profile، والـport conflict — كلهم unit-tested على Linux CI، ومفيش تشغيل على Windows أو على installer.
- **الصفحات اللي بنيتها (Exports، Threat model)** اتفحصت بصريًا في demo mode واتايب-تشيكد، بس مفيش e2e بيشغّلها على engine حقيقي بصفوف حقيقية. أول مستخدم بيدوس هيكون أول واحد يشوفها ببياناته.
- **49 موضع `t.Skip(`** في 39 ملف تست (`grep -rn 't.Skip(' --include=*_test.go . | wc -l` = 49 موضع، و`grep -rln` = 39 ملف). اللي بيعتمد على `VIRUSAI_PG_DSN` بيشتغل في CI (الـworkflow بيظبطه مع خدمة postgres)، بس أي skip لسبب تاني بيبقى صامت في تقرير CI.

## د. specs لسه مش مكتوبة والـbeta بتحكي عليها

- **021 external Strix engine**: 29 task، صفر كود. و019 و020 بيشاوروا عليه.
- **008 backend hardening**, **014 control plane**: صفر.
- **005 / 005A / 005B** (providers + skill packs): `tasks.md` بيقول 11/8/18 متعلّمين، و`spec.md` بيقول "implementation not started, no code written" — تناقض بين الملفين.
- **مش هنبنيها بقصد ومكتوب ليه**: `web_search` (محتاج backend مدفوع)، وSARIF conformance CI step.

## هـ. حاجات في الشجرة نفسها هتبان وحشة في ريبو عام

- **سطور الـStatus في الـspecs بتكذّب الكود**: 019 و020 و021 و024 كلهم مكتوب فيهم "Spec complete - implementation not started, no code written"، وفي نفس الوقت 020 فيه 22 task متعلّم و024 فيه 37، والكود بتاعهم على main. أي حد يفتح الريبو هيقرا حاجة ويشوف عكسها.
- **023 نفسه 0/40 متعلّم** في `tasks.md`، بينما `checklist.md` بتاعه فيه دليل على 8 issues اتقفلوا فعلًا. الـcheckboxes مش بتعكس الواقع في الاتنين.
- **`web/src/app/(external)/page.tsx`** فيه `return <>Coming Soon</>` بعد `redirect()` — كود ميت، بس شكله placeholder لو حد قراه.

## اللي مش متحقق منه في القايمة دي

ماشغّلتش installer ولا Windows ولا الـdesktop suite، فبنود (أ) 3 و4 و(ج) الـdesktop مبنية على `checklist.md` والكود مش على تشغيل مني. الباقي متأكد منه من الشجرة: الأرقام، الفروع، الـflags، التستات، وسطور الـstatus.
