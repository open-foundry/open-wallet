export type Space = {
  id: string;
  name: string;
  role: string;
  private: boolean;
  zone: string;
};
export type User = {
  username: string;
  admin: boolean;
  source: string;
  spaces: Space[];
  grants: {
    id: string;
    kind: string;
    space: string | null;
    expires: string;
    details: boolean;
  }[];
};
export type Member = { username: string; role: string };
export type Account = {
  id: string;
  name: string;
  currency: string;
  kind: string;
  balance: string;
  share: string;
  value: string;
  gain?: string;
  units: Record<string, string>;
  scalable?: {
    fetched: string;
    valued: string | null;
    invested: string;
    holdings: {
      name: string;
      symbol: string;
      units: string;
      value: string | null;
      currency: string;
      outdated: boolean;
    }[];
  };
  quotes: Record<
    string,
    {
      price: string;
      date: string;
      currency: string;
      source: string;
      age: number;
    }
  >;
};
export type Point = {
  date: string;
  worth: string;
  incomplete?: boolean;
  stale?: boolean;
};
export type Report = Point & {
  news?: {
    status: string;
    keywords: Record<string, string>;
    items: {
      title: string;
      link: string;
      source: string;
      published: string;
      symbols: string[];
    }[];
  };
  income: string;
  expenses: string;
  savings: string;
  warnings: string[];
  trend: Point[];
  accounts: Account[];
  budgets: { category: string; limit: string; spent: string }[];
  goals: { name: string; target: string; saved: string; due: string | null }[];
};
export type Transaction = {
  id: string;
  account: string;
  date: string;
  kind: string;
  amount: string;
  currency: string;
  category: string;
  note: string;
  quantity: string;
  symbol: string;
  batch: string | null;
};
export type Batch = {
  id: string;
  provider: string;
  created: string;
  name: string;
};
export type Preview = {
  provider: string;
  issues: string[];
  confirm: string;
  change: string;
  currency: string;
  destination: string;
  difference?: string;
  rows: {
    date: string;
    kind: string;
    amount: string;
    note: string;
    symbol: string;
    quantity: string;
    conflict: string;
    fee?: string;
    tax?: string;
    currency: string;
    balance: string;
  }[];
};
export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}
export async function api<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(
    "/api/v1/" + path,
    body === undefined
      ? {}
      : {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        },
  );
  await check(res);
  return res.json();
}
async function check(res: Response) {
  if (!res.ok) {
    const message = res.headers
      .get("content-type")
      ?.includes("application/json")
      ? (await res.json()).error
      : res.statusText;
    throw new ApiError(res.status, message || `Server error ${res.status}`);
  }
}
export async function download(path: string) {
  const res = await fetch("/api/v1/" + path);
  await check(res);
  const name =
    /filename="([^"]+)"/.exec(
      res.headers.get("content-disposition") ?? "",
    )?.[1] ?? "open-wallet-export";
  const url = URL.createObjectURL(await res.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
const euros = new Intl.NumberFormat("en-IE", {
  style: "currency",
  currency: "EUR",
});
export function money(value: string | number, currency = "EUR") {
  const formatter =
    currency === "EUR"
      ? euros
      : new Intl.NumberFormat("en-IE", { style: "currency", currency });
  return formatter.format(Number(value));
}
export function day(zone: string) {
  return new Intl.DateTimeFormat("sv-SE", { timeZone: zone }).format(
    new Date(),
  );
}
const dateFormat = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  year: "numeric",
});
export function shortDate(date: string) {
  return dateFormat.format(new Date(date + "T12:00:00"));
}
// Passkeys (WebAuthn). Browsers only offer them on HTTPS pages or localhost.
export type Passkey = {
  id: string;
  name: string;
  created: string;
  used: string | null;
};
export function passkeysSupported() {
  return window.isSecureContext && typeof PublicKeyCredential !== "undefined";
}
function decode(value: string) {
  const text = atob(value.replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(text, (c) => c.charCodeAt(0)).buffer;
}
function encode(value: ArrayBuffer | null) {
  if (!value) return undefined;
  let text = "";
  for (const byte of new Uint8Array(value)) text += String.fromCharCode(byte);
  return btoa(text).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
type Descriptor = { id: string; type: "public-key"; transports?: string[] };
function descriptors(list?: Descriptor[]) {
  return list?.map((d) => ({ ...d, id: decode(d.id) })) as
    PublicKeyCredentialDescriptor[] | undefined;
}
async function ceremony(get: () => Promise<Credential | null>) {
  try {
    const credential = (await get()) as PublicKeyCredential | null;
    if (!credential) throw new ApiError(400, "No passkey was selected.");
    return credential;
  } catch (err) {
    if (err instanceof DOMException && err.name === "NotAllowedError")
      throw new ApiError(400, "Passkey request cancelled or timed out.");
    if (err instanceof DOMException && err.name === "InvalidStateError")
      throw new ApiError(400, "This device already has a passkey for you.");
    throw err;
  }
}
type Begin = { token: string; options: { publicKey: Record<string, any> } };
export async function addPasskey(name: string) {
  const begin = await api<Begin>("passkeys/register/begin", {});
  const options = begin.options.publicKey;
  const credential = await ceremony(() =>
    navigator.credentials.create({
      publicKey: {
        ...options,
        challenge: decode(options.challenge),
        user: { ...options.user, id: decode(options.user.id) },
        excludeCredentials: descriptors(options.excludeCredentials),
      } as PublicKeyCredentialCreationOptions,
    }),
  );
  const response = credential.response as AuthenticatorAttestationResponse;
  await api("passkeys/register/finish", {
    token: begin.token,
    name,
    credential: {
      id: credential.id,
      rawId: encode(credential.rawId),
      type: credential.type,
      response: {
        clientDataJSON: encode(response.clientDataJSON),
        attestationObject: encode(response.attestationObject),
        transports: response.getTransports?.() ?? [],
      },
    },
  });
}
export async function signInWithPasskey() {
  const begin = await api<Begin>("passkeys/login/begin", {});
  const options = begin.options.publicKey;
  const credential = await ceremony(() =>
    navigator.credentials.get({
      publicKey: {
        ...options,
        challenge: decode(options.challenge),
        allowCredentials: descriptors(options.allowCredentials),
      } as PublicKeyCredentialRequestOptions,
    }),
  );
  const response = credential.response as AuthenticatorAssertionResponse;
  await api("passkeys/login/finish", {
    token: begin.token,
    credential: {
      id: credential.id,
      rawId: encode(credential.rawId),
      type: credential.type,
      response: {
        clientDataJSON: encode(response.clientDataJSON),
        authenticatorData: encode(response.authenticatorData),
        signature: encode(response.signature),
        userHandle: encode(response.userHandle),
      },
    },
  });
}
