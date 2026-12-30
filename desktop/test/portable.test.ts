import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";

import { decidePortableProfile, PORTABLE_DATA_DIR } from "../src/main/portable";

const exeDir = path.join(path.sep, "opt", "VirusAI");

test("an installed build keeps Electron's profile", () => {
  const decision = decidePortableProfile({
    isDev: false,
    exeDir,
    hasFlag: false,
    isWritable: () => true,
  });
  assert.equal(decision.kind, "installed");
});

test("dev runs never redirect the profile, even with the flag present", () => {
  let probed = 0;
  const decision = decidePortableProfile({
    isDev: true,
    exeDir,
    hasFlag: true,
    isWritable: () => {
      probed += 1;
      return true;
    },
  });
  assert.equal(decision.kind, "installed");
  assert.equal(probed, 0, "dev must not probe the filesystem");
});

test("a writable portable folder holds the profile beside the executable", () => {
  const decision = decidePortableProfile({
    isDev: false,
    exeDir,
    hasFlag: true,
    isWritable: () => true,
  });
  assert.equal(decision.kind, "portable");
  assert.equal(
    decision.kind === "portable" ? decision.userData : "",
    path.join(exeDir, PORTABLE_DATA_DIR),
  );
});

test("a read-only portable folder falls back instead of failing later", () => {
  const decision = decidePortableProfile({
    isDev: false,
    exeDir,
    hasFlag: true,
    isWritable: () => false,
  });
  assert.equal(decision.kind, "fallback");
  assert.equal(
    decision.kind === "fallback" ? decision.attemptedDir : "",
    path.join(exeDir, PORTABLE_DATA_DIR),
  );
});

test("the writability probe targets the portable folder, not the executable folder", () => {
  const probed: string[] = [];
  decidePortableProfile({
    isDev: false,
    exeDir,
    hasFlag: true,
    isWritable: (dir) => {
      probed.push(dir);
      return true;
    },
  });
  assert.deepEqual(probed, [path.join(exeDir, PORTABLE_DATA_DIR)]);
});
