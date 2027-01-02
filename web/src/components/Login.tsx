import { FormEvent, useEffect, useState } from "react";
import App from "@/App";
import { Lamp } from "@/components/Lights";
import { ActionButton, Field, FieldInput, Notice, Skeleton } from "@/components/ui/primitives";
import { LOGGED_OUT, SessionInfo, fetchSession, login, logout } from "@/lib/api";

/** Menampilkan dashboard hanya kalau server menerima sesi browser ini. */
export function AuthGate() {
  const [session, setSession] = useState<SessionInfo | null>(null);

  useEffect(() => {
    // Server tidak terjangkau: biarkan dashboard yang menampilkan pesannya
    fetchSession().then(setSession, () => setSession({ state: "ok", can_logout: false }));
    const onLoggedOut = () => setSession({ state: "login", can_logout: false });
    window.addEventListener(LOGGED_OUT, onLoggedOut);
    return () => window.removeEventListener(LOGGED_OUT, onLoggedOut);
  }, []);

  if (!session) {
    return (
      <div role="status" className="mx-auto max-w-sm px-6 pt-[35dvh]">
        <span className="sr-only">Memuat zlftr</span>
        <Skeleton className="h-10 w-28" />
        <Skeleton className="mt-8 h-11 w-full" />
      </div>
    );
  }
  if (session.state === "ok") {
    return (
      <App
        onLogout={
          session.can_logout
            ? async () => {
                await logout();
                setSession({ state: "login", can_logout: false });
              }
            : undefined
        }
      />
    );
  }
  return (
    <main className="enter mx-auto flex min-h-dvh max-w-sm flex-col justify-center px-6 py-10">
      <span className="metal-text self-start text-4xl font-bold tracking-tight [font-stretch:125%]">zlftr</span>
      {session.state === "setup" ? (
        <div className="mt-8 space-y-3 text-[15px] leading-relaxed text-muted-foreground">
          <h1 className="text-xl text-foreground">Pasang password dulu</h1>
          <p>
            Tanpa password, zlftr hanya bisa dibuka dari komputer tempat servernya berjalan, lewat
            localhost.
          </p>
          <p>
            Isi <code className="font-mono text-[13px] text-foreground">ZLFTR_PASSWORD</code> di file
            .env, mulai ulang zlftr, lalu muat ulang halaman ini.
          </p>
        </div>
      ) : (
        <LoginForm onDone={() => setSession({ state: "ok", can_logout: true })} />
      )}
    </main>
  );
}

function LoginForm({ onDone }: { onDone: () => void }) {
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [failures, setFailures] = useState(0);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(password);
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Tidak bisa masuk, coba lagi.");
      setFailures((n) => n + 1);
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="mt-8">
      <h1 className="sr-only">Masuk ke zlftr</h1>
      <div className="mb-8 flex gap-3">
        {[0, 1, 2].map((i) => (
          <Lamp
            key={`${i}-${failures}`}
            status={busy ? "processing" : error ? "failed" : "pending"}
            delay={i * 90}
            className="h-9 w-9"
          />
        ))}
      </div>
      {/* Supaya pengelola password menyimpannya sebagai satu akun */}
      <input type="text" name="username" autoComplete="username" value="zlftr" readOnly hidden />
      <Field label="Password">
        <FieldInput
          type="password"
          name="password"
          autoComplete="current-password"
          autoFocus
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </Field>
      {error && <Notice className="mt-3" message={{ kind: "err", text: error }} />}
      <ActionButton type="submit" disabled={busy} className="mt-4 w-full">
        Masuk
      </ActionButton>
    </form>
  );
}
