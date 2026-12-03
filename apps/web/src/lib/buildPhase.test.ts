import { afterEach, describe, expect, it, vi } from "vitest";
import { isBuildPhase } from "./buildPhase";

afterEach(() => vi.unstubAllEnvs());

describe("isBuildPhase", () => {
  it("is true only while next build prerenders pages", () => {
    vi.stubEnv("NEXT_PHASE", "phase-production-build");
    expect(isBuildPhase()).toBe(true);
    vi.stubEnv("NEXT_PHASE", "phase-production-server");
    expect(isBuildPhase()).toBe(false);
    vi.stubEnv("NEXT_PHASE", "");
    expect(isBuildPhase()).toBe(false);
  });
});
