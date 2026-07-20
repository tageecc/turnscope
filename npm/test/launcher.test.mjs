import assert from "node:assert/strict";
import { join } from "node:path";
import test from "node:test";

import {
  resolveBinary,
  runBinary,
  TurnScopeLaunchError,
} from "../lib/launcher.mjs";

test("resolveBinary selects the bundled binary for the runtime", () => {
  const binary = resolveBinary({
    platform: "darwin",
    arch: "arm64",
    root: "/package",
    fileExists: () => true,
  });

  assert.equal(binary, join("/package", "vendor", "darwin-arm64", "turnscope"));
});

test("resolveBinary reports a missing bundled binary", () => {
  assert.throws(
    () =>
      resolveBinary({
        platform: "linux",
        arch: "x64",
        root: "/package",
        fileExists: () => false,
      }),
    (error) => {
      assert.ok(error instanceof TurnScopeLaunchError);
      assert.match(error.message, /bundled binary/);
      assert.match(error.message, /linux\/x64/);
      return true;
    },
  );
});

test("resolveBinary reports unsupported platforms", () => {
  assert.throws(
    () => resolveBinary({ platform: "freebsd", arch: "x64" }),
    /Unsupported platform freebsd\/x64/,
  );
});

test("runBinary returns the child exit code", async () => {
  const code = await runBinary(process.execPath, ["-e", "process.exit(7)"]);
  assert.equal(code, 7);
});

test("runBinary wraps spawn errors", async () => {
  await assert.rejects(
    runBinary("/path/that/does/not/exist", []),
    (error) => {
      assert.ok(error instanceof TurnScopeLaunchError);
      assert.match(error.message, /Failed to start/);
      return true;
    },
  );
});
