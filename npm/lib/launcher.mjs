import { constants } from "node:os";
import { dirname, join } from "node:path";
import { createRequire } from "node:module";
import { existsSync } from "node:fs";
import { spawn } from "node:child_process";

import { platformForRuntime, platforms } from "./platforms.mjs";

const require = createRequire(import.meta.url);

export class TurnScopeLaunchError extends Error {
  constructor(message, options) {
    super(message, options);
    this.name = "TurnScopeLaunchError";
  }
}

export function resolveBinary({
  platform = process.platform,
  arch = process.arch,
  resolvePackage = (specifier) => require.resolve(specifier),
  fileExists = existsSync,
} = {}) {
  const target = platformForRuntime(platform, arch);
  if (!target) {
    const supported = platforms
      .map((candidate) => `${candidate.nodePlatform}/${candidate.nodeArch}`)
      .join(", ");
    throw new TurnScopeLaunchError(
      `Unsupported platform ${platform}/${arch}. Supported platforms: ${supported}.`,
    );
  }

  let packageJSON;
  try {
    packageJSON = resolvePackage(`${target.packageName}/package.json`);
  } catch (error) {
    throw new TurnScopeLaunchError(
      [
        `The TurnScope binary package for ${platform}/${arch} is missing.`,
        "Reinstall without --omit=optional:",
        "  npm install --global turnscope",
        `Expected package: ${target.packageName}`,
      ].join("\n"),
      { cause: error },
    );
  }

  const binary = join(dirname(packageJSON), "bin", target.executable);
  if (!fileExists(binary)) {
    throw new TurnScopeLaunchError(
      `Package ${target.packageName} does not contain ${target.executable}. Reinstall turnscope.`,
    );
  }
  return binary;
}

export function runBinary(binary, args, { spawnProcess = spawn } = {}) {
  return new Promise((resolve, reject) => {
    const child = spawnProcess(binary, args, {
      stdio: "inherit",
      windowsHide: false,
    });

    const forwardedSignals =
      process.platform === "win32"
        ? ["SIGINT", "SIGTERM"]
        : ["SIGINT", "SIGTERM", "SIGHUP"];
    const handlers = new Map();

    const cleanup = () => {
      for (const [signal, handler] of handlers) {
        process.off(signal, handler);
      }
    };

    for (const signal of forwardedSignals) {
      const handler = () => {
        if (child.exitCode === null && child.signalCode === null) {
          child.kill(signal);
        }
      };
      handlers.set(signal, handler);
      process.on(signal, handler);
    }

    child.once("error", (error) => {
      cleanup();
      reject(
        new TurnScopeLaunchError(`Failed to start ${binary}: ${error.message}`, {
          cause: error,
        }),
      );
    });

    child.once("exit", (code, signal) => {
      cleanup();
      if (signal) {
        const signalNumber = constants.signals[signal] ?? 1;
        resolve(128 + signalNumber);
        return;
      }
      resolve(code ?? 1);
    });
  });
}
