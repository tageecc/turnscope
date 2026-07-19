#!/usr/bin/env node

import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

import { platformForRuntime } from "../lib/platforms.mjs";
import { parseArguments, requireString } from "./arguments.mjs";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const repositoryRoot = resolve(scriptDirectory, "../..");

function run(command, args, cwd) {
  const result = spawnSync(command, args, {
    cwd,
    encoding: "utf8",
    env: {
      ...process.env,
      npm_config_audit: "false",
      npm_config_fund: "false",
      npm_config_update_notifier: "false",
    },
  });
  if (result.status !== 0) {
    throw new Error(
      [
        `${command} ${args.join(" ")} failed`,
        result.stdout.trim(),
        result.stderr.trim(),
      ]
        .filter(Boolean)
        .join("\n"),
    );
  }
  return result.stdout.trim();
}

export async function smokeInstall(root) {
  const outputDirectory = resolve(repositoryRoot, root);
  const manifest = JSON.parse(
    await readFile(resolve(outputDirectory, "manifest.json"), "utf8"),
  );
  const platform = platformForRuntime(process.platform, process.arch);
  if (!platform) {
    throw new Error(`Unsupported smoke-test host: ${process.platform}/${process.arch}`);
  }
  const entry = manifest.platforms.find((candidate) => candidate.key === platform.key);
  if (!entry) {
    throw new Error(`Manifest does not contain ${platform.key}`);
  }

  const temporary = await mkdtemp(join(tmpdir(), "turnscope-npm-install-"));
  try {
    const npm = process.platform === "win32" ? "npm.cmd" : "npm";
    const tarballs = join(temporary, "tarballs");
    await mkdir(tarballs);
    const pack = (directory) => {
      const report = JSON.parse(
        run(npm, ["pack", directory, "--pack-destination", tarballs, "--json"], temporary),
      );
      if (!Array.isArray(report) || report.length !== 1 || !report[0].filename) {
        throw new Error(`Unexpected npm pack report for ${directory}`);
      }
      return join(tarballs, report[0].filename);
    };
    const rootTarball = pack(resolve(outputDirectory, manifest.root.directory));
    const platformTarball = pack(resolve(outputDirectory, entry.directory));

    await writeFile(
      join(temporary, "package.json"),
      `${JSON.stringify(
        {
          private: true,
          dependencies: {
            turnscope: `file:${rootTarball}`,
            [entry.name]: `file:${platformTarball}`,
          },
        },
        null,
        2,
      )}\n`,
    );
    run(npm, ["install", "--ignore-scripts"], temporary);

    const executable =
      process.platform === "win32"
        ? join(temporary, "node_modules", ".bin", "turnscope.cmd")
        : join(temporary, "node_modules", ".bin", "turnscope");
    const output = run(executable, ["--version"], temporary);
    const expected = `turnscope ${manifest.version}`;
    if (!output.startsWith(expected)) {
      throw new Error(`Unexpected version output: ${output}; expected ${expected}`);
    }
    return output;
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
}

async function main() {
  const args = parseArguments(process.argv.slice(2), {
    root: ".dist/npm-packages",
  });
  console.log(await smokeInstall(requireString(args, "root")));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`smoke-install: ${error.message}`);
    process.exitCode = 1;
  });
}
