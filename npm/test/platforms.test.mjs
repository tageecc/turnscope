import assert from "node:assert/strict";
import test from "node:test";

import {
  artifactName,
  platformForRuntime,
  platforms,
} from "../lib/platforms.mjs";

test("platform matrix contains unique runtime and package names", () => {
  assert.equal(platforms.length, 6);
  assert.equal(
    new Set(platforms.map((platform) => platform.key)).size,
    platforms.length,
  );
  assert.equal(
    new Set(platforms.map((platform) => platform.packageName)).size,
    platforms.length,
  );
});

test("runtime names map to Go build targets", () => {
  const darwin = platformForRuntime("darwin", "x64");
  assert.equal(darwin?.goos, "darwin");
  assert.equal(darwin?.goarch, "amd64");
  assert.equal(artifactName(darwin), "turnscope-darwin-x64");

  const windows = platformForRuntime("win32", "arm64");
  assert.equal(windows?.goos, "windows");
  assert.equal(windows?.goarch, "arm64");
  assert.equal(artifactName(windows), "turnscope-win32-arm64.exe");
});

test("unsupported runtime has no mapping", () => {
  assert.equal(platformForRuntime("freebsd", "x64"), undefined);
});
