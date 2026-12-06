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

  // Not sent as an unsaved document: the server would read it against the
  // published template version, not the document's own (review of batch 5).
  it("a deleted document asks to save it again, then works with the new one", async () => {
    const bodies: Record<string, unknown>[] = [];
    routeFetch((url, init) => {
      const body = init.body ? JSON.parse(String(init.body)) : {};
      if (url.includes("/lawyer/requests/open")) return json(404, { error: "not_found", message: "нет" });
      if (url.endsWith("/lawyer/requests/check")) {
        bodies.push(body);
        return body.documentId === "doc-1" ? json(400, { error: "bad_document", message: "Документ не найден" }) : json(200, { missing: [] });
      }
      if (url.endsWith("/lawyer/requests") && init.method === "POST") {
        bodies.push(body);
        return json(201, { request: req });
      }
      if (url.endsWith("/lawyer/requests/req-2")) return json(200, { request: req, messages: [] });
      return json(500, {});
    });
    const props = { open: true, onClose: () => {}, slug: "nda", title: "NDA", data: {}, edits: {}, signedIn: true, loginHref: "/login", onFillField: () => {} };
    const { rerender } = render(<LawyerChat {...props} docId="doc-1" />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Да" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Сохранённый документ удалён в другой вкладке. Сохраните документ ещё раз и отправьте снова.");
    expect(bodies.every((b) => b.documentId === "doc-1")).toBe(true);
    // A second try with the same id does not ask the server again.
    await u.click(screen.getByRole("button", { name: "Да" }));
    expect(bodies).toHaveLength(1);
    // Saved again: a new id, and the window works with it.
    rerender(<LawyerChat {...props} docId="doc-2" />);
    await u.click(screen.getByRole("button", { name: "Да" }));
    await u.click(await screen.findByRole("button", { name: "Отправить юристу" }));
    expect(await screen.findByText(/^Отправлено\./)).toBeInTheDocument();
    expect(bodies.at(-1)?.documentId).toBe("doc-2");
  });
});
