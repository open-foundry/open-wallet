import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  ArrowDownLeft,
  ArrowUpRight,
  ArrowRight,
  ArrowLeftRight,
  ChartPie,
  ChevronDown,
  ChevronRight,
  CirclePlus,
  CloudUpload,
  KeyRound,
  Landmark,
  LayoutDashboard,
  LogOut,
  Monitor,
  Moon,
  Newspaper,
  Pause,
  Play,
  Plus,
  Settings2,
  Sun,
  Target,
  Wallet,
  WalletCards,
  X,
} from "lucide-react";
import {
  api,
  ApiError,
  day,
  money,
  passkeysSupported,
  shortDate,
  signInWithPasskey,
} from "./api";
import type { Member, Point, Report, Transaction, User } from "./api";
import { Editor, Imports, Settings } from "./tools";
import "@fontsource-variable/onest";
import "./style.css";

const pages = [
  ["Overview", LayoutDashboard],
  ["Accounts", WalletCards],
  ["Transactions", ArrowLeftRight],
  ["Budgets", ChartPie],
  ["Goals", Target],
  ["Imports", CloudUpload],
  ["Settings", Settings2],
] as const;
type Page = (typeof pages)[number][0];
const trend = (value: string | undefined) =>
  Number(value) < 0 ? "down" : "up";
function signed(value: string) {
  return (Number(value) < 0 ? "−" : "+") + money(Math.abs(Number(value)));
}
const brand = (
  <div className="brand">
    <span>
      <Wallet size={23} />
    </span>
    Open Wallet
  </div>
);
const choices = [
  ["system", Monitor],
  ["light", Sun],
  ["dark", Moon],
] as const;
function readTheme() {
  const stored = localStorage.getItem("wallet-theme");
  return choices.find(([value]) => value === stored)?.[0] ?? "system";
}
document.documentElement.dataset.theme = readTheme();

