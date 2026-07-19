export const platforms = Object.freeze([
  Object.freeze({
    key: "darwin-arm64",
    packageName: "@tageecc/turnscope-darwin-arm64",
    nodePlatform: "darwin",
    nodeArch: "arm64",
    goos: "darwin",
    goarch: "arm64",
    executable: "turnscope",
  }),
  Object.freeze({
    key: "darwin-x64",
    packageName: "@tageecc/turnscope-darwin-x64",
    nodePlatform: "darwin",
    nodeArch: "x64",
    goos: "darwin",
    goarch: "amd64",
    executable: "turnscope",
  }),
  Object.freeze({
    key: "linux-arm64",
    packageName: "@tageecc/turnscope-linux-arm64",
    nodePlatform: "linux",
    nodeArch: "arm64",
    goos: "linux",
    goarch: "arm64",
    executable: "turnscope",
  }),
  Object.freeze({
    key: "linux-x64",
    packageName: "@tageecc/turnscope-linux-x64",
    nodePlatform: "linux",
    nodeArch: "x64",
    goos: "linux",
    goarch: "amd64",
    executable: "turnscope",
  }),
  Object.freeze({
    key: "win32-arm64",
    packageName: "@tageecc/turnscope-win32-arm64",
    nodePlatform: "win32",
    nodeArch: "arm64",
    goos: "windows",
    goarch: "arm64",
    executable: "turnscope.exe",
  }),
  Object.freeze({
    key: "win32-x64",
    packageName: "@tageecc/turnscope-win32-x64",
    nodePlatform: "win32",
    nodeArch: "x64",
    goos: "windows",
    goarch: "amd64",
    executable: "turnscope.exe",
  }),
]);

export function platformForRuntime(platform, arch) {
  return platforms.find(
    (candidate) =>
      candidate.nodePlatform === platform && candidate.nodeArch === arch,
  );
}

export function artifactName(platform) {
  return `turnscope-${platform.key}${platform.goos === "windows" ? ".exe" : ""}`;
}
