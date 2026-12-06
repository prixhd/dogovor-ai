// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { json, routeFetch } from "@/test/fetch";
import { LawyerChat } from "./LawyerChat";

vi.mock("next/link", () => ({ default: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a> }));

const req = { id: "req-2", templateSlug: "nda", templateVersion: 1, title: "NDA", complete: true, status: "new", topic: "lawyer", category: "document_chat", unread: 0, createdAt: "2026-12-06T10:00:00Z", updatedAt: "2026-12-06T10:00:00Z" };

function chat(docId: string | null) {
  render(<LawyerChat open onClose={() => {}} slug="nda" title="NDA" data={{}} edits={{}} docId={docId} signedIn loginHref="/login" onFillField={() => {}} />);
}

// Review 05.12: the window hung when the request or the saved document was
// deleted in another tab; only a reload helped.
describe("LawyerChat: deleted in another tab", () => {
  it("a deleted request takes the window back to the start", async () => {
    routeFetch((url) => {
      if (url.includes("/lawyer/requests/open")) return json(200, { id: "req-1" });
      if (url.endsWith("/lawyer/requests/req-1")) return json(404, { error: "not_found", code: "not_found", message: "Обращение не найдено" });
      return json(500, {});
    });
    chat("doc-1");
    expect(await screen.findByText("Обращение удалено. Можно задать новый вопрос.")).toBeInTheDocument();
    expect(screen.queryByTestId("lawyer-thread")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Да" })).toBeInTheDocument();
  });

  it("a deleted document is sent as an unsaved one", async () => {
    const bodies: Record<string, unknown>[] = [];
    routeFetch((url, init) => {
      const body = init.body ? JSON.parse(String(init.body)) : {};
      if (url.includes("/lawyer/requests/open")) return json(404, { error: "not_found", code: "not_found", message: "нет" });
      if (url.endsWith("/lawyer/requests/check")) {
        bodies.push(body);
        return body.documentId ? json(400, { error: "bad_document", code: "bad_document", message: "Документ не найден" }) : json(200, { missing: [] });
      }
      if (url.endsWith("/lawyer/requests") && init.method === "POST") {
        bodies.push(body);
        return body.documentId ? json(400, { error: "bad_document", code: "bad_document", message: "Документ не найден" }) : json(201, { request: req });
      }
      if (url.endsWith("/lawyer/requests/req-2")) return json(200, { request: req, messages: [] });
      return json(500, {});
    });
    chat("doc-1");
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Да" }));
    await u.click(await screen.findByRole("button", { name: "Отправить юристу" }));
    expect(await screen.findByText(/^Отправлено\./)).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(bodies.at(-1)?.documentId).toBeUndefined();
  });
});
