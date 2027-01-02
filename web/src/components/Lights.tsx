import { X } from "lucide-react";
import { PlatformIcon } from "@/components/PlatformIcon";
import { JOB_STATUS_LABEL, PLATFORM_LABEL, PublishJob } from "@/lib/api";
import { cn } from "@/lib/utils";

/** Lampu juri angkat besi: putih = tayang, merah = gagal, kosong = belum diangkat. */
export function Lamp({
  status,
  className,
  delay = 0,
}: {
  status: PublishJob["status"];
  className?: string;
  delay?: number;
}) {
  return (
    <span
      aria-hidden
      style={{ animationDelay: `${delay}ms` }}
      className={cn(
        "lamp flex shrink-0 items-center justify-center rounded-full",
        status === "published" && "lamp-on light-on",
        status === "failed" && "lamp-failed light-on",
        (status === "processing" || status === "polling") && "lamp-busy animate-pulse",
        className
      )}
    >
      {status === "failed" && <X className="h-3.5 w-3.5" strokeWidth={3} />}
    </span>
  );
}

export function Lights({ jobs }: { jobs: PublishJob[] }) {
  return (
    <ul className="flex flex-wrap gap-2.5">
      {jobs.map((job, i) => {
        const label = `${PLATFORM_LABEL[job.platform]} ${job.account_name}: ${JOB_STATUS_LABEL[job.status]}`;
        return (
          <li key={job.id} title={label} className="flex w-7 flex-col items-center gap-1">
            <span className="sr-only">{label}</span>
            <Lamp status={job.status} delay={i * 90} className="h-6 w-6" />
            <PlatformIcon platform={job.platform} mono className="mt-0.5 h-3.5 w-3.5 text-muted-foreground" />
          </li>
        );
      })}
    </ul>
  );
}
