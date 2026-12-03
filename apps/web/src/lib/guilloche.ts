// A faint guilloché rosette, the interlaced line pattern of official papers
// (certificates, stamped forms, seals). Rings of phase-shifted waves around a
// circle. Served once as /guilloche.svg and painted through a CSS mask: inline,
// each copy put ~170 KB into the page's HTML and again into its RSC payload.

const SIZE = 480;
const C = SIZE / 2;

/** One closed wave around a circle: r(θ) = R + a·sin(kθ + phase). */
function ring(R: number, a: number, k: number, phase: number): string {
  const pts: string[] = [];
  for (let s = 0; s < 180; s++) {
    const t = (s / 180) * Math.PI * 2;
    const r = R + a * Math.sin(k * t + phase);
    pts.push(`${(C + r * Math.cos(t)).toFixed(1)} ${(C + r * Math.sin(t)).toFixed(1)}`);
  }
  return `M${pts.join(" ")}Z`;
}

const bands: [R: number, a: number, k: number, lines: number][] = [
  [196, 22, 18, 14], // outer band
  [140, 26, 12, 12], // middle band
  [82, 18, 8, 10], // inner band
];

/** The rosette as a standalone SVG document (black lines: the mask only reads alpha;
 * 180 points a ring are smooth at this size and keep the file ~75 KB). */
export function guillocheSvg(): string {
  const paths = bands.flatMap(([R, a, k, n]) => Array.from({ length: n }, (_, i) => `<path d="${ring(R, a, k, (i / n) * Math.PI)}"/>`));
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${SIZE} ${SIZE}" fill="none" stroke="#000" stroke-width="1">${paths.join("")}<circle cx="${C}" cy="${C}" r="226"/><circle cx="${C}" cy="${C}" r="230"/></svg>`;
}
