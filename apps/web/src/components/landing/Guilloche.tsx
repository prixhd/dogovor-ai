// A faint guilloché rosette, the interlaced line pattern of official papers
// (certificates, stamped forms, seals). Rings of phase-shifted waves around a
// circle; computed here, so no image is shipped.

const SIZE = 480;
const C = SIZE / 2;

/** One closed wave around a circle: r(θ) = R + a·sin(kθ + phase). */
function ring(R: number, a: number, k: number, phase: number): string {
  const pts: string[] = [];
  for (let s = 0; s <= 360; s++) {
    const t = (s / 360) * Math.PI * 2;
    const r = R + a * Math.sin(k * t + phase);
    pts.push(`${(C + r * Math.cos(t)).toFixed(1)} ${(C + r * Math.sin(t)).toFixed(1)}`);
  }
  return `M${pts.join(" L")}Z`;
}

const bands: [R: number, a: number, k: number, lines: number][] = [
  [196, 22, 18, 14], // outer band
  [140, 26, 12, 12], // middle band
  [82, 18, 8, 10], // inner band
];

const paths = bands.flatMap(([R, a, k, n]) => Array.from({ length: n }, (_, i) => ring(R, a, k, (i / n) * ((Math.PI * 2) / 2))));

export function Guilloche({ className }: { className?: string }) {
  return (
    <svg viewBox={`0 0 ${SIZE} ${SIZE}`} className={className} aria-hidden focusable="false" fill="none" stroke="currentColor" strokeWidth={0.8}>
      {paths.map((d, i) => <path key={i} d={d} vectorEffect="non-scaling-stroke" />)}
      <circle cx={C} cy={C} r={226} />
      <circle cx={C} cy={C} r={230} />
    </svg>
  );
}
