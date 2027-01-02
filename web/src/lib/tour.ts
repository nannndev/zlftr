import { driver } from "driver.js";
import "driver.js/dist/driver.css";

const STEPS: [target: string, title: string, description: string][] = [
  ["video", "Mulai dari video", "Jatuhkan file di bingkai ini. zlftr menyesuaikannya ke 9:16 secara otomatis."],
  ["targets", "Pilih akun tujuan", "Centang satu atau beberapa akun. Tiap akun punya pengaturan visibilitas sendiri."],
  ["timing", "Tentukan waktunya", "Tayangkan sekarang, atau jadwalkan dan biarkan zlftr yang mengirim."],
  ["queue", "Pantau di Antrean", "Setiap akun punya satu lampu. Putih berarti tayang, merah berarti gagal."],
  ["analytics", "Lihat hasilnya", "Tayangan, suka, dan interaksi dari semua platform terkumpul di Performa."],
  ["accounts", "Hubungkan akun", "Kalau belum ada akun, mulai dari sini. Satu platform boleh punya banyak akun."],
  ["guide", "Butuh bantuan lagi?", "Panduan lengkap dan tur ini selalu ada di sini."],
];

export function startTour() {
  driver({
    animate: !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
    showProgress: true,
    progressText: "{{current}} dari {{total}}",
    nextBtnText: "Lanjut",
    prevBtnText: "Kembali",
    doneBtnText: "Selesai",
    popoverClass: "zlftr-tour",
    overlayOpacity: 0.75,
    stagePadding: 6,
    stageRadius: 10,
    steps: STEPS.map(([target, title, description]) => ({
      element: `[data-tour="${target}"]`,
      popover: { title, description },
    })),
  }).drive();
}
