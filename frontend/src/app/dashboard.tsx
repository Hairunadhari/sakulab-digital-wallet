"use client";
import { useEffect, useState, useRef, FormEvent, ReactNode } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  LogOut,
  History,
  Eye,
  EyeOff,
  ChevronRight,
  Plus,
  RefreshCw,
  X,
  Check,
  Clock3,
  FlaskConical,
  Send,
  ShieldCheck,
  ArrowLeft,
  LoaderCircle,
  Copy,
} from "lucide-react";
import { Brand, Lines } from "./brand";
import {
  APIError,
  Session,
  Wallet,
  Receipt,
  Review,
  Intent,
  TopUp,
  Page,
  call,
  key,
  rotate,
  rupiah,
  when,
} from "./api";

type View =
  | "fund"
  | "pending"
  | "transfer"
  | "confirm"
  | "receipt"
  | "check"
  | "review"
  | "";
type Props = {
  session: Session;
  leave: () => void;
  update: (s: Session) => void;
};
function Modal({
  close,
  children,
}: {
  close: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    d?.showModal();
    return () => d?.close();
  }, []);
  return (
    <dialog
      ref={ref}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      aria-label="Detail dompet"
    >
      <button
        type="button"
        aria-label="Tutup"
        className="close"
        onClick={close}
      >
        <X size={19} />
      </button>
      {children}
    </dialog>
  );
}
function Pair({ label, value }: { label: string; value: string }) {
  return (
    <div className="pair">
      <span>{label}</span>
      <b>{value}</b>
    </div>
  );
}
function Money({ amount, set }: { amount: string; set: (v: string) => void }) {
  return (
    <>
      <label>
        Nominal
        <div className="money">
          <span>Rp</span>
          <input
            placeholder="0"
            value={amount}
            required
            inputMode="numeric"
            pattern="[0-9]+"
            maxLength={7}
            onChange={(e) => set(e.target.value.replace(/[^0-9]/g, ""))}
          />
        </div>
      </label>
      <div className="quick">
        {[25000, 35000, 50000, 100000].map((v) => (
          <button
            key={v}
            type="button"
            className={+amount === v ? "chosen" : ""}
            onClick={() => set(String(v))}
          >
            {rupiah(v)}
          </button>
        ))}
      </div>
      <small>Maksimal Rp1.000.000 per transaksi.</small>
    </>
  );
}
export default function Dashboard({ session, leave, update }: Props) {
  const { user, access_token: token } = session;
  const ops = user.role === "OPERATOR";
  const [view, setView] = useState<View>(""),
    [busy, setBusy] = useState(false),
    [err, error] = useState(""),
    [hidden, hide] = useState(false);
  const [wallet, setWallet] = useState<Wallet>(),
    [rows, setRows] = useState<Receipt[]>([]),
    [reviews, setReviews] = useState<Review[]>([]);
  const [cursor, setCursor] = useState(""),
    [all, setAll] = useState(false),
    [loaded, setLoaded] = useState(false);
  const [top, setTop] = useState<TopUp>(),
    [intent, setIntent] = useState<Intent>(),
    [receipt, setReceipt] = useState<Receipt>(),
    [review, setReview] = useState<Review>();
  const [amount, setAmount] = useState(""),
    [recipient, setRecipient] = useState(""),
    [pin, setPin] = useState(""),
    [copied, setCopied] = useState(false);
  const [connected, live] = useState(false);
  const demo =
    typeof window === "undefined"
      ? ""
      : sessionStorage.getItem("demo.target") || "";
  const store = "sl." + user.id;
  const inflight = useRef(false),
    confirmKey = useRef(""),
    creation = useRef({ input: "", key: "" });
  const [pending, setPending] = useState(
    () => sessionStorage.getItem(store) || "",
  );
  const remember = (s: string) => {
    setPending(s);
    if (s) sessionStorage.setItem(store, s);
    else sessionStorage.removeItem(store);
  };
  async function api<T>(path: string, body?: object, k?: string): Promise<T> {
    try {
      return await call<T>(path, body, token, k);
    } catch (e) {
      if (e instanceof APIError && e.status === 401) {
        let next: Session;
        try {
          next = await rotate();
        } catch {
          leave();
          throw e;
        }
        if (next.user.id !== user.id) {
          leave();
          throw e;
        }
        update(next);
        return call<T>(path, body, next.access_token, k);
      }
      throw e;
    }
  }
  async function run(fn: () => Promise<void>) {
    if (inflight.current) return;
    inflight.current = true;
    setBusy(true);
    error("");
    try {
      await fn();
    } catch (e) {
      error((e as Error).message);
    } finally {
      setBusy(false);
      inflight.current = false;
    }
  }
  const generation = useRef(0);
  async function load(more = false) {
    const g = ++generation.current;
    const query = more ? "?cursor=" + encodeURIComponent(cursor) : "";
    if (ops) {
      const r = await api<Page<Review>>("/ops/reviews" + query);
      if (g !== generation.current) return;
      setReviews((old) => (more ? [...old, ...r.items] : r.items));
      setCursor(r.next_cursor || "");
    } else {
      const [w, r] = await Promise.all([
        api<Wallet>("/wallet"),
        api<Page<Receipt>>("/transactions" + query),
      ]);
      if (g !== generation.current) return;
      setWallet(w);
      setRows((old) => (more ? [...old, ...r.items] : r.items));
      setCursor(r.next_cursor || "");
    }
    setLoaded(true);
  }
  useEffect(() => {
    let stopped = false,
      socket: WebSocket | undefined,
      timer: ReturnType<typeof setTimeout>;
    const sync = () => {
      if (!stopped)
        load().catch((e) => {
          if (!stopped) error(e.message);
        });
    };
    const focus = () => {
      if (!document.hidden) sync();
    };
    sync();
    const refresh = setInterval(
      () =>
        rotate()
          .then((s) => {
            if (!stopped) {
              if (s.user.id === user.id) update(s);
              else leave();
            }
          })
          .catch(() => {
            if (!stopped) leave();
          }),
      8 * 60 * 1000,
    );
    function connect() {
      if (stopped || ops) return;
      socket = new WebSocket(
        (location.protocol === "https:" ? "wss://" : "ws://") +
          location.host +
          "/v1/ws",
      );
      socket.onopen = () => {
        socket?.send(JSON.stringify({ token }));
        live(true);
        sync();
      };
      socket.onmessage = (e) => {
        if (JSON.parse(e.data).type === "changed") sync();
      };
      socket.onclose = () => {
        if (!stopped) {
          live(false);
          timer = setTimeout(connect, 5000);
        }
      };
    }
    connect();
    document.addEventListener("visibilitychange", focus);
    return () => {
      stopped = true;
      clearInterval(refresh);
      clearTimeout(timer);
      socket?.close();
      document.removeEventListener("visibilitychange", focus);
    };
  }, [token]);
  function close() {
    if (!inflight.current) {
      setView("");
      error("");
      setPin("");
      setCopied(false);
    }
  }
  function start(v: View) {
    error("");
    setAmount("");
    setRecipient(demo);
    setView(v);
    creation.current = { input: "", key: "" };
  }
  function create(e: FormEvent) {
    e.preventDefault();
    const fund = view === "fund";
    void run(async () => {
      if (+amount < 1 || +amount > 1000000)
        throw Error("Nominal harus antara Rp1 dan Rp1.000.000.");
      const body = fund
        ? { amount: +amount }
        : {
            recipient: recipient.trim().replace(/^@/, "").toLowerCase(),
            amount: +amount,
          };
      const input = JSON.stringify(body);
      if (input !== creation.current.input)
        creation.current = { input, key: key() };
      if (fund) {
        const f = await api<TopUp>("/top-ups", body, creation.current.key);
        setTop(f);
        remember("fund:" + f.id);
        setView("pending");
      } else {
        const i = await api<Intent>(
          "/transfer-intents",
          body,
          creation.current.key,
        );
        setIntent(i);
        confirmKey.current = key();
        remember("send:" + i.id + ":" + confirmKey.current);
        setView("confirm");
      }
    });
  }
  async function proof(id: string) {
    const v = await api<Receipt>("/transactions/" + id);
    setReceipt(v);
    setView("receipt");
  }
  async function inspect() {
    const [type, id, k] = pending.split(":");
    if (type === "fund") {
      const f = await api<TopUp>("/top-ups/" + id);
      setTop(f);
      if (f.status !== "PENDING") remember("");
      if (f.transaction_id) await proof(f.transaction_id);
      else setView("pending");
    } else if (id) {
      const i = await api<Intent>("/transfer-intents/" + id);
      setIntent(i);
      confirmKey.current = k;
      if (i.transaction_id) {
        await proof(i.transaction_id);
        remember("");
      } else if (i.status === "OPEN") setView("confirm");
      else {
        remember("");
        setView("transfer");
        throw Error("Waktu konfirmasi habis. Buat pratinjau baru.");
      }
    }
    await load();
  }
  async function simulate(result: string) {
    const v = await api<TopUp>("/top-ups/" + top!.id + "/simulate", { result });
    setTop(v);
    if (v.transaction_id) await proof(v.transaction_id);
    if (v.status !== "PENDING") remember("");
    await load();
  }
  function confirm(e: FormEvent) {
    e.preventDefault();
    void run(async () => {
      try {
        const r = await api<Receipt>(
          "/transfer-intents/" + intent!.id + "/confirm",
          { pin },
          confirmKey.current,
        );
        setReceipt(r);
        remember("");
        setView("receipt");
        await load();
      } catch (e) {
        if (
          e instanceof APIError &&
          (e.status === 0 || e.status >= 500 || e.status === 409)
        )
          setView("check");
        if (e instanceof APIError && e.status === 410) {
          remember("");
          setView("transfer");
        }
        throw e;
      } finally {
        setPin("");
      }
    });
  }
  const more = (
    <button
      className="textbtn"
      disabled={busy}
      onClick={() => run(() => load(true))}
    >
      Muat lebih banyak
    </button>
  );
  const fault = err && (
    <div role="alert" className="error">
      {err}
    </div>
  );
  const waiting = busy ? (
    <LoaderCircle className="animate-spin" size={18} />
  ) : (
    <ChevronRight size={18} />
  );
  return (
    <div className="shell">
      <header>
        <div className="container-sm flex items-center justify-between">
          <Brand />
          <div className="flex items-center gap-4">
            <span className="user">
              <b>{user.handle[0].toUpperCase()}</b>
              <span>@{user.handle}</span>
            </span>
            <button
              className="logout"
              aria-label="Keluar"
              title="Keluar"
              onClick={() =>
                run(async () => {
                  await call("/auth/logout", {});
                  leave();
                })
              }
            >
              <LogOut size={19} />
            </button>
          </div>
        </div>
      </header>
      <main className="container-sm home">
        <div className="flex items-center justify-between gap-3">
          <h1>
            {ops
              ? "Pemeriksaan pembayaran"
              : all
                ? "Riwayat transaksi"
                : "Dompet saya"}
          </h1>
          <span className="badge">
            <FlaskConical size={14} /> Simulasi
          </span>
        </div>
        {demo && !ops && !all && (
          <div className="demo">
            Akun percobaan sementara. Kirim ke <b>@{demo}</b> dengan PIN demo{" "}
            <b>123456</b>.
          </div>
        )}
        {!view && fault}
        {ops ? (
          <section className="panel">
            <div className="section-head">
              <h3>Antrean operator</h3>
              <button onClick={() => run(() => load())} aria-label="Muat ulang">
                <RefreshCw size={18} />
              </button>
            </div>
            {reviews.map((r) => (
              <button
                key={r.id}
                className="row"
                onClick={() => {
                  setReview(r);
                  setView("review");
                }}
              >
                <i className="icon">
                  <ShieldCheck />
                </i>
                <div className="grow">
                  <b>{r.reason.replaceAll("_", " ")}</b>
                  <small>{when(r.recorded_at)}</small>
                </div>
                <ChevronRight />
              </button>
            ))}
            {loaded && !reviews.length && (
              <p className="empty">
                Tidak ada pembayaran yang perlu diperiksa.
              </p>
            )}
            {cursor && more}
          </section>
        ) : (
          <>
            {!all && (
              <section className="balance">
                <Lines />
                <div className="relative">
                  <div className="balance-label">
                    Saldo tersedia{" "}
                    <button
                      aria-label="Tampilkan atau sembunyikan saldo"
                      onClick={() => hide(!hidden)}
                    >
                      {hidden ? <EyeOff size={18} /> : <Eye size={18} />}
                    </button>
                  </div>
                  <strong>
                    {hidden ? "••••••" : wallet ? rupiah(wallet.balance) : "…"}
                  </strong>
                  <div className="actions">
                    <button
                      disabled={!wallet || busy || !!pending}
                      onClick={() => start("fund")}
                    >
                      <Plus size={18} />
                      Isi saldo
                    </button>
                    <button
                      disabled={!wallet || busy || !!pending}
                      onClick={() => start("transfer")}
                    >
                      <Send size={17} />
                      Transfer
                    </button>
                  </div>
                </div>
                <div className="balance-mark">
                  <span>S</span>
                </div>
              </section>
            )}
            {pending && (
              <button
                className="pending"
                disabled={busy}
                onClick={() => run(inspect)}
              >
                <Clock3 size={19} />
                <span>
                  {pending.startsWith("fund")
                    ? "Lanjutkan isi saldo"
                    : "Periksa transfer terakhir"}
                </span>
                <ChevronRight size={18} />
              </button>
            )}
            <section className="panel">
              <div className="section-head">
                {all ? (
                  <button className="textbtn" onClick={() => setAll(false)}>
                    <ArrowLeft size={16} /> Dompet saya
                  </button>
                ) : (
                  <h3>Aktivitas terbaru</h3>
                )}
                <div className="flex items-center gap-4">
                  {!all && rows.length > 0 && (
                    <button className="textbtn" onClick={() => setAll(true)}>
                      Lihat semua
                    </button>
                  )}
                  <button
                    onClick={() => run(() => load())}
                    aria-label="Muat ulang"
                  >
                    <RefreshCw size={17} />
                  </button>
                </div>
              </div>
              {!loaded && <p className="empty">Mengambil aktivitas…</p>}
              {loaded && !rows.length && (
                <div className="empty">
                  <History />
                  <b>Belum ada transaksi</b>
                  <p>Mulai dengan mengisi saldo simulasi.</p>
                </div>
              )}
              {(all ? rows : rows.slice(0, 5)).map((r) => (
                <button
                  className="row"
                  key={r.id}
                  onClick={() => run(() => proof(r.id))}
                >
                  <i className={"icon " + r.direction}>
                    {r.direction === "IN" ? (
                      <ArrowDownLeft />
                    ) : (
                      <ArrowUpRight />
                    )}
                  </i>
                  <div className="grow">
                    <b>
                      {r.type === "TOP_UP"
                        ? "Isi saldo"
                        : (r.direction === "IN" ? "Dari @" : "Ke @") +
                          r.counterparty}
                    </b>
                    <small>{when(r.posted_at)}</small>
                  </div>
                  <b className={r.direction}>
                    {r.direction === "IN" ? "+" : "−"}
                    {rupiah(r.amount)}
                  </b>
                  <ChevronRight size={17} />
                </button>
              ))}
              {all && cursor && more}
            </section>
          </>
        )}
        <footer>
          <span>
            {ops
              ? "Akses hanya baca"
              : connected
                ? "●  Pembaruan langsung"
                : "Pembaruan manual"}
          </span>
          <span>Hanya untuk simulasi</span>
        </footer>
      </main>
      {view && (
        <Modal close={close}>
          {(view === "fund" || view === "transfer") && (
            <form className="stack" onSubmit={create}>
              <h2>{view === "fund" ? "Isi saldo" : "Transfer"}</h2>
              {view === "transfer" && (
                <label>
                  Nama pengguna penerima
                  <input
                    required
                    placeholder="@bima"
                    value={recipient}
                    onChange={(e) => setRecipient(e.target.value)}
                  />
                </label>
              )}
              <Money amount={amount} set={setAmount} />
              <button className="primary" disabled={busy}>
                Lanjutkan {waiting}
              </button>
            </form>
          )}
          {view === "pending" && top && (
            <div className="stack">
              <h2>
                {top.status === "PENDING"
                  ? "Simulasi pembayaran"
                  : "Status isi saldo"}
              </h2>
              <strong className="total">{rupiah(top.amount)}</strong>
              <Pair label="Referensi" value={top.payment_ref} />
              <Pair label="Batas waktu" value={when(top.expires_at)} />
              {top.status === "PENDING" ? (
                <>
                  <p>
                    Saldo baru bertambah setelah pembayaran berhasil. Pilih
                    hasil untuk simulasi lokal.
                  </p>
                  <button
                    className="primary"
                    disabled={busy}
                    onClick={() => run(() => simulate("SUCCEEDED"))}
                  >
                    Simulasikan berhasil {waiting}
                  </button>
                  <div className="flex gap-3">
                    <button
                      disabled={busy}
                      className="secondary"
                      onClick={() => run(() => simulate("FAILED"))}
                    >
                      Gagal
                    </button>
                    <button
                      disabled={busy}
                      className="secondary"
                      onClick={() => run(() => simulate("MISMATCH"))}
                    >
                      Nominal berbeda
                    </button>
                  </div>
                </>
              ) : (
                <p>
                  {top.status === "REVIEW"
                    ? "Pembayaran sedang diperiksa operator."
                    : top.status === "EXPIRED"
                      ? "Waktu pembayaran habis."
                      : "Pembayaran gagal."}{" "}
                  Saldo belum berubah.
                </p>
              )}
            </div>
          )}
          {view === "confirm" && intent && (
            <form className="stack" onSubmit={confirm}>
              <h2>Konfirmasi transfer</h2>
              <strong className="total">{rupiah(intent.amount)}</strong>
              <Pair label="Penerima" value={"@" + intent.recipient} />
              <Pair label="Biaya" value="Rp0" />
              <Pair label="Berlaku hingga" value={when(intent.expires_at)} />
              <label>
                PIN transaksi
                <input
                  required
                  className="pin"
                  placeholder="••••••"
                  pattern="[0-9]{6}"
                  type="password"
                  maxLength={6}
                  inputMode="numeric"
                  value={pin}
                  autoComplete="off"
                  onChange={(e) => setPin(e.target.value)}
                />
              </label>
              {demo && <small>PIN demo 123456</small>}
              <button disabled={busy} className="primary">
                Kirim {rupiah(intent.amount)} {waiting}
              </button>
              <button
                type="button"
                disabled={busy}
                className="textbtn"
                onClick={() => {
                  remember("");
                  setPin("");
                  start("transfer");
                }}
              >
                Ubah transfer
              </button>
            </form>
          )}
          {view === "check" && (
            <div className="stack">
              <h2>Periksa status</h2>
              <p>
                Kami belum menerima hasil akhir. Gunakan referensi transfer yang
                sama.
              </p>
              <button
                className="primary"
                disabled={busy}
                onClick={() => run(inspect)}
              >
                Cek status
              </button>
            </div>
          )}
          {view === "receipt" && receipt && (
            <div className="stack receipt">
              <i>
                <Check size={29} />
              </i>
              <h2>
                {receipt.type === "TOP_UP"
                  ? "Isi saldo berhasil"
                  : "Transfer berhasil"}
              </h2>
              <strong className="total">{rupiah(receipt.amount)}</strong>
              <Pair
                label={
                  receipt.type === "TOP_UP"
                    ? "Sumber"
                    : receipt.direction === "OUT"
                      ? "Penerima"
                      : "Pengirim"
                }
                value={
                  receipt.type === "TOP_UP"
                    ? "Simulator"
                    : "@" + receipt.counterparty
                }
              />
              <Pair label="Waktu" value={when(receipt.posted_at)} />
              <Pair label="ID bukti" value={receipt.id} />
              <button
                className="textbtn"
                onClick={() =>
                  run(async () => {
                    await navigator.clipboard.writeText(receipt.id);
                    setCopied(true);
                  })
                }
              >
                <Copy size={15} />
                {copied ? "Tersalin" : "Salin ID bukti"}
              </button>
              <button className="primary" onClick={close}>
                Selesai
              </button>
            </div>
          )}
          {view === "review" && review && (
            <div className="stack">
              <h2>Detail pemeriksaan</h2>
              <Pair label="Alasan" value={review.reason} />
              <Pair label="ID kasus" value={review.id} />
              <Pair
                label="ID top up"
                value={review.top_up_id || "Tidak dikenal"}
              />
              <Pair label="Waktu" value={when(review.recorded_at)} />
              <p>
                Operator hanya dapat membaca data ini. Setiap akses daftar
                dicatat.
              </p>
            </div>
          )}
          {fault}
        </Modal>
      )}
    </div>
  );
}
