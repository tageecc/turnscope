import { constants } from "node:os";
import { dirname, join, resolve } from "node:path";
import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

import { platformForRuntime, platforms } from "./platforms.mjs";

const packageRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");

export class TurnScopeLaunchError extends Error {
  constructor(message, options) {
    super(message, options);
    this.name = "TurnScopeLaunchError";
  }
}

export function resolveBinary({
  platform = process.platform,
  arch = process.arch,
  root = packageRoot,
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

  const binary = join(root, "vendor", target.key, target.executable);
  if (!fileExists(binary)) {
    throw new TurnScopeLaunchError(
      `The turnscope package does not contain the bundled binary for ${platform}/${arch}. Reinstall turnscope.`,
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
