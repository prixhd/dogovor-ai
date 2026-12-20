// Load scenario for договор.ai (P6). Half of the virtual users are guests
// (home, catalog, template, previews, AI question), half are signed-in
// accounts from .users.json (the same plus save, open, DOCX download, list).
// A small separate scenario asks for PDFs to check the conversion queue.
// Thresholds are the targets of the plan: a run that misses one fails.
import http from "k6/http";
import { check, group, sleep } from "k6";
import { Counter, Trend } from "k6/metrics";

const SITE = "https://localhost";
const SLUG = __ENV.SLUG || "okazanie-uslug";
const VUS = Number(__ENV.VUS || 200);
const HOLD = __ENV.HOLD || "3m";
const PDF_VUS = __ENV.PDF_VUS === undefined || __ENV.PDF_VUS === "" ? 5 : Number(__ENV.PDF_VUS);
const RAMP = __ENV.RAMP || "1m";
const users = JSON.parse(open("./.users.json"));
const queue = new Trend("pdf_queue", true);
const conversion = new Trend("pdf_conversion", true);
const pdfBusy = new Counter("pdf_busy");

export const options = {
  // Caddy's certificate is for "localhost": keep the name, point it at the container.
  hosts: { localhost: __ENV.CADDY_IP },
  insecureSkipTLSVerify: true, // local CA of make prod-local
  scenarios: {
    visitors: {
      executor: "ramping-vus",
      stages: [
        { duration: RAMP, target: VUS },
        { duration: HOLD, target: VUS },
        { duration: __ENV.DOWN || "30s", target: 0 },
      ],
      gracefulRampDown: "30s",
    },
    ...(PDF_VUS > 0 && {
      pdf: { executor: "constant-vus", exec: "pdfUser", vus: PDF_VUS, duration: HOLD, startTime: RAMP },
    }),
  },
  thresholds: {
    "http_req_duration{kind:page}": ["p(95)<500"],
    "http_req_duration{kind:api}": ["p(95)<500"],
    "http_req_duration{kind:docx}": ["p(95)<3000"],
    "http_req_failed{scenario:visitors}": ["rate<0.001"],
    "checks{scenario:visitors}": ["rate>0.999"],
    // Shown in the summary, not targets: AI (stub, streamed) and PDF (queued).
    "http_req_duration{kind:ai}": ["max>=0"],
    "http_req_duration{kind:pdf}": ["max>=0"],
    "http_req_duration{name:home}": ["max>=0"],
    "http_req_duration{name:catalog}": ["max>=0"],
    "http_req_duration{name:template page}": ["max>=0"],
    "http_req_duration{name:preview}": ["max>=0"],
    "http_req_duration{name:save}": ["max>=0"],
    ...(PDF_VUS > 0 && {
      pdf_busy: ["count==0"],
      "checks{scenario:pdf}": ["rate==1"],
      "http_req_failed{scenario:pdf}": ["rate==0"],
    }),
  },
  summaryTrendStats: ["avg", "med", "p(90)", "p(95)", "p(99)", "max"],
};

// Sample values by field type: the render does not need them to be valid.
const SAMPLE = {
  text: "Тестовое значение",
  textarea: "Оказание консультационных услуг по вопросам бухгалтерского учёта.",
  date: "2026-11-30",
  money: "150000",
  number: "10",
  inn: "7707083893",
  bik: "044525225",
  account: "40702810900000000001",
  toggle: true,
};

export function setup() {
  const res = http.get(`${SITE}/api/templates/${SLUG}`);
  if (res.status !== 200) throw new Error(`template ${SLUG}: HTTP ${res.status}`);
  const fields = res.json("template.steps").flatMap((s) => s.fields);
  return { fields };
}

// Data filled up to the given share of fields (the user fills step by step).
function fill(fields, share) {
  const data = {};
  fields.slice(0, Math.ceil(fields.length * share)).forEach((f) => {
    data[f.id] = f.type === "select" ? (f.options?.[0]?.value ?? "") : (SAMPLE[f.type] ?? SAMPLE.text);
  });
  return data;
}

