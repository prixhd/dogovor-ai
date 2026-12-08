// @vitest-environment jsdom
import { Profiler } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { json, routeFetch } from "@/test/fetch";
import { LawyerThread } from "./LawyerThread";

const req = { id: "req-1", templateSlug: "nda", templateVersion: 1, title: "NDA", complete: true, status: "new", topic: "lawyer", category: "other", unread: 0, createdAt: "2026-12-08T10:00:00Z", updatedAt: "2026-12-08T10:00:00Z" };
const msgs = [{ id: 1, author: "user", text: "Вопрос", createdAt: "2026-12-08T10:00:00Z" }];

afterEach(() => vi.useRealTimers());

// Review 08.12: a poll that brings nothing new does not re-render the thread.
describe("LawyerThread: polling", () => {
  it("skips the render when the thread did not change", async () => {
    const f = routeFetch(() => json(200, { request: req, messages: msgs }));
    let commits = 0;
    render(
      <Profiler id="t" onRender={() => commits++}>
        <LawyerThread requestId="req-1" pollMs={30} />
      </Profiler>,
    );
    expect(await screen.findByText("Вопрос")).toBeInTheDocument();
    await waitFor(() => expect(f.mock.calls.length).toBeGreaterThanOrEqual(2));
    const after = commits;
    const calls = f.mock.calls.length;
    await waitFor(() => expect(f.mock.calls.length).toBeGreaterThanOrEqual(calls + 3));
    await new Promise((r) => setTimeout(r, 10)); // let the last answer land
    expect(commits).toBe(after);
  });
});