function ThemePicker() {
  const [theme, setTheme] = useState(readTheme);
  return (
    <div className="themes" role="group" aria-label="Color theme">
      {choices.map(([value, Icon]) => (
        <button
          key={value}
          type="button"
          aria-pressed={theme === value}
          title={`Use ${value} theme`}
          aria-label={`Use ${value} theme`}
          onClick={() => {
            document.documentElement.dataset.theme = value;
            setTheme(value);
            localStorage.setItem("wallet-theme", value);
          }}
        >
          <Icon size={16} />
        </button>
      ))}
    </div>
  );
}
function Chart({ points }: { points: Point[] }) {
  const values = points.map((p) => Number(p.worth));
  const min = Math.min(...values),
    max = Math.max(...values);
  const coords = values.map(
    (v, i) =>
      [
        i * 100,
        max === min ? 52 : 92 - (82 * (v - min)) / (max - min),
      ] as const,
  );
  let line = "";
  for (const [i, [x, y]] of coords.entries()) {
    const prev = coords[i - 1];
    line += prev
      ? ` C${x - 48},${prev[1]} ${x - 52},${y} ${x},${y}`
      : `M${x},${y}`;
  }
  return (
    <figure>
      <svg
        viewBox="-5 -5 510 118"
        preserveAspectRatio="none"
        role="img"
        aria-label={points
          .map(
            (p) =>
              `${p.date}: ${money(p.worth)}${p.incomplete ? " incomplete" : p.stale ? " stale" : ""}`,
          )
          .join(", ")}
      >
        <defs>
          <linearGradient id="fade" x2="0" y2="1">
            <stop style={{ stopColor: "var(--chart)" }} stopOpacity=".35" />
            <stop
              offset="1"
              style={{ stopColor: "var(--chart)" }}
              stopOpacity="0"
            />
          </linearGradient>
        </defs>
        {[10, 52, 94].map((y) => (
          <path
            key={y}
            d={`M0 ${y}H500`}
            stroke="var(--edge)"
            strokeDasharray="4 5"
          />
        ))}
        <path d={line + " L500 110 H0Z"} fill="url(#fade)" />
        <path
          d={line}
          stroke="var(--chart)"
          strokeWidth="2.5"
          fill="none"
          vectorEffect="non-scaling-stroke"
        />
        {coords.map(([x, y], i) => (
          <circle
            key={x}
            cx={x}
            cy={y}
            r={i === 5 ? 4 : 2.8}
            stroke="var(--solid)"
            strokeWidth="1.5"
            fill={points[i]?.stale ? "var(--stale)" : "var(--chart)"}
          >
            <title>{money(values[i]!)}</title>
          </circle>
        ))}
      </svg>
      <figcaption className="between">
        {points.map((p) => (
          <span key={p.date} title={money(p.worth)}>
            {shortDate(p.date).split(" ")[1]}
            {p.incomplete ? "*" : p.stale ? "†" : ""}
          </span>
        ))}
      </figcaption>
    </figure>
  );
}
const exampleSeries = [
  [24000, 31200, 28500, 35800, 37000, 42850],
  [24000, 26800, 35400, 32200, 41900, 46500],
  [24000, 30200, 31600, 38100, 34800, 40200],
];
function InvestmentPreview() {
  const [paused, setPaused] = useState(false);
  const [motion, setMotion] = useState(
    () => !matchMedia("(prefers-reduced-motion: reduce)").matches,
  );
  const [phase, setPhase] = useState(0);
  useEffect(() => {
    const media = matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setMotion(!media.matches);
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  useEffect(() => {
    if (paused || !motion) return;
    let last = performance.now();
    let frame: number;
    function tick(now: number) {
      if (now - last >= 32) {
        const delta = Math.min(now - last, 100);
        setPhase((p) => (p + delta / 4500) % exampleSeries.length);
        last = now;
      }
      frame = requestAnimationFrame(tick);
    }
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [paused, motion]);
  const index = Math.floor(phase);
  const next = exampleSeries[(index + 1) % exampleSeries.length]!;
  const blend = (1 - Math.cos((phase - index) * Math.PI)) / 2;
  const points = exampleSeries[index]!.map((start, i) => ({
    date: `2026-0${i + 1}-01`,
    worth: String(start + (next[i]! - start) * blend),
  }));
  return (
    <article className="example">
      <div className="between">
        <b>Investments</b>
        <small>Example · EUR</small>
        {motion && (
          <button
            type="button"
            className="link"
            onClick={() => setPaused(!paused)}
            aria-label={paused ? "Play example" : "Pause example"}
          >
            {paused ? <Play size={15} /> : <Pause size={15} />}
          </button>
        )}
      </div>
      <div aria-hidden="true">
        <h2>{money(points.at(-1)!.worth)}</h2>
        <Chart points={points} />
      </div>
    </article>
  );
}
function App() {
  const [user, setUser] = useState<User>();
  const [ready, setReady] = useState(false);
  const [register, setRegister] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [space, select] = useState("");
  const [date, setDate] = useState("");
  const [page, setPage] = useState<Page>("Overview");
  const [pageFilter, setPageFilter] = useState("");
  const [report, setReport] = useState<Report>();
  const [members, setMembers] = useState<Member[]>([]);
  const [entries, setEntries] = useState<Transaction[]>([]);
  const [offset, setOffset] = useState(0);
  const [revision, refresh] = useState(0);
  const [edit, setEdit] = useState("");
  const current = user?.spaces.find((s) => s.id === space);
  const writable = current && current.role !== "viewer";
  const owner = current?.role === "owner";
  const today = day(current?.zone ?? "Europe/Berlin");
  const suffix = `?space=${space}`;
  function fail(err: unknown) {
    if (err instanceof ApiError && err.status === 401) {
      setUser(undefined);
      setReport(undefined);
      setEdit("");
    }
    setError(err instanceof Error ? err.message : "Request failed");
  }
  async function identify() {
    const me = await api<User>("me");
    setUser(me);
    if (space !== "personal" && !me.spaces.some((s) => s.id === space))
      select(me.spaces[0]!.id);
  }
  useEffect(() => {
    identify()
      .catch((err) => {
        if (!(err instanceof ApiError && err.status === 401)) fail(err);
      })
      .finally(() => setReady(true));
  }, []);
  useEffect(() => {
    if (!user || !space) return;
    let active = true;
    const personal = space === "personal";
    Promise.all([
      api<Report>(`report${suffix}&date=${date}`),
      personal
        ? { transactions: [] }
        : api<{ transactions: Transaction[] }>(
            `transactions${suffix}&offset=${offset}`,
          ),
      personal ? [] : api<Member[]>("members" + suffix),
    ])
      .then(([data, tx, list]) => {
        if (active) {
          setReport(data);
          setMembers(list);
          setEntries(tx.transactions);
        }
      })
      .catch((e) => {
        if (active) fail(e);
      });
    return () => {
      active = false;
    };
  }, [space, user, date, offset, revision]);
  async function run(fn: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }
  function navigate(p: Page, filter = "") {
    setPageFilter(filter);
    setPage(p);
    setError("");
    setOffset(0);
    window.scrollTo(0, 0);
  }
  function changeSpace(id: string) {
    select(id);
    setDate("");
    setReport(undefined);
    navigate("Overview");
  }
  function open(name: string) {
    setError("");
    setEdit(name);
  }
  async function save(path: string, body: unknown) {
    await api(path + suffix, body);
    refresh((n) => n + 1);
    setEdit("");
  }
  if (!ready) return <main>Opening wallet…</main>;
  if (!user)
    return (
      <main className="welcome">
        <section>
          <div className="intro">
            <div className="between">
              {brand}
              <ThemePicker />
            </div>
            <h1>
              See what you own.
              <br />
              Know what you save.
            </h1>
            <p>Your finances, on your own server.</p>
            <InvestmentPreview />
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const payload = Object.fromEntries(new FormData(e.currentTarget));
              void run(async () => {
                await api(register ? "register" : "login", payload);
                changeSpace("");
                await identify();
              });
            }}
          >
            <h2>{register ? "Create your wallet" : "Welcome back"}</h2>
            <p>
              {register
                ? "Use your invitation or bootstrap code."
                : "Sign in to Open Wallet."}
            </p>
            <label>
              Username
              <input required name="username" autoComplete="username" />
            </label>
            <label>
              Password
              <input
                required
                type="password"
                name="password"
                autoComplete={register ? "new-password" : "current-password"}
                minLength={12}
                placeholder="At least 12 characters"
              />
            </label>
            {register && (
              <label>
                Invitation code
                <input required name="code" />
              </label>
            )}
            {error && <p role="alert">{error}</p>}
            <button disabled={busy}>
              {register ? "Create account" : "Sign in"} <ArrowRight size={17} />
            </button>
            {!register && passkeysSupported() && (
              <button
                type="button"
                className="secondary"
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    await signInWithPasskey();
                    changeSpace("");
                    await identify();
                  })
                }
              >
                <KeyRound size={17} /> Sign in with a passkey
              </button>
            )}
            <button
              type="button"
              className="link"
              onClick={() => {
                setRegister(!register);
                setError("");
              }}
            >
              {register
                ? "Already registered? Sign in"
                : "First time? Use an invitation"}
            </button>
          </form>
        </section>
      </main>
    );
  const add = (label: string) =>
    writable ? (
      <button className="secondary" onClick={() => open(label)}>
        <Plus size={16} />
        {label}
      </button>
    ) : null;
  const heading = (p: Page) => (
    <button className="title" onClick={() => navigate(p)}>
      {p}
      <ChevronRight size={16} />
    </button>
  );
  const overview = page === "Overview";
  const accountList = report && (
    <article>
      <header>
        {heading("Accounts")}
        <div className="actions">
          {writable && (
            <button className="secondary" onClick={() => navigate("Settings")}>
              <Landmark size={16} /> Connect bank or broker
            </button>
          )}
          {owner && add("Account")}
        </div>
      </header>
      {!report.accounts.length && (
        <p>No accounts on this date. Add one with its opening balance.</p>
      )}
      {report.accounts.map((a) => (
        <div key={a.id} className={`item ${trend(a.gain ?? a.value)}`}>
          <div className="row">
            <span className="icon">
              <Landmark size={18} />
            </span>
            <div>
              <b>{a.name}</b>
              <small>
                {a.kind} · {money(a.balance, a.currency)}
                {a.share !== "100" && ` · ${a.share}% share`}
                {a.scalable && " · Scalable"}
              </small>
            </div>
            <strong>
              {money(a.value)}
              {a.gain !== undefined && (
                <span className="gain" title="Value minus money put in">
                  {signed(a.gain)}
                </span>
              )}
            </strong>
          </div>
          {!overview && (
            <div className="details">
              {a.scalable ? (
                <>
                  <p>
                    Scalable Capital · {money(a.scalable.invested)} invested ·{" "}
                    {money(a.balance)} cash
                    <small>
                      Synced {new Date(a.scalable.fetched).toLocaleString()}
                      {a.scalable.valued &&
                        ` · Valuation ${new Date(a.scalable.valued).toLocaleString()}`}
                    </small>
                  </p>
                  {a.scalable.holdings.map((h) => (
                    <div className="between item" key={h.symbol}>
                      <span>
                        {h.name || h.symbol}
                        <small>
                          {h.symbol} · {h.units} units
                          {h.outdated && " · stale quote"}
                        </small>
                      </span>
                      {h.value !== null && <b>{money(h.value, h.currency)}</b>}
                    </div>
                  ))}
                  <small>
                    Snapshots set net worth. Savings still use transactions.
                  </small>
                </>
              ) : (
                Object.entries(a.units).map(([s, v]) => (
                  <p key={s}>
                    {s} · {v} units
                  </p>
                ))
              )}
              {Object.entries(a.quotes).map(([s, v]) => (
                <p key={s}>
                  {s} · {v.price} {v.currency} · {v.source}, {v.date} ({v.age}{" "}
                  days old)
                </p>
              ))}
            </div>
          )}
        </div>
      ))}
      {!overview && (
        <div className="actions">
          {add("Price")}
          {add("Instrument")}
          {owner && !current?.private && add("Ownership")}
        </div>
      )}
    </article>
  );
  const tools = {
    space,
    suffix,
    run,
    busy,
    save,
    report,
    user,
    identify,
    changeSpace,
    members,
    current,
    revision,
  };
  return (
    <div className={`shell ${trend(report?.worth)}`}>
      <aside>
        {brand}
        <div className="selector">
          <select
            aria-label="Space"
            value={space}
            onChange={(e) => changeSpace(e.target.value)}
          >
            {user.spaces.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
            <option value="personal">My share · all spaces</option>
          </select>
          <ChevronDown size={16} />
        </div>
        <nav>
          {pages
            .filter(
              ([p]) =>
                current || ["Overview", "Accounts", "Settings"].includes(p),
            )
            .map(([p, Icon]) => (
              <button
                key={p}
                aria-current={page === p ? "page" : undefined}
                onClick={() => navigate(p)}
              >
                <Icon size={18} />
                {p}
              </button>
            ))}
        </nav>
        <button
          className="profile"
          onClick={() =>
            void run(async () => {
              await api("logout", {});
              setUser(undefined);
              setReport(undefined);
              changeSpace("");
            })
          }
        >
          <span className="icon">{user.username[0]?.toUpperCase()}</span>
          {user.username}
          <LogOut size={17} />
        </button>
      </aside>
      <main>
        <header className="top">
          <div className="row">
            <h1>{page}</h1>
            <ThemePicker />
          </div>
          <div className="actions">
            <input
              type="date"
              aria-label="Report as of"
              value={date || today}
              onChange={(e) => {
                setDate(e.target.value);
                setReport(undefined);
              }}
            />
            {writable && (
              <button
                onClick={() =>
                  open(report?.accounts.length ? "Transaction" : "Account")
                }
              >
                <CirclePlus size={17} />
                {report?.accounts.length ? "Add transaction" : "Add account"}
              </button>
            )}
          </div>
        </header>
        {error && !edit && <p role="alert">{error}</p>}
        {!report && !error && <p>Loading balances…</p>}
        {report && (
          <>
            {report.warnings.length > 0 && (
              <details className="warning">
                <summary>
                  {report.incomplete
                    ? "Incomplete totals · missing prices excluded"
                    : "Stale valuations"}{" "}
                  · Review
                </summary>
                {report.warnings.map((w) => (
                  <p key={w}>{w}</p>
                ))}
              </details>
            )}
            {overview && (
              <div className="grid">
                <article className={`wealth ${trend(report.worth)}`}>
                  <header>
                    <b>
                      {current ? "Net worth" : "My net worth"}
                      {report.incomplete ? " · subtotal" : ""}
                    </b>
                    <small>Last 6 months · EUR</small>
                  </header>
                  <h2>{money(report.worth)}</h2>
                  <Chart points={report.trend} />
                  {report.trend.some((p) => p.stale) && (
                    <small>* incomplete · † stale</small>
                  )}
                </article>
                <article className={`saved ${trend(report.savings)}`}>
                  <header>
                    <b>Monthly savings</b>
                    <small>To {shortDate(report.date)}</small>
                  </header>
                  <h2>{money(report.savings)}</h2>
                  <div className="row">
                    <span className="icon">
                      <ArrowDownLeft size={18} />
                    </span>
                    Income<strong>{money(report.income)}</strong>
                  </div>
                  <div className="row">
                    <span className="icon peach">
                      <ArrowUpRight size={18} />
                    </span>
                    Expenses<strong>{money(report.expenses)}</strong>
                  </div>
                </article>
              </div>
            )}
            {(overview || page === "Accounts") && accountList}
            {overview && report.news && (
              <article className="news">
                <header>
                  <h3 className="row">
                    <Newspaper size={19} />
                    Portfolio news
                  </h3>
                  {writable && (
                    <button
                      className="link"
                      onClick={() => navigate("Settings", "news")}
                    >
                      News settings
                    </button>
                  )}
                </header>
                {report.news.status && (
                  <p role="status">{report.news.status}</p>
                )}
                {report.news.items.length === 0 && !report.news.status && (
                  <p>
                    No matching English headlines in the last seven days. Add
                    company names or tracked indexes in Settings.
                  </p>
                )}
                {report.news.items.map((item) => (
                  <a
                    className="item story"
                    key={item.link}
                    href={item.link}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <small>
                      {item.source} ·{" "}
                      {new Date(item.published).toLocaleString()}
                    </small>
                    <b>
                      {item.title} <ArrowUpRight size={15} />
                    </b>
                    <span>{item.symbols.join(" · ")}</span>
                  </a>
                ))}
              </article>
            )}
            {current && (
              <div className={overview ? "grid equal" : ""}>
                {(overview || page === "Budgets") && (
                  <article>
                    <header>
                      {heading("Budgets")}
                      {add("Budget")}
                    </header>
                    {!report.budgets.length && (
                      <p>Set category limits for this month.</p>
                    )}
                    {report.budgets.map((b) => (
                      <div
                        className={`meter ${trend(String(Number(b.limit) - Number(b.spent)))}`}
                        key={b.category}
                      >
                        <div className="between">
                          <b>{b.category}</b>
                          {money(Number(b.limit) - Number(b.spent))} left
                        </div>
                        <progress
                          value={Number(b.spent)}
                          max={Number(b.limit)}
                        />
                        <small>
                          {money(b.spent)} of {money(b.limit)}
                        </small>
                      </div>
                    ))}
                  </article>
                )}
                {(overview || page === "Goals") && (
                  <article>
                    <header>
                      {heading("Goals")}
                      {add("Goal")}
                    </header>
                    {!report.goals.length && (
                      <p>Create a goal to track money set aside.</p>
                    )}
                    {report.goals.map((g) => (
                      <div className="meter" key={g.name}>
                        <div className="between">
                          <b>{g.name}</b>
                          {money(g.saved)}
                        </div>
                        <progress
                          value={Number(g.saved)}
                          max={Number(g.target)}
                        />
                        <small>
                          Target {money(g.target)} {g.due && `by ${g.due}`}
                        </small>
                      </div>
                    ))}
                  </article>
                )}
              </div>
            )}
            {current && (overview || page === "Transactions") && (
              <article>
                <header>
                  {heading("Transactions")}
                  <small>Most recent · all dates</small>
                </header>
                {!entries.length && <p>No transactions here yet.</p>}
                {entries.slice(0, overview ? 5 : 50).map((t) => (
                  <div className="row item" key={t.id}>
                    <span className="icon">
                      <ArrowLeftRight size={17} />
                    </span>
                    <div>
                      <b>{t.note || t.category || t.kind}</b>
                      <small>
                        {t.date} ·{" "}
                        {report.accounts.find((a) => a.id === t.account)?.name}{" "}
                        · {t.kind} {t.symbol && `${t.quantity} ${t.symbol}`}
                      </small>
                    </div>
                    <strong>
                      {[
                        "expense",
                        "buy",
                        "fee",
                        "tax",
                        "transfer-out",
                        "adjust-down",
                      ].includes(t.kind)
                        ? "−"
                        : "+"}
                      {money(t.amount, t.currency)}
                    </strong>
                    {!overview && writable && !t.batch && (
                      <button
                        className="link"
                        aria-label="Delete"
                        onClick={() => {
                          if (confirm("Delete entry and any linked transfer?"))
                            void run(() => save("delete", { id: t.id }));
                        }}
                      >
                        <X size={16} />
                      </button>
                    )}
                  </div>
                ))}
                {!overview && (
                  <div className="between">
                    <button
                      className="link"
                      disabled={!offset}
                      onClick={() => setOffset(offset - 50)}
                    >
                      Previous
                    </button>
                    <button
                      className="link"
                      disabled={entries.length < 50}
                      onClick={() => setOffset(offset + 50)}
                    >
                      Next
                    </button>
                  </div>
                )}
              </article>
            )}
            {page === "Imports" && current && (
              <Imports
                {...tools}
                report={report}
                provider={pageFilter || "auto"}
              />
            )}
            {page === "Settings" && (
              <Settings
                {...tools}
                initialSearch={pageFilter}
                report={report}
                open={open}
                importFrom={(id) => navigate("Imports", id)}
              />
            )}
            {edit && (
              <Editor
                {...tools}
                report={report}
                edit={edit}
                error={error}
                close={() => open("")}
              />
            )}
          </>
        )}
      </main>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
