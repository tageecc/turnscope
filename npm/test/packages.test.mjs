import assert from "node:assert/strict";
import { chmod, mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

import { artifactName, platforms } from "../lib/platforms.mjs";
import { validateVersion } from "../scripts/build-binaries.mjs";
import { buildPackages } from "../scripts/build-packages.mjs";
import { distTagForVersion } from "../scripts/publish-packages.mjs";
import { verifyPackages } from "../scripts/verify-packages.mjs";

test("semantic versions are validated before packaging", () => {
  assert.doesNotThrow(() => validateVersion("1.2.3"));
  assert.doesNotThrow(() => validateVersion("1.2.3-beta.1+build.5"));
  assert.throws(() => validateVersion("v1.2.3"), /Invalid semantic version/);
  assert.throws(() => validateVersion("1.2"), /Invalid semantic version/);
  assert.throws(() => validateVersion("1.2.3-01"), /Invalid semantic version/);
});

test("npm dist-tags distinguish stable and prerelease versions", () => {
  assert.equal(distTagForVersion("1.2.3"), "latest");
  assert.equal(distTagForVersion("1.2.3+build.5"), "latest");
  assert.equal(distTagForVersion("1.2.3-beta.1"), "next");
});

test("buildPackages creates and verifies the complete npm package set", async () => {
  const temporary = await mkdtemp(join(tmpdir(), "turnscope-npm-test-"));
  const artifacts = join(temporary, "artifacts");
  const output = join(temporary, "packages");
  await mkdir(artifacts, { recursive: true });

  try {
    for (const platform of platforms) {
      const path = join(artifacts, artifactName(platform));
      await writeFile(path, `fixture for ${platform.key}\n`);
      if (platform.goos !== "windows") {
        await chmod(path, 0o755);
      }
    }

    const manifest = await buildPackages({
      version: "0.1.0-test.1",
      artifacts,
      output,
    });
    assert.equal(manifest.platforms.length, 6);

    const rootPackage = JSON.parse(
      await readFile(join(output, "turnscope", "package.json"), "utf8"),
    );
    assert.equal(rootPackage.name, "turnscope");
    assert.equal(rootPackage.version, "0.1.0-test.1");
    assert.equal(Object.keys(rootPackage.optionalDependencies).length, 6);

    const reports = await verifyPackages(output);
    assert.equal(reports.length, 7);
    assert.equal(reports.at(-1).name, "@tageecc/turnscope-win32-x64");
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
});
