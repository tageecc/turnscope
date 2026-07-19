#!/usr/bin/env node

import { chmod, mkdir, rm } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { artifactName, platforms } from "../lib/platforms.mjs";
import { parseArguments, requireString } from "./arguments.mjs";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const repositoryRoot = resolve(scriptDirectory, "../..");

export function validateVersion(version) {
  const numeric = "(?:0|[1-9]\\d*)";
  const prereleaseIdentifier =
    "(?:0|[1-9]\\d*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)";
  const semver = new RegExp(
    `^${numeric}\\.${numeric}\\.${numeric}` +
      `(?:-${prereleaseIdentifier}(?:\\.${prereleaseIdentifier})*)?` +
      "(?:\\+[0-9A-Za-z-]+(?:\\.[0-9A-Za-z-]+)*)?$",
  );
  if (!semver.test(version)) {
    throw new Error(`Invalid semantic version: ${version}`);
  }
}

function commandOutput(command, args) {
  const result = spawnSync(command, args, {
    cwd: repositoryRoot,
    encoding: "utf8",
  });
  return result.status === 0 ? result.stdout.trim() : "unknown";
}

export async function buildBinaries({
  version,
  output,
  target = "all",
  commit = commandOutput("git", ["rev-parse", "HEAD"]),
  date = new Date().toISOString(),
}) {
  validateVersion(version);
  const outputDirectory = resolve(repositoryRoot, output);
  const selected =
    target === "all"
      ? platforms
      : platforms.filter((candidate) => candidate.key === target);
  if (selected.length === 0) {
    throw new Error(`Unknown target: ${target}`);
  }

  await mkdir(outputDirectory, { recursive: true });
  const built = [];
  for (const platform of selected) {
    const destination = resolve(outputDirectory, artifactName(platform));
    await rm(destination, { force: true });
    const ldflags = [
      "-s",
      "-w",
      `-X main.version=${version}`,
      `-X main.commit=${commit}`,
      `-X main.date=${date}`,
    ].join(" ");
    const result = spawnSync(
      "go",
      [
        "build",
        "-trimpath",
        "-ldflags",
        ldflags,
        "-o",
        destination,
        "./cmd/turnscope",
      ],
      {
        cwd: repositoryRoot,
        env: {
          ...process.env,
          CGO_ENABLED: "0",
          GOOS: platform.goos,
          GOARCH: platform.goarch,
        },
        stdio: "inherit",
      },
    );
    if (result.status !== 0) {
      throw new Error(`Go build failed for ${platform.key}`);
    }
    if (platform.goos !== "windows") {
      await chmod(destination, 0o755);
    }
    built.push(destination);
  }
  return built;
}

async function main() {
  const args = parseArguments(process.argv.slice(2), {
    output: ".dist/npm-binaries",
    target: "all",
  });
  const version = requireString(args, "version");
  const files = await buildBinaries({
    version,
    output: requireString(args, "output"),
    target: requireString(args, "target"),
    commit: typeof args.commit === "string" ? args.commit : undefined,
    date: typeof args.date === "string" ? args.date : undefined,
  });
  for (const file of files) {
    console.log(file);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`build-binaries: ${error.message}`);
    process.exitCode = 1;
  });
}
