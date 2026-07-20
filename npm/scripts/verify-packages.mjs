#!/usr/bin/env node

import { access, readFile, stat } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { platforms } from "../lib/platforms.mjs";
import { parseArguments, requireString } from "./arguments.mjs";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const repositoryRoot = resolve(scriptDirectory, "../..");

async function readJSON(path) {
  return JSON.parse(await readFile(path, "utf8"));
}

function packDryRun(directory) {
  const result = spawnSync("npm", ["pack", "--dry-run", "--json"], {
    cwd: directory,
    encoding: "utf8",
  });
  if (result.status !== 0) {
    throw new Error(result.stderr.trim() || `npm pack failed in ${directory}`);
  }
  const report = JSON.parse(result.stdout);
  if (!Array.isArray(report) || report.length !== 1) {
    throw new Error(`Unexpected npm pack report for ${directory}`);
  }
  return report[0];
}

export async function verifyPackages(root) {
  const outputDirectory = resolve(repositoryRoot, root);
  const manifest = await readJSON(resolve(outputDirectory, "manifest.json"));
  const rootDirectory = resolve(outputDirectory, manifest.root.directory);
  const rootPackage = await readJSON(resolve(rootDirectory, "package.json"));

  if (rootPackage.version !== manifest.version) {
    throw new Error("Root package version does not match manifest");
  }
  if (rootPackage.bin?.turnscope !== "bin/turnscope.js") {
    throw new Error("Root package does not expose the turnscope binary");
  }
  if (rootPackage.scripts?.preinstall || rootPackage.scripts?.postinstall) {
    throw new Error("Root package must not contain install lifecycle scripts");
  }

  if (rootPackage.optionalDependencies) {
    throw new Error("Root package must not depend on platform packages");
  }

  const reports = [];
  const rootReport = packDryRun(rootDirectory);
  const rootFiles = new Set(rootReport.files.map((file) => file.path));
  for (const required of [
    "bin/turnscope.js",
    "lib/launcher.mjs",
    "lib/platforms.mjs",
    "README.md",
    "LICENSE",
  ]) {
    if (!rootFiles.has(required)) {
      throw new Error(`Root npm package is missing ${required}`);
    }
  }
  const launcher = rootReport.files.find(
    (file) => file.path === "bin/turnscope.js",
  );
  if ((launcher?.mode & 0o111) === 0) {
    throw new Error("Root npm launcher is not executable");
  }
  for (const entry of manifest.root.binaries) {
    const platform = platforms.find((candidate) => candidate.key === entry.key);
    if (!platform) {
      throw new Error(`Unknown platform in manifest: ${entry.key}`);
    }
    const binary = resolve(rootDirectory, entry.binary);
    await access(binary);
    const binaryStat = await stat(binary);
    if (binaryStat.size === 0) {
      throw new Error(`Empty binary for ${entry.key}`);
    }
    if (platform.goos !== "windows" && (binaryStat.mode & 0o111) === 0) {
      throw new Error(`Binary is not executable for ${entry.key}`);
    }
    const packedBinary = rootReport.files.find((file) => file.path === entry.binary);
    if (!packedBinary) {
      throw new Error(`npm package is missing ${entry.binary}`);
    }
    if (platform.goos !== "windows" && (packedBinary.mode & 0o111) === 0) {
      throw new Error(`Packed binary is not executable for ${entry.key}`);
    }
  }

  reports.push(rootReport);
  return reports;
}

async function main() {
  const args = parseArguments(process.argv.slice(2), {
    root: ".dist/npm-packages",
  });
  const reports = await verifyPackages(requireString(args, "root"));
  for (const report of reports) {
    console.log(
      `${report.name}@${report.version}  ${report.size} bytes packed  ${report.unpackedSize} bytes unpacked`,
    );
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`verify-packages: ${error.message}`);
    process.exitCode = 1;
  });
}
