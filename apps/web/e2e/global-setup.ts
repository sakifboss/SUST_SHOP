import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import path from "node:path";

/**
 * Prepares the running Docker Compose stack:
 *  - loads the demo catalog if the database is empty (seed refuses otherwise — that is fine),
 *  - creates a fresh admin with a random password through the real CLI.
 * Credentials are passed to the tests via environment variables.
 */
export default async function globalSetup() {
  const repoRoot = path.resolve(__dirname, "..", "..", "..");
  const compose = (args: string[], input?: string) =>
    execFileSync("docker", ["compose", ...args], { cwd: repoRoot, input, stdio: ["pipe", "pipe", "pipe"], encoding: "utf8" });

  const health = await fetch(`${process.env.E2E_API_URL ?? "http://localhost:8080"}/api/v1/health`).catch(() => null);
  if (!health?.ok) throw new Error("The API is not running. Start the stack first: make up (or docker compose up -d --build).");

  try {
    compose(["exec", "-T", "api", "/app/admin", "seed"]);
  } catch (e) {
    const msg = String((e as { stderr?: string }).stderr ?? e);
    if (!msg.includes("not empty")) throw e;
  }

  const id = `e2e${Date.now().toString(36)}`;
  const password = randomBytes(18).toString("base64url");
  compose(["exec", "-T", "api", "/app/admin", "create-admin", "--email", `${id}@example.com`, "--username", id, "--name", "E2E Admin"], `${password}\n${password}\n`);
  process.env.E2E_ADMIN_LOGIN = id;
  process.env.E2E_ADMIN_PASSWORD = password;
}
