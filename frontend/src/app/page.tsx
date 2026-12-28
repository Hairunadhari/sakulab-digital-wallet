"use client";
import { useEffect, useState, useRef, FormEvent } from "react";
import {
  ArrowRight,
  Eye,
  EyeOff,
  FlaskConical,
  LoaderCircle,
  LockKeyhole,
  Mail,
} from "lucide-react";
import { Brand, Intro } from "./brand";
import { Session, call, rotate, csrf, key } from "./api";
import Dashboard from "./dashboard";

export default function Home() {
  const [session, setSession] = useState<Session | null>(null);
  const [ready, setReady] = useState(false),
    [signup, setSignup] = useState(false),
    [visible, setVisible] = useState(false);
  const [busy, setBusy] = useState(false),
    [err, error] = useState("");
  const readyRef = useRef(false);
  useEffect(() => {
    if (readyRef.current) return;
    readyRef.current = true;
    if (!csrf()) {
      setReady(true);
      return;
    }
    rotate()
      .then(setSession)
      .catch(() => {})
      .finally(() => setReady(true));
  }, []);
  async function login(demo: boolean, form?: FormData) {
    setBusy(true);
    error("");
    try {
      let email = String(form?.get("email") || "").trim(),
        password = String(form?.get("password") || "");
      if (demo) {
        const suffix = key().slice(0, 8);
        password = key();
        // Separate temporary accounts for every trial. No saved password or access token.
        email = "rani" + suffix + "@demo.invalid";
        const receiver = "bima" + suffix;
        await call("/auth/register", {
          email: receiver + "@demo.invalid",
          handle: receiver,
          password: key(),
          pin: "123456",
        });
        await call("/auth/register", {
          email,
          handle: "rani" + suffix,
          password,
          pin: "123456",
        });
        sessionStorage.setItem("demo.target", receiver);
      } else {
        sessionStorage.removeItem("demo.target");
        if (signup)
          await call("/auth/register", {
            email,
            password,
            handle: String(form?.get("handle")).toLowerCase(),
            pin: form?.get("pin"),
          });
      }
      setSession(await call<Session>("/auth/login", { email, password }));
    } catch (e) {
      error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    void login(false, new FormData(e.currentTarget));
  }
  if (!ready)
    return (
      <main className="loading">
        <Brand />
        <LoaderCircle className="animate-spin" />
      </main>
    );
  if (session)
    return (
      <Dashboard
        session={session}
        update={setSession}
        leave={() => {
          setSession(null);
          sessionStorage.removeItem("demo.target");
          setSignup(false);
          error("");
        }}
      />
    );
  return (
    <main className="access">
      <Intro />
      <section className="access-main">
        <div className="form-wrap">
          <div className="mobilebrand">
            <Brand />
          </div>
          <div className="kicker">SAKULAB &nbsp; / &nbsp; AKUN</div>
          <h2>{signup ? "Buat akun" : "Selamat datang"}</h2>
          <p>
            {signup
              ? "Gunakan data fiktif untuk akun simulasi ini."
              : "Masuk untuk mengelola dompet simulasimu."}
          </p>
          <form onSubmit={submit} key={signup ? "up" : "in"} className="stack">
            {signup && (
              <label>
                Nama pengguna
                <input
                  name="handle"
                  required
                  pattern="[a-z0-9_]{3,24}"
                  placeholder="rani_01"
                  autoComplete="username"
                />
                <small>3–24 huruf kecil, angka, atau garis bawah.</small>
              </label>
            )}
            <label>
              Email
              <div className="field">
                <Mail />
                <input
                  name="email"
                  required
                  type="email"
                  autoComplete="email"
                  placeholder="nama@contoh.com"
                />
              </div>
            </label>
            <label>
              Kata sandi
              <div className="field">
                <LockKeyhole />
                <input
                  name="password"
                  required
                  type={visible ? "text" : "password"}
                  minLength={12}
                  maxLength={128}
                  autoComplete={signup ? "new-password" : "current-password"}
                  placeholder={
                    signup ? "Minimal 12 karakter" : "Masukkan kata sandi"
                  }
                />
                <button
                  type="button"
                  aria-label={
                    visible ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"
                  }
                  onClick={() => setVisible(!visible)}
                >
                  {visible ? <EyeOff /> : <Eye />}
                </button>
              </div>
            </label>
            {signup && (
              <label>
                PIN transaksi
                <input
                  name="pin"
                  type="password"
                  required
                  inputMode="numeric"
                  autoComplete="new-password"
                  pattern="[0-9]{6}"
                  maxLength={6}
                  placeholder="6 digit angka"
                />
              </label>
            )}
            {err && (
              <p role="alert" className="error">
                {err}
              </p>
            )}
            <button className="primary" disabled={busy}>
              {busy ? (
                <LoaderCircle className="animate-spin" />
              ) : signup ? (
                "Daftar"
              ) : (
                "Masuk"
              )}{" "}
              <ArrowRight size={18} />
            </button>
          </form>
          <div className="divider">atau</div>
          <button
            className="secondary"
            onClick={() => login(true)}
            disabled={busy}
          >
            <FlaskConical size={19} />
            Coba akun demo
          </button>
          <div className="switch">
            {signup ? "Sudah punya akun?" : "Belum punya akun?"}{" "}
            <button
              disabled={busy}
              onClick={() => {
                setSignup(!signup);
                error("");
                setVisible(false);
              }}
            >
              {signup ? "Masuk" : "Daftar sekarang"}
            </button>
          </div>
        </div>
      </section>
    </main>
  );
}
