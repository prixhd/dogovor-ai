// Smooth reveal of a streamed AI answer: the model sends text in bursts, the
// screen types it out evenly. The pace grows with the backlog, so the shown
// text never trails the received one by more than about a second.

const BASE = 70; // characters per second for a short backlog
const CATCH_UP = 0.4; // time constant: a backlog shrinks about e times per this many seconds

/** How many characters to show after a frame of dt milliseconds. */
export function nextShown(shown: number, total: number, dtMs: number): number {
  if (shown >= total) return total;
  const backlog = total - shown;
  const rate = Math.max(BASE, backlog / CATCH_UP);
  const step = Math.max(1, Math.ceil((rate * Math.min(dtMs, 100)) / 1000));
  return Math.min(total, shown + step);
}
