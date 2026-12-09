// @vitest-environment jsdom
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { json, mockFetch } from "@/test/fetch";
import { nav, navigationMock } from "@/test/next";
import { ResumeDraft } from "./ResumeDraft";

vi.mock("next/navigation", () => navigationMock);

const row = (o: Record<string, unknown>) => ({
  id: "x", title: "Док", templateSlug: "nda", templateTitle: "NDA", category: "c",
  createdAt: "2026-12-01T10:00:00Z", updatedAt: "2026-12-01T10:00:00Z", draft: true, ...o,
});

beforeEach(() => nav.reset());

describe("ResumeDraft", () => {
  it("offers the newest draft of this template and continues it", async () => {
    mockFetch(json(200, { documents: [
      row({ id: "other", templateSlug: "lease", title: "Аренда" }),
      row({ id: "final", title: "Готовый", draft: false }),
      row({ id: "new", title: "ООО «Новый»", updatedAt: "2026-12-05T10:00:00Z" }),
      row({ id: "old", title: "Старый", updatedAt: "2026-12-02T10:00:00Z" }),
    ] }));
    render(<ResumeDraft slug="nda" active savedId={null} />);
    const banner = await screen.findByRole("status");
    expect(banner.textContent).toContain("ООО «Новый»");
    expect(banner.textContent).toContain("2026");
    await userEvent.click(screen.getByRole("button", { name: "Продолжить" }));
    expect(nav.push).toHaveBeenCalledWith("/c/nda?doc=new");
  });

  it("ignores non-draft documents and other templates", async () => {
    const f = mockFetch(json(200, { documents: [row({ id: "a", draft: false }), row({ id: "b", templateSlug: "lease" })] }));
    render(<ResumeDraft slug="nda" active savedId={null} />);
    await waitFor(() => expect(f).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("«Начать заново» hides the banner", async () => {
    mockFetch(json(200, { documents: [row({ id: "a" })] }));
    render(<ResumeDraft slug="nda" active savedId={null} />);
    await screen.findByRole("status");
    await userEvent.click(screen.getByRole("button", { name: "Начать заново" }));
    expect(screen.queryByRole("status")).toBeNull();
    expect(nav.push).not.toHaveBeenCalled();
  });

  it("hides the banner once the form gets its own document", async () => {
    mockFetch(json(200, { documents: [row({ id: "a" })] }));
    const { rerender } = render(<ResumeDraft slug="nda" active savedId={null} />);
    await screen.findByRole("status");
    rerender(<ResumeDraft slug="nda" active savedId="mine" />);
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("does not show or fetch when the form already has a document", async () => {
    const f = mockFetch(json(200, { documents: [row({ id: "a" })] }));
    render(<ResumeDraft slug="nda" active savedId="mine" />);
    await new Promise((r) => setTimeout(r, 20));
    expect(f).not.toHaveBeenCalled();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("does not fetch or show for a guest", async () => {
    const f = mockFetch(json(200, { documents: [row({ id: "a" })] }));
    render(<ResumeDraft slug="nda" active={false} savedId={null} />);
    await new Promise((r) => setTimeout(r, 20));
    expect(f).not.toHaveBeenCalled();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("shows nothing when the request fails", async () => {
    const f = mockFetch(json(500, { error: "boom" }));
    render(<ResumeDraft slug="nda" active savedId={null} />);
    await waitFor(() => expect(f).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByRole("status")).toBeNull();
  });
});
