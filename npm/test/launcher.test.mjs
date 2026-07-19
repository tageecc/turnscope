import assert from "node:assert/strict";
import { join } from "node:path";
import test from "node:test";

import {
  resolveBinary,
  runBinary,
  TurnScopeLaunchError,
} from "../lib/launcher.mjs";

test("resolveBinary selects the package for the runtime", () => {
  let requested;
  const binary = resolveBinary({
    platform: "darwin",
    arch: "arm64",
    resolvePackage(specifier) {
      requested = specifier;
      return "/packages/darwin-arm64/package.json";
    },
    fileExists: () => true,
  });

  assert.equal(requested, "@tageecc/turnscope-darwin-arm64/package.json");
  assert.equal(binary, join("/packages/darwin-arm64", "bin", "turnscope"));
});

test("resolveBinary reports omitted optional dependencies", () => {
  assert.throws(
    () =>
      resolveBinary({
        platform: "linux",
        arch: "x64",
        resolvePackage() {
          throw new Error("missing");
        },
      }),
    (error) => {
      assert.ok(error instanceof TurnScopeLaunchError);
      assert.match(error.message, /--omit=optional/);
      assert.match(error.message, /@tageecc\/turnscope-linux-x64/);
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
