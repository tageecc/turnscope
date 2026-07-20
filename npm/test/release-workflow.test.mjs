import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const workflowURL = new URL("../../.github/workflows/release.yml", import.meta.url);

test("release publishing uses OIDC without a long-lived npm token", async () => {
  const workflow = await readFile(workflowURL, "utf8");

  assert.match(workflow, /id-token: write/);
  assert.match(workflow, /environment: npm/);
  assert.match(workflow, /npm install --global npm@11\.8\.0/);
  assert.doesNotMatch(workflow, /NODE_AUTH_TOKEN/);
  assert.doesNotMatch(workflow, /secrets\.NPM_TOKEN/);
});
