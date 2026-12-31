import { useEffect, useRef, useState } from "react";
import { KeyRound, Landmark, Search, X } from "lucide-react";
import type {
  Member,
  Space,
  User,
  Report,
  Preview,
  Batch,
  Passkey,
} from "./api";
import { addPasskey, api, download, money, passkeysSupported } from "./api";

type Tools = {
  space: string;
  suffix: string;
  user: User;
  current: Space | undefined;
  members: Member[];
  busy: boolean;
  revision: number;
  run: (fn: () => Promise<void>) => Promise<void>;
  save: (path: string, data: unknown) => Promise<void>;
  identify: () => Promise<void>;
  changeSpace: (id: string) => void;
};
type Loaded = Tools & { report: Report };
function field(
  label: string,
  name: string,
  value = "",
  required = true,
  type = "text",
) {
  return (
    <label>
      {label}
      <input name={name} required={required} defaultValue={value} type={type} />
    </label>
  );
}
function pick(label: string, name: string, options: string[]) {
  return (
    <label>
      {label}
      <select name={name}>
        {options.map((o) => (
          <option key={o}>{o}</option>
        ))}
      </select>
    </label>
  );
}
function accounts(report: Report, name = "account") {
  return (
    <label>
      {name === "to" ? "Destination" : "Account"}
      <select required name={name}>
        {report.accounts.map((a) => (
          <option key={a.id} value={a.id}>
            {a.name} · {a.currency}
          </option>
        ))}
      </select>
    </label>
  );
}
const endpoints: Record<string, string> = {
  Ownership: "splits",
  Brokerage: "accounts",
  Price: "prices",
  Account: "accounts",
  Budget: "budgets",
  Goal: "goals",
  Transaction: "transactions",
  Instrument: "instruments",
};
export function Editor({
  report,
  edit,
  close,
  error,
  run,
  save,
  busy,
  members,
  user,
  current,
}: Loaded & { edit: string; close: () => void; error: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [kind, setKind] = useState("expense");
  const [id] = useState(() => crypto.randomUUID());
  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  const amount = field("Amount", "amount");
  const category = field("Category", "category", "", edit === "Budget");
  const currency = field("Currency", "currency", "EUR");
  const symbol = field("Symbol or ISIN", "symbol");
  return (
    <dialog ref={dialog} onCancel={close}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          const body: Record<string, unknown> = {};
          const shares: Record<string, string> = {};
          for (const [name, value] of data) {
            if (name.startsWith("share:"))
              shares[name.slice(6)] = String(value);
            else body[name] = value;
          }
          if (Object.keys(shares).length) body.shares = shares;
          if (edit === "Transaction") body.id = id;
          void run(() => save(endpoints[edit]!, body));
        }}
      >
        <header>
          <h2>{edit}</h2>
          <button
            type="button"
            className="link"
            aria-label="Close"
            onClick={close}
          >
            <X />
          </button>
        </header>
        {!["Instrument", "Goal"].includes(edit) &&
          field(
            edit === "Account" ? "Opening date" : "Date",
            "date",
            report.date,
            true,
            "date",
          )}
        {edit === "Brokerage" && (
          <>
            {field("Account name", "name", "Scalable Capital")}
            <input type="hidden" name="kind" value="brokerage" />
            <input type="hidden" name="currency" value="EUR" />
            {field("Opening cash (€)", "opening", "0")}
            <small>
              After saving, follow the connection steps in Settings to start
              sync.
            </small>
          </>
        )}
        {edit === "Account" && (
          <>
            {field("Account name", "name")}
            {pick("Account type", "kind", [
              "cash",
              "brokerage",
              "asset",
              "debt",
            ])}
            {currency}
            {field("Opening balance · enter debt as positive", "opening", "0")}
          </>
        )}
        {edit === "Ownership" && accounts(report)}
        {["Ownership", "Account", "Brokerage"].includes(edit) &&
          !current?.private && (
            <fieldset>
              <legend>Ownership · 100% total</legend>
              {members.map((m) => (
                <div key={m.username}>
                  {field(
                    `${m.username} (%)`,
                    "share:" + m.username,
                    m.username === user.username ? "100" : "0",
                  )}
                </div>
              ))}
            </fieldset>
          )}
        {edit === "Budget" && (
          <>
            {category}
            {field("Monthly limit (€)", "limit")}
            <small>Using the same month and category replaces its limit.</small>
          </>
        )}
        {edit === "Goal" && (
          <>
            {field("Goal name", "name")}
            {field("Target (€)", "target")}
            {field("Already set aside (€)", "saved", "0")}
            {field("Target date", "due", "", false, "date")}
            <small>
              Use the same name to update an allocation. This does not move
              cash.
            </small>
          </>
        )}
        {edit === "Instrument" && (
          <>
            {symbol}
            {field("EODHD ticker with exchange", "ticker")}
            {currency}
            <small>
              Requires the server API key. Only use a ticker quoted in the
              selected currency.
            </small>
          </>
        )}
        {edit === "Price" && (
          <>
            {symbol}
            {field("Price per unit", "price")}
            {currency}
            <small>
              For exchange rates, use FX:USD for example, and enter EUR per USD.
            </small>
          </>
        )}
        {edit === "Transaction" && (
          <>
            {accounts(report)}
            <div
              onChange={(e) => {
                if (e.target instanceof HTMLSelectElement)
                  setKind(e.target.value);
              }}
            >
              {pick("Type", "kind", [
                "expense",
                "income",
                "transfer",
                "buy",
                "sell",
                "units-in",
                "units-out",
                "interest",
                "dividend",
                "tax",
                "fee",
                "adjust-up",
                "adjust-down",
              ])}
            </div>
            {kind.startsWith("units-") ? (
              <input type="hidden" name="amount" value="0" />
            ) : (
              amount
            )}
            {kind === "transfer" ? (
              <>
                {accounts(report, "to")}
                {field("Amount received", "received")}
              </>
            ) : (
              <>
                {["buy", "sell", "units-in", "units-out"].includes(kind) && (
                  <>
                    {symbol}
                    {field("Units", "quantity")}
                  </>
                )}
                {kind.startsWith("units-") ? (
                  <small>
                    Opening positions or split adjustments only. No cash is
                    moved.
                  </small>
                ) : kind.startsWith("adjust") ? (
                  <small>
                    Adjustments change the signed balance, not savings.
                  </small>
                ) : (
                  <>
                    {category}
                    {field(
                      "Booked EUR equivalent · non-EUR only",
                      "euro",
                      "",
                      false,
                    )}
                  </>
                )}
              </>
            )}
            {field("Description", "note", "", false)}
          </>
        )}
        {error && <p role="alert">{error}</p>}
        <button disabled={busy}>Save {edit.toLowerCase()}</button>
      </form>
    </dialog>
  );
}
const providers = [
  {
    id: "scalable",
    name: "Scalable Capital",
    format: "Automatic snapshots · CSV",
  },
  { id: "revolut", name: "Revolut", format: "Account statement · CSV" },
  {
    id: "trade-republic",
    name: "Trade Republic",
    format: "Account statement · PDF",
  },
  { id: "csv", name: "Other bank or broker", format: "Custom columns · CSV" },
];
function ScalableSetup({
  report,
  open,
}: {
  report: Report;
  open: (name: string) => void;
}) {
  const accounts = report.accounts.filter(
    (a) => a.kind === "brokerage" && a.currency === "EUR",
  );
  const [selected, setSelected] = useState("");
  const target =
    accounts.find((a) => a.id === selected) ??
    accounts.find((a) => a.scalable) ??
    accounts[0];
  return (
    <details className="integration">
      <summary>Set up automatic sync</summary>
      <p>
        Read-only portfolio, cash and holdings every six hours. Everyone in this
        space can see them. Transactions stay separate.
      </p>
      {target && (
        <label>
          Destination · EUR brokerage
          <select
            value={target.id}
            onChange={(e) => setSelected(e.target.value)}
          >
            {accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <button className="link" onClick={() => open("Brokerage")}>
        Create EUR brokerage account
      </button>
      {target && (
        <>
          {target.scalable && (
            <p>
              Last snapshot:{" "}
              {new Date(target.scalable.fetched).toLocaleString()}
            </p>
          )}
          <ol>
            <li>
              Enable CLI access in{" "}
              <a
                href="https://de.scalable.capital/en/agentic-investing"
                target="_blank"
                rel="noreferrer"
              >
                Scalable Capital
              </a>{" "}
              under Profile → Security → Agentic Investing. Select read-only
              permissions.
            </li>
            <li>
              Run on the Docker host from Open Wallet’s folder. Sign in yourself
              in the browser.
              <pre>{`docker compose exec app sc login --local-read-only
docker compose exec app sc broker portfolios`}</pre>
            </li>
            <li>
              Set these IDs in .env, replacing the portfolio placeholder. Never
              paste credentials.
              <pre>{`SCALABLE_ACCOUNT_ID=${target.id}
SCALABLE_PORTFOLIO_ID=your-portfolio-id`}</pre>
            </li>
            <li>
              Apply the IDs and check Accounts after the first sync.
              <pre>docker compose up -d --wait</pre>
            </li>
          </ol>
          <small>
            Scalable requires a new login at least every seven days. Repeat the
            login command and run <code>docker compose restart app</code>.
          </small>
        </>
      )}
    </details>
  );
}
export function Settings({
  user,
  current,
  space,
  members,
  run,
  save,
  identify,
  busy,
  changeSpace,
  suffix,
  report,
  open,
  importFrom,
  initialSearch,
}: Loaded & {
  initialSearch: string;
  open: (name: string) => void;
  importFrom: (provider: string) => void;
}) {
  const [code, setCode] = useState("");
  const [details, setDetails] = useState(false);
  const [search, setSearch] = useState(initialSearch);
  const [savedSymbol, setSavedSymbol] = useState("");
  const tokens = search.trim().toLowerCase().split(/\s+/);
  const matches = (text: string) =>
    tokens.every((word) => text.toLowerCase().includes(word));
  const services = providers.filter((p) =>
    matches(
      `Connect a brokerage or bank service account import ${p.name} ${p.id} ${p.format} ${p.id === "scalable" ? "setup sync CLI portfolio holdings Docker" : ""}`,
    ),
  );
  const sharing = matches(
    `Sharing new shared space time zone create registered username access roles owner editor viewer remove update membership ${members.map((m) => m.username).join(" ")}`,
  );
  const integrations = matches(
    `Access & integrations pair iPhone device invite user invitation code AI MCP grant transaction details revoke ${user.grants.map((g) => g.kind).join(" ")}`,
  );
  const newsTerms = report.news?.keywords ?? {};
  const newsLabels =
    "Portfolio news keywords company names fund stocks ETF index indexes indices ticker symbol ISIN finance RSS headlines";
  const filteredTerms = Object.entries(newsTerms).filter(([symbol, keywords]) =>
    matches(`${newsLabels} ${symbol} ${keywords}`),
  );
  const news = matches(newsLabels) || filteredTerms.length > 0;
  const security = matches(
    "Passkeys passkey sign in security password Face ID Touch ID Windows Hello fingerprint security key",
  );
  const [passkeys, setPasskeys] = useState<Passkey[]>([]);
  const [passkeyName, setPasskeyName] = useState("");
  const loadPasskeys = () => api<Passkey[]>("passkeys").then(setPasskeys);
  useEffect(() => {
    void loadPasskeys().catch(() => setPasskeys([]));
  }, []);
  const exporting = matches(
    "Export data download backup CSV ZIP Excel XLSX spreadsheet accounts transactions budgets goals prices",
  );
  const editable = current && current.role !== "viewer";
  function issue(path: string) {
    setCode("");
    void run(async () => {
      const data = await api<{ code: string }>(path + suffix, {
        details: path === "mcp" && details,
      });
      setCode(data.code);
      await identify();
    });
  }
  return (
    <>
      <div className="settings-search">
        <Search size={18} />
        <input
          aria-label="Search settings"
          type="search"
          placeholder="Search settings"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </div>
      {!services.length &&
        !news &&
        !sharing &&
        !integrations &&
        !exporting &&
        !security && (
          <p role="status">
            No matching settings.{" "}
            <button className="link" onClick={() => setSearch("")}>
              Clear search
            </button>
          </p>
        )}
      {services.length > 0 && (
        <article className="connections">
          <h3>Connect a brokerage or bank</h3>
          {!current && (
            <p>Choose a private or shared space to connect an account.</p>
          )}
          {current?.role === "viewer" && (
            <p>This space is read-only. Ask its owner to connect a service.</p>
          )}
          {services.map((p) => (
            <div key={p.id} className="item">
              <div className="between">
                <div className="row">
                  <span className="icon">
                    <Landmark size={18} />
                  </span>
                  <div>
                    <b>{p.name}</b>
                    <small>{p.format}</small>
                  </div>
                </div>
                {editable &&
                  (report.accounts.length > 0 ? (
                    <button className="link" onClick={() => importFrom(p.id)}>
                      Import {p.id === "trade-republic" ? "PDF" : "CSV"}
                    </button>
                  ) : (
                    current.role === "owner" && (
                      <button
                        className="link"
                        onClick={() =>
                          open(p.id === "scalable" ? "Brokerage" : "Account")
                        }
                      >
                        Add account
                      </button>
                    )
                  ))}
              </div>
              {p.id === "scalable" && current?.role === "owner" && (
                <ScalableSetup report={report} open={open} />
              )}
            </div>
          ))}
        </article>
      )}
      {news && (
        <article>
          <h3>Portfolio news</h3>
          <p>
            English headlines are matched locally. Add company names or indexes
            tracked by an ETF, separated by commas. No holdings are sent to
            publishers.
          </p>
          {!current ? (
            <small>Select a space to manage keywords.</small>
          ) : !Object.keys(newsTerms).length ? (
            <small>Add a holding to match news.</small>
          ) : (
            filteredTerms
              .sort(([a], [b]) => a.localeCompare(b))
              .map(([symbol, keywords]) => (
                <form
                  className="item"
                  key={`${symbol}-${keywords}`}
                  onSubmit={(e) => {
                    e.preventDefault();
                    const data = new FormData(e.currentTarget);
                    void run(async () => {
                      await save("news-keywords", {
                        symbol,
                        keywords: data.get("keywords"),
                      });
                      setSavedSymbol(symbol);
                    });
                  }}
                >
                  <label>
                    {symbol}
                    <input
                      disabled={!editable}
                      name="keywords"
                      placeholder="e.g. Microsoft, S&P 500"
                      defaultValue={keywords}
                      maxLength={200}
                      onChange={() => setSavedSymbol("")}
                    />
                  </label>
                  {editable && (
                    <div className="actions">
                      <button disabled={busy}>Save keywords</button>
                      {savedSymbol === symbol && (
                        <small role="status">Saved</small>
                      )}
                    </div>
                  )}
                </form>
              ))
          )}
        </article>
      )}
      <article hidden={!sharing}>
        <h3>Sharing</h3>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const data = Object.fromEntries(new FormData(e.currentTarget));
            void run(async () => {
              const out = await api<{ id: string }>("spaces", data);
              await identify();
              changeSpace(out.id);
            });
          }}
        >
          {field("New shared space", "name")}
          {field("Time zone", "zone", "Europe/Berlin")}
          <button disabled={busy}>Create space</button>
        </form>
        {current && !current.private && (
          <>
            {members.map((m) => (
              <p key={m.username}>
                {m.username} · {m.role}
              </p>
            ))}
            {current.role === "owner" && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  const data = Object.fromEntries(
                    new FormData(e.currentTarget),
                  );
                  void run(() => save("members", data));
                }}
              >
                {field("Registered username", "username")}
                {pick("Access", "role", [
                  "viewer",
                  "editor",
                  "owner",
                  "remove",
                ])}
                <button disabled={busy}>Update membership</button>
              </form>
            )}
          </>
        )}
      </article>
      {security && (
        <article>
          <h3>Passkeys</h3>
          <p>
            Sign in with Face ID, Touch ID, Windows Hello or a security key
            instead of typing your password. Your password keeps working as a
            fallback.
          </p>
          {!passkeysSupported() ? (
            <small>
              Passkeys need HTTPS. Open Open Wallet through its HTTPS address to
              add one.
            </small>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void run(async () => {
                  await addPasskey(passkeyName);
                  setPasskeyName("");
                  await loadPasskeys();
                });
              }}
            >
              <label>
                Name
                <input
                  value={passkeyName}
                  onChange={(e) => setPasskeyName(e.target.value)}
                  placeholder="e.g. MacBook, iPhone"
                  maxLength={60}
                />
              </label>
              <button disabled={busy}>
                <KeyRound size={17} /> Add passkey
              </button>
            </form>
          )}
          {passkeys.map((p) => (
            <div className="between item" key={p.id}>
              <span>
                {p.name}
                <small>
                  Added {new Date(p.created).toLocaleDateString()}
                  {p.used &&
                    ` · Last used ${new Date(p.used).toLocaleString()}`}
                </small>
              </span>
              <button
                className="link"
                disabled={busy}
                onClick={() => {
                  if (
                    confirm(
                      "Remove this passkey? You can still sign in with your password.",
                    )
                  )
                    void run(async () => {
                      await api("passkeys/delete", { id: p.id });
                      await loadPasskeys();
                    });
                }}
              >
                Remove
              </button>
            </div>
          ))}
        </article>
      )}
      {exporting && (
        <article>
          <h3>Export data</h3>
          {!current ? (
            <small>Select a space to export its data.</small>
          ) : (
            <>
              <p>
                Download accounts, ownership, transactions, imports, budgets,
                goals, instruments, prices and news keywords of {current.name}.
                The file contains private financial data.
              </p>
              <div className="actions">
                <button
                  disabled={busy}
                  onClick={() =>
                    void run(() => download(`export${suffix}&format=xlsx`))
                  }
                >
                  Download Excel
                </button>
                <button
                  className="secondary"
                  disabled={busy}
                  onClick={() =>
                    void run(() => download(`export${suffix}&format=csv`))
                  }
                >
                  Download CSV (ZIP)
                </button>
              </div>
              <small>
                Server CLI: <code>wallet export {space} xlsx</code>
              </small>
            </>
          )}
        </article>
      )}
      <article hidden={!integrations}>
        <h3>Access & integrations</h3>
        <p>Pairing codes last five minutes. Invitations last one day.</p>
        <div className="actions">
          <button disabled={busy} onClick={() => issue("code")}>
            Pair iPhone
          </button>
          {user.admin && (
            <button
              className="secondary"
              disabled={busy}
              onClick={() => issue("invite")}
            >
              Invite user
            </button>
          )}
        </div>
        {current && current.role !== "viewer" && (
          <>
            <p>
              AI clients may send data to an external provider. Read-only access
              for 30 days to {current.name}.
            </p>
            <code>WALLET_SPACE={space}</code>
            <label className="row">
              <input
                type="checkbox"
                checked={details}
                onChange={(e) => setDetails(e.target.checked)}
              />
              Include individual transactions
            </label>
            <button disabled={busy} onClick={() => issue("mcp")}>
              Create MCP grant
            </button>
          </>
        )}
        {code && (
          <p className="warning">
            Shown once. Store privately: <code>{code}</code>{" "}
            <button className="link" onClick={() => setCode("")}>
              Hide
            </button>
          </p>
        )}
        {user.grants.map((g) => (
          <div className="between item" key={g.id}>
            <span>
              {g.kind} {g.details ? "with transactions" : ""}{" "}
              {user.spaces.find((s) => s.id === g.space)?.name}
              <small>Expires {new Date(g.expires).toLocaleString()}</small>
            </span>
            <button
              className="link"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await save("revoke", { id: g.id });
                  setCode("");
                  await identify();
                })
              }
            >
              Revoke
            </button>
          </div>
        ))}
      </article>
      <small>
        Open Wallet · AGPL-3.0-only{" "}
        {user.source.startsWith("https://") && (
          <a href={user.source} rel="noreferrer">
            Source code
          </a>
        )}
      </small>
    </>
  );
}
function encode(file: File) {
  return new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).split(",")[1]!);
    r.onerror = () => reject(r.error);
    r.readAsDataURL(file);
  });
}
export function Imports({
  report,
  suffix,
  current,
  run,
  busy,
  save,
  revision,
  provider,
}: Loaded & { provider: string }) {
  const [batches, setBatches] = useState<Batch[]>([]);
  const [preview, setPreview] = useState<Preview>();
  const [skip, setSkip] = useState<number[]>([]);
  const [message, setMessage] = useState("");
  useEffect(() => {
    api<Batch[]>("batches" + suffix)
      .then(setBatches)
      .catch((err) => setMessage(err.message));
  }, [suffix, revision]);
  return (
    <>
      {current?.role !== "viewer" && (
        <article>
          <h3>Import a statement</h3>
          <p>
            CSV or supported text PDF · up to 5 MiB. Check the destination
            currency, dates and any possible duplicates.
          </p>
          <form
            onChange={(e) => {
              setPreview(undefined);
              if (
                e.target instanceof HTMLInputElement &&
                e.target.type === "file"
              )
                setSkip([]);
            }}
            onSubmit={(e) => {
              e.preventDefault();
              const form = e.currentTarget;
              const data = new FormData(form),
                file = data.get("file");
              void run(async () => {
                if (!(file instanceof File) || file.size > 5 * 1024 * 1024)
                  throw new Error("Choose a statement up to 5 MiB");
                const columns = JSON.parse(String(data.get("columns") || "{}"));
                const body = {
                  account: data.get("account"),
                  data: await encode(file),
                  skip,
                  options: {
                    provider: data.get("provider"),
                    delimiter: data.get("delimiter"),
                    dateFormat: data.get("dateFormat"),
                    decimal: data.get("decimal"),
                    columns,
                  },
                };
                if (!preview?.confirm) {
                  setPreview(await api<Preview>("preview" + suffix, body));
                  return;
                }
                await save("import", { ...body, confirm: preview.confirm });
                setPreview(undefined);
                setSkip([]);
                setMessage("Import complete");
                form.reset();
              });
            }}
          >
            {accounts(report)}
            <label>
              Provider
              <select name="provider" defaultValue={provider}>
                <option value="auto">Auto-detect</option>
                {providers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Statement
              <input required name="file" type="file" accept=".csv,.pdf" />
            </label>
            <details>
              <summary>CSV options</summary>
              {field("Delimiter", "delimiter", "", false)}
              {field("Decimal separator", "decimal", "", false)}
              {field("Date format", "dateFormat", "", false)}
              {field("Column names (JSON)", "columns", "{}", false)}
            </details>
            <button
              disabled={busy || (!!preview?.confirm && !!preview.issues.length)}
            >
              {preview?.confirm ? "Confirm import" : "Preview"}
            </button>
          </form>
          {preview && (
            <>
              <p>
                {preview.provider} → {preview.destination} · Change{" "}
                {money(preview.change, preview.currency)}{" "}
                {preview.difference !== undefined &&
                  `· Closing difference ${money(preview.difference, preview.currency)}`}
              </p>
              {preview.issues.map((s, i) => (
                <p role="alert" key={i}>
                  {s}
                </p>
              ))}
              <small>
                Uncheck to exclude, then preview again. Checked possible matches
                will be included.
              </small>
              {preview.rows.map((row, i) => (
                <label key={i} className="row item">
                  <input
                    type="checkbox"
                    checked={!skip.includes(i)}
                    onChange={(e) => {
                      setSkip(
                        e.target.checked
                          ? skip.filter((v) => v !== i)
                          : [...skip, i],
                      );
                      setPreview({ ...preview, confirm: "" });
                    }}
                  />
                  <span>
                    {row.date} · {row.kind} · {row.note} {row.symbol}{" "}
                    {row.quantity}
                    <small>
                      {row.fee && `Fee ${row.fee} `}
                      {row.tax && `Tax ${row.tax} `}
                      {row.balance && `Balance ${row.balance} `}
                      {row.conflict}
                    </small>
                  </span>
                  <strong>
                    {row.amount} {row.currency}
                  </strong>
                </label>
              ))}
            </>
          )}
        </article>
      )}
      <article>
        <h3>Import history</h3>
        {message && <p>{message}</p>}
        {batches.map((b) => (
          <div className="between item" key={b.id}>
            <span>
              {b.name} · {b.provider}
              <small>{new Date(b.created).toLocaleString()}</small>
            </span>
            {current?.role !== "viewer" && (
              <button
                className="link"
                onClick={() => {
                  if (confirm("Remove the complete batch?"))
                    void run(() => save("undo", { batch: b.id }));
                }}
              >
                Undo
              </button>
            )}
          </div>
        ))}
      </article>
    </>
  );
}
