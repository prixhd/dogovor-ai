import { execFileSync } from "node:child_process";

// The template specs copy «zaym» under zaym-e2e-<n> and zaym-hint-<n>. Left
// behind, hundreds of copies made the admin list slow enough to time the
// specs out, so they are removed after each local run. Only those slugs,
// only in the local dev database (Docker); never for a production build run.
export default function globalTeardown() {
  if (process.env.E2E_BASE_URL) return;
  const sql = "DELETE FROM templates WHERE slug ~ '^zaym-(e2e|hint)-[0-9]+$'";
  try {
    execFileSync("docker", ["exec", process.env.E2E_PG_CONTAINER ?? "dogovor-ai-postgres-1", "sh", "-c", `psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -qc "${sql}"`], { stdio: "pipe", timeout: 20_000 });
  } catch {
    // No Docker or another database: nothing to clean here.
  }
}
