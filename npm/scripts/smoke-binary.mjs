#!/usr/bin/env node

import { spawnSync } from "node:child_process";
import { resolve } from "node:path";

import { parseArguments, requireString } from "./arguments.mjs";

const args = parseArguments(process.argv.slice(2));
const binary = resolve(requireString(args, "binary"));
const version = requireString(args, "version");
const result = spawnSync(binary, ["--version"], { encoding: "utf8" });
if (result.status !== 0) {
  console.error(result.stderr.trim());
  process.exitCode = result.status ?? 1;
} else {
  const output = result.stdout.trim();
  if (!output.startsWith(`turnscope ${version}`)) {
    console.error(`unexpected version output: ${output}`);
    process.exitCode = 1;
  } else {
    console.log(output);
  }
}
