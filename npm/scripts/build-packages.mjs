#!/usr/bin/env node

import {
  chmod,
  copyFile,
  cp,
  mkdir,
  rm,
  writeFile,
} from "node:fs/promises";
import { dirname, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { artifactName, platforms } from "../lib/platforms.mjs";
import { parseArguments, requireString } from "./arguments.mjs";
import { validateVersion } from "./build-binaries.mjs";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const repositoryRoot = resolve(scriptDirectory, "../..");
const repository = "https://github.com/tageecc/turnscope";

function packageMetadata(version) {
  return {
    version,
    description: "Local latency analysis for Codex sessions",
    license: "MIT",
    author: "tageecc",
    repository: {
      type: "git",
      url: `git+${repository}.git`,
    },
    homepage: `${repository}#readme`,
    bugs: {
      url: `${repository}/issues`,
    },
  };
}

async function writeJSON(path, value) {
  await writeFile(path, `${JSON.stringify(value, null, 2)}\n`);
}

function platformReadme(platform) {
  return `# ${platform.packageName}

Platform-specific binary package for [TurnScope](${repository}).

Install the main package instead:

\`\`\`bash
npm install --global turnscope
\`\`\`
`;
}

export async function buildPackages({ version, artifacts, output }) {
  validateVersion(version);
  const artifactDirectory = resolve(repositoryRoot, artifacts);
  const outputDirectory = resolve(repositoryRoot, output);
  await rm(outputDirectory, { recursive: true, force: true });
  await mkdir(outputDirectory, { recursive: true });

  const common = packageMetadata(version);
  const rootDirectory = resolve(outputDirectory, "turnscope");
  await mkdir(rootDirectory, { recursive: true });
  await cp(resolve(repositoryRoot, "npm/bin"), resolve(rootDirectory, "bin"), {
    recursive: true,
  });
  await cp(resolve(repositoryRoot, "npm/lib"), resolve(rootDirectory, "lib"), {
    recursive: true,
  });
  await chmod(resolve(rootDirectory, "bin/turnscope.js"), 0o755);
  for (const file of ["README.md", "README.zh-CN.md", "LICENSE"]) {
    await copyFile(resolve(repositoryRoot, file), resolve(rootDirectory, file));
  }

  const optionalDependencies = Object.fromEntries(
    platforms.map((platform) => [platform.packageName, version]),
  );
  await writeJSON(resolve(rootDirectory, "package.json"), {
    name: "turnscope",
    ...common,
    type: "module",
    bin: {
      turnscope: "bin/turnscope.js",
    },
    files: ["bin", "lib"],
    engines: {
      node: ">=18",
    },
    keywords: [
      "codex",
      "tui",
      "telemetry",
      "tracing",
      "observability",
      "performance",
    ],
    optionalDependencies,
    publishConfig: {
      access: "public",
    },
  });

  const packages = [];
  for (const platform of platforms) {
    const packageDirectory = resolve(outputDirectory, platform.key);
    const binaryDirectory = resolve(packageDirectory, "bin");
    const source = resolve(artifactDirectory, artifactName(platform));
    const destination = resolve(binaryDirectory, platform.executable);
    await mkdir(binaryDirectory, { recursive: true });
    try {
      await copyFile(source, destination);
    } catch (error) {
      if (error?.code === "ENOENT") {
        throw new Error(`Missing binary artifact: ${source}`, { cause: error });
      }
      throw error;
    }
    if (platform.goos !== "windows") {
      await chmod(destination, 0o755);
    }
    await writeFile(resolve(packageDirectory, "README.md"), platformReadme(platform));
    await copyFile(resolve(repositoryRoot, "LICENSE"), resolve(packageDirectory, "LICENSE"));
    await writeJSON(resolve(packageDirectory, "package.json"), {
      name: platform.packageName,
      ...common,
      description: `TurnScope binary for ${platform.nodePlatform}/${platform.nodeArch}`,
      os: [platform.nodePlatform],
      cpu: [platform.nodeArch],
      files: ["bin"],
      publishConfig: {
        access: "public",
      },
    });
    packages.push({
      key: platform.key,
      name: platform.packageName,
      directory: relative(outputDirectory, packageDirectory),
      binary: relative(packageDirectory, destination),
    });
  }

  const manifest = {
    version,
    root: {
      name: "turnscope",
      directory: relative(outputDirectory, rootDirectory),
    },
    platforms: packages,
  };
  await writeJSON(resolve(outputDirectory, "manifest.json"), manifest);
  return manifest;
}

async function main() {
  const args = parseArguments(process.argv.slice(2), {
    artifacts: ".dist/npm-binaries",
    output: ".dist/npm-packages",
  });
  const manifest = await buildPackages({
    version: requireString(args, "version"),
    artifacts: requireString(args, "artifacts"),
    output: requireString(args, "output"),
  });
  console.log(JSON.stringify(manifest, null, 2));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`build-packages: ${error.message}`);
    process.exitCode = 1;
  });
}
