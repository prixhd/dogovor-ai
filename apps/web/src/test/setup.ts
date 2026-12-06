// Shared setup for component tests. Logic tests run in node, where there is
// no window: everything below applies only to the jsdom environment.
import { afterEach, vi } from "vitest";
// DOM matchers (toBeInTheDocument, toHaveAttribute…) and their types.
import "@testing-library/jest-dom/vitest";

if (typeof window !== "undefined") {
  const { cleanup } = await import("@testing-library/react");
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  // jsdom has no layout: the observers the Glider uses only need to exist.
  class NoopObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
    takeRecords() {
      return [];
    }
  }
  window.ResizeObserver ??= NoopObserver as unknown as typeof ResizeObserver;
  Element.prototype.scrollIntoView ??= function () {};
  window.matchMedia ??= ((q: string) => ({ matches: false, media: q, onchange: null, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, dispatchEvent: () => false })) as typeof window.matchMedia;

  // <dialog>: older jsdom lacks showModal/close. Mirror the browser: close()
  // fires "close", which the Modal turns into onClose.
  const proto = HTMLDialogElement.prototype;
  if (!proto.showModal) {
    proto.showModal = function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    };
  }
  if (!proto.close) {
    proto.close = function (this: HTMLDialogElement) {
      if (!this.hasAttribute("open")) return;
      this.removeAttribute("open");
      this.dispatchEvent(new Event("close"));
    };
  }
}
