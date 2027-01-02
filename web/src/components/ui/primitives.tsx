import * as React from "react";
import { AlertCircle, CheckCircle2, X } from "lucide-react";
import { cn } from "@/lib/utils";

type ActionButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  tone?: "solid" | "outline" | "ghost" | "danger";
  compact?: boolean;
};

export function ActionButton({
  tone = "solid",
  compact = false,
  className,
  type = "button",
  ...props
}: ActionButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        "inline-flex shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-md font-medium transition disabled:pointer-events-none disabled:opacity-40",
        compact ? "h-9 px-3 text-[13px]" : "h-11 px-5 text-sm",
        tone === "solid" && "metal",
        tone === "outline" && "border border-border text-foreground hover:bg-muted",
        tone === "ghost" && "text-muted-foreground hover:bg-muted hover:text-foreground",
        tone === "danger" && "bg-nolift text-background hover:bg-nolift/85",
        className
      )}
      {...props}
    />
  );
}

export function Panel({
  className,
  ...props
}: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn("rounded-lg panel border border-border text-card-foreground", className)}
      {...props}
    />
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cn("shimmer rounded-md", className)} />;
}

export function StatusPill({
  label,
  muted = false,
}: {
  label: string;
  muted?: boolean;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded px-2 py-0.5 text-xs font-medium",
        muted ? "bg-muted text-muted-foreground" : "bg-foreground text-background"
      )}
    >
      {label}
    </span>
  );
}

export function PageHeader({
  title,
  children,
}: {
  title: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="mb-6 flex min-h-9 flex-wrap items-center justify-between gap-3">
      <h1 className="text-2xl">{title}</h1>
      {children && <div className="flex flex-wrap items-center gap-2">{children}</div>}
    </div>
  );
}

export function Segmented<T extends string | number>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
}) {
  return (
    <div role="group" aria-label={label} className="inline-flex max-w-full overflow-x-auto rounded-md bg-muted p-1">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={value === o.value}
          onClick={() => onChange(o.value)}
          className={cn(
            "h-7 whitespace-nowrap rounded px-3 text-[13px] font-medium transition-colors -outline-offset-2",
            value === o.value
              ? "metal"
              : "text-muted-foreground hover:text-foreground"
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export interface NoticeMessage {
  kind: "ok" | "err";
  text: string;
}

export function Notice({
  message,
  onClose,
  className,
}: {
  message: NoticeMessage;
  onClose?: () => void;
  className?: string;
}) {
  const Icon = message.kind === "ok" ? CheckCircle2 : AlertCircle;
  return (
    <div
      role={message.kind === "ok" ? "status" : "alert"}
      className={cn("flex items-start gap-2.5 rounded-md bg-muted px-3.5 py-2.5 text-sm", className)}
    >
      <Icon className={cn("mt-0.5 h-4 w-4 shrink-0", message.kind === "err" && "text-nolift")} />
      <span className="min-w-0 flex-1 break-words">{message.text}</span>
      {onClose && (
        <button
          type="button"
          onClick={onClose}
          aria-label="Tutup pesan"
          className="mt-0.5 text-muted-foreground hover:text-foreground"
        >
          <X className="h-4 w-4" />
        </button>
      )}
    </div>
  );
}

export function Dialog({
  title,
  onClose,
  className,
  children,
}: {
  title: string;
  onClose: () => void;
  className?: string;
  children: React.ReactNode;
}) {
  const ref = React.useRef<HTMLDialogElement>(null);
  React.useEffect(() => {
    if (!ref.current || ref.current.open) return;
    ref.current.showModal();
    ref.current.querySelector<HTMLElement>("[data-autofocus]")?.focus();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onClose={onClose}
      className={cn(
        "m-auto max-h-[92dvh] w-[calc(100%-2rem)] max-w-md overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground",
        className
      )}
    >
      <div className="mb-4 flex items-start justify-between gap-3">
        <h2 className="min-w-0 break-words text-lg leading-snug">{title}</h2>
        <button
          type="button"
          onClick={onClose}
          aria-label="Tutup"
          className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
      {children}
    </dialog>
  );
}

export function ConfirmDialog({
  title,
  body,
  action,
  tone = "danger",
  onConfirm,
  onClose,
}: {
  title: string;
  body: string;
  action: string;
  tone?: "solid" | "danger";
  onConfirm: () => Promise<void>;
  onClose: () => void;
}) {
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  async function confirm() {
    setBusy(true);
    setError(null);
    try {
      await onConfirm();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Tidak berhasil, coba lagi.");
      setBusy(false);
    }
  }

  return (
    <Dialog title={title} onClose={onClose}>
      <p className="text-sm leading-relaxed text-muted-foreground">{body}</p>
      {error && <Notice className="mt-4" message={{ kind: "err", text: error }} />}
      <div className="mt-6 flex justify-end gap-2">
        <ActionButton tone="ghost" compact onClick={onClose}>
          Batal
        </ActionButton>
        <ActionButton tone={tone} compact disabled={busy} onClick={confirm}>
          {action}
        </ActionButton>
      </div>
    </Dialog>
  );
}

export function Field({
  label,
  className,
  children,
}: {
  label: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <label className={cn("block", className)}>
      <span className="mb-1.5 block text-[13px] font-medium text-muted-foreground">{label}</span>
      {children}
    </label>
  );
}

const fieldClass =
  "w-full rounded-md border border-input bg-card px-3 dark:bg-background text-base text-foreground placeholder:text-muted-foreground/70 sm:text-sm";

export function FieldInput({
  className,
  ...props
}: React.InputHTMLAttributes<HTMLInputElement>) {
  return <input className={cn(fieldClass, "h-10", className)} {...props} />;
}

export function FieldTextarea({
  className,
  ...props
}: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={cn(fieldClass, "min-h-[112px] py-2.5", className)} {...props} />;
}

export function FieldSelect({
  className,
  ...props
}: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return <select className={cn(fieldClass, "h-9 px-2", className)} {...props} />;
}
