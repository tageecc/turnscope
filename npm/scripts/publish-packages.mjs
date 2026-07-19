#!/usr/bin/env node

import { readFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

import { parseArguments, requireString } from "./arguments.mjs";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const repositoryRoot = resolve(scriptDirectory, "../..");

function npmCommand(args, options = {}) {
  const command = process.platform === "win32" ? "npm.cmd" : "npm";
  return spawnSync(command, args, {
    encoding: "utf8",
    stdio: options.capture ? "pipe" : "inherit",
    cwd: options.cwd,
    env: process.env,
  });
}

function isPublished(name, version) {
  const result = npmCommand(["view", `${name}@${version}`, "version", "--json"], {
    capture: true,
  });
  if (result.status !== 0) {
    return false;
  }
  try {
    return JSON.parse(result.stdout) === version;
  } catch {
    return result.stdout.trim().replaceAll('"', "") === version;
  }
}

async function waitForPublished(name, version) {
  for (let attempt = 0; attempt < 12; attempt += 1) {
    if (isPublished(name, version)) {
      return true;
    }
    await new Promise((resolveDelay) => setTimeout(resolveDelay, 2500));
  }
  return false;
}

function publish(directory, { tag, dryRun }) {
  const args = ["publish", directory, "--access", "public", "--tag", tag];
  if (dryRun) {
    args.push("--dry-run");
  } else if (process.env.GITHUB_ACTIONS === "true") {
    args.push("--provenance");
  }
  const result = npmCommand(args);
  if (result.status !== 0) {
    throw new Error(`npm publish failed for ${directory}`);
  }
}

export function distTagForVersion(version) {
  return version.includes("-") ? "next" : "latest";
}

export async function publishPackages(root, { tag, dryRun = false } = {}) {
  const outputDirectory = resolve(repositoryRoot, root);
  const manifest = JSON.parse(
    await readFile(resolve(outputDirectory, "manifest.json"), "utf8"),
  );
  const publishTag = tag ?? distTagForVersion(manifest.version);

  for (const entry of manifest.platforms) {
    if (!dryRun && isPublished(entry.name, manifest.version)) {
      console.log(`already published: ${entry.name}@${manifest.version}`);
      continue;
    }
    publish(resolve(outputDirectory, entry.directory), {
      tag: publishTag,
      dryRun,
    });
  }

  if (!dryRun) {
    const availability = await Promise.all(
      manifest.platforms.map(async (entry) => ({
        entry,
        published: await waitForPublished(entry.name, manifest.version),
      })),
    );
    const missing = availability
      .filter(({ published }) => !published)
      .map(({ entry }) => `${entry.name}@${manifest.version}`);
    if (missing.length > 0) {
      throw new Error(`Platform packages are missing from npm: ${missing.join(", ")}`);
    }
  }

  if (!dryRun && isPublished(manifest.root.name, manifest.version)) {
    console.log(`already published: ${manifest.root.name}@${manifest.version}`);
    return manifest;
  }
  publish(resolve(outputDirectory, manifest.root.directory), {
    tag: publishTag,
    dryRun,
  });
  return manifest;
}

async function main() {
  const args = parseArguments(process.argv.slice(2), {
    root: ".dist/npm-packages",
  });
  await publishPackages(requireString(args, "root"), {
    tag: typeof args.tag === "string" ? args.tag : undefined,
    dryRun: args["dry-run"] === true,
  });
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`publish-packages: ${error.message}`);
    process.exitCode = 1;
  });
}
