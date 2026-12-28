export type Profile = {
  id: string;
  role: "CUSTOMER" | "OPERATOR";
  handle: string;
};
export type Session = { access_token: string; user: Profile };
export type Wallet = { balance: number; status: string };
export type Receipt = {
  id: string;
  type: "TOP_UP" | "TRANSFER";
  counterparty: string;
  amount: number;
  direction: "IN" | "OUT";
  posted_at: string;
};
export type TopUp = {
  id: string;
  status: string;
  amount: number;
  payment_ref: string;
  expires_at: string;
  transaction_id?: string;
};
export type Intent = {
  id: string;
  status: string;
  recipient: string;
  amount: number;
  expires_at: string;
  transaction_id?: string;
};
export type Review = {
  id: string;
  reason: string;
  top_up_id?: string;
  recorded_at: string;
};
export type Page<T> = { items: T[]; next_cursor?: string };
export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}
export const rupiah = (n: number) => "Rp" + n.toLocaleString("id-ID");
export const when = (s: string) =>
  new Date(s).toLocaleString("id-ID", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Jakarta",
  }) + " WIB";
export const csrf = () =>
  document.cookie
    .split("; ")
    .find((s) => s.startsWith("csrf_token="))
    ?.split("=")[1] || "";
export const key = () => crypto.randomUUID();
export async function call<T>(
  path: string,
  body?: object,
  token = "",
  idempotency = "",
): Promise<T> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };
  if (token) headers.Authorization = "Bearer " + token;
  if (idempotency) headers["Idempotency-Key"] = idempotency;
  if (path === "/auth/refresh" || path === "/auth/logout")
    headers["X-CSRF-Token"] = csrf();
  let r: Response;
  try {
    r = await fetch("/v1" + path, {
      method: body ? "POST" : "GET",
      headers,
      body: body && JSON.stringify(body),
      cache: "no-store",
      signal: AbortSignal.timeout(15000),
    });
  } catch {
    throw new APIError(0, "Koneksi terputus. Cek status sebelum mencoba lagi.");
  }
  if (r.status === 204) return undefined as T;
  const v = await r.json().catch(() => null);
  if (!r.ok || !v)
    throw new APIError(
      r.status,
      v?.message || "Layanan belum tersedia. Coba lagi nanti.",
    );
  return v;
}
let rotation: Promise<Session> | undefined;
export function rotate(): Promise<Session> {
  if (!rotation) {
    const run = () => call<Session>("/auth/refresh", {});
    rotation = (async () =>
      await (navigator.locks
        ? navigator.locks.request("sakulab-refresh", run)
        : run()))().finally(() => {
      rotation = undefined;
    });
  }
  return rotation!;
}
