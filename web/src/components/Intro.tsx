import { ActionButton, Dialog } from "@/components/ui/primitives";
import { PlatformIcon } from "@/components/PlatformIcon";
import { PlatformName } from "@/lib/api";

const PLATFORMS: PlatformName[] = ["instagram", "tiktok", "youtube"];

export function Intro({ onClose, onTour }: { onClose: () => void; onTour: () => void }) {
  return (
    <Dialog title="Unggah sekali, tayang di semua akun" onClose={onClose} className="max-w-lg p-7">
      <ul aria-hidden className="flex justify-center gap-7 py-8">
        {PLATFORMS.map((platform, i) => (
          <li key={platform} className="flex flex-col items-center gap-4">
            <span className="lamp h-14 w-14 rounded-full">
              <span
                className="lamp-on light-on block h-full w-full rounded-full"
                style={{ animationDelay: `${500 + i * 350}ms` }}
              />
            </span>
            <PlatformIcon platform={platform} className="h-6 w-6" />
          </li>
        ))}
      </ul>
      <p className="text-[15px] leading-relaxed text-muted-foreground">
        zlftr menyiapkan videonya, mengirimnya sesuai jadwal, dan mencoba lagi kalau gagal. Lampu
        putih berarti video sudah tayang di akun itu.
      </p>
      <div className="mt-7 flex flex-wrap justify-end gap-2">
        <ActionButton tone="ghost" onClick={onClose}>
          Lewati
        </ActionButton>
        <ActionButton data-autofocus onClick={onTour}>
          Mulai tur
        </ActionButton>
      </div>
    </Dialog>
  );
}
