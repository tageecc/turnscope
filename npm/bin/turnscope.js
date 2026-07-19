#!/usr/bin/env node

import { resolveBinary, runBinary } from "../lib/launcher.mjs";

try {
  const binary = resolveBinary();
  process.exitCode = await runBinary(binary, process.argv.slice(2));
} catch (error) {
  const message = error instanceof Error ? error.message : String(error);
  console.error(`turnscope: ${message}`);
  process.exitCode = 1;
}