// Each virtual user has its own account (run.sh creates VUS + PDF_VUS).
function session() {
  if (users.length < __VU) throw new Error(`need ${__VU} accounts, have ${users.length}`);
  const u = users[__VU - 1];
  const jar = http.cookieJar();
  for (const [name, value] of Object.entries(u.cookies)) jar.set(SITE, name, value);
  return u.cookies["__Host-csrf_token"] || u.cookies.csrf_token;
}

const page = (path, name) =>
  check(http.get(`${SITE}${path}`, { tags: { kind: "page", name } }), { [`${name} 200`]: (r) => r.status === 200 });

function post(path, body, name, kind, csrf, ok = 200) {
  const headers = { "Content-Type": "application/json", Origin: SITE };
  if (csrf) headers["X-CSRF-Token"] = csrf;
  const r = http.post(`${SITE}/api${path}`, JSON.stringify(body), { headers, tags: { kind, name } });
  check(r, { [`${name} ${ok}`]: (x) => x.status === ok });
  return r;
}

const think = () => sleep(1 + Math.random() * 2);

export default function (data) {
  const signedIn = __VU % 2 === 0;
  const csrf = signedIn ? session() : null;

  group("browse", () => {
    page("/", "home");
    think();
    page("/catalog", "catalog");
    think();
    page(`/c/${SLUG}`, "template page");
    think();
  });

  group("fill", () => {
    for (const share of [0.3, 0.7, 1]) {
      post(`/templates/${SLUG}/preview`, { data: fill(data.fields, share) }, "preview", "api", csrf);
      think();
    }
  });

  if (signedIn) {
    group("save and download", () => {
      const r = post("/documents", { templateSlug: SLUG, data: fill(data.fields, 1) }, "save", "api", csrf, 201);
      const id = r.status === 201 ? r.json("document.id") : null;
      if (!id) return;
      think();
      const opened = http.get(`${SITE}/api/documents/${id}`, { tags: { kind: "api", name: "open" } });
      check(opened, { "open 200": (x) => x.status === 200 });
      const docx = http.get(`${SITE}/api/documents/${id}/export?format=docx`, { tags: { kind: "docx", name: "docx" } });
      check(docx, { "docx 200": (x) => x.status === 200 && x.body.length > 1000 });
      think();
      const list = http.get(`${SITE}/api/documents`, { tags: { kind: "api", name: "list" } });
      check(list, { "list 200": (x) => x.status === 200 });
    });
  }

  group("ask AI", () => {
    const detail = __VU % 5 === 0 ? " Оплата по договору составляет 150000 рублей, срок исполнения 30 дней.".repeat(25) : "";
    const messages = [{ role: "user", content: "Как правильно расторгнуть договор оказания услуг?" + detail }];
    const preview = post("/ai/chat", { messages, privacyPreview: true }, "ai prepare", "api", csrf);
    if (preview.status !== 200) return;
    const parts = preview.json("parts");
    const result = post("/ai/chat", { messages, privacyReview: { confirmed: true, parts } }, "ai chat", "ai", csrf);
    check(result, { "stream complete": r => r.status === 200 && !!r.body && r.body.includes('"type":"done"') });
    think();
  });
}

// Signed-in user who keeps asking for PDFs: checks the conversion queue
// (answers are either a PDF or a quick 503 "busy", never a crash).
export function pdfUser(data) {
  const csrf = session();
  const r = post("/documents", { templateSlug: SLUG, data: fill(data.fields, 1) }, "pdf save", "api", csrf, 201);
  if (r.status !== 201) return;
  const pdf = http.get(`${SITE}/api/documents/${r.json("document.id")}/export?format=pdf`, {
    tags: { kind: "pdf", name: "pdf" },
    responseCallback: http.expectedStatuses(200, 503),
  });
  pdfBusy.add(pdf.status === 503 ? 1 : 0);
  const timing = /queue;dur=([0-9.]+), convert;dur=([0-9.]+)/.exec(pdf.headers["Server-Timing"] || "");
  if (timing && pdf.status === 200) {
    queue.add(Number(timing[1]));
    conversion.add(Number(timing[2]));
  }
  check(pdf, { "valid PDF with timings": x => x.status === 200 && x.body.startsWith("%PDF-") && !!timing });
  sleep(2);
}
