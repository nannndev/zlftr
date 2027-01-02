import { useState } from "react";
import { Moon, Sun } from "lucide-react";

const root = document.documentElement;

export function ThemeToggle() {
  const [dark, setDark] = useState(() => root.classList.contains("dark"));
  const Icon = dark ? Sun : Moon;

  function toggle() {
    const next = !dark;
    setDark(next);
    try {
      // Kunci ini juga dibaca skrip di index.html
      localStorage.setItem("zlftr:theme", next ? "dark" : "light");
    } catch {
      // mode privat: pilihan berlaku sampai halaman dimuat ulang
    }
    const apply = () => void root.classList.toggle("dark", next);
    if (
      "startViewTransition" in document &&
      !window.matchMedia("(prefers-reduced-motion: reduce)").matches
    ) {
      document.startViewTransition(apply);
    } else {
      apply();
    }
  }

  return (
    <button
      type="button"
      onClick={toggle}
      className="mr-3 flex items-center gap-3 rounded-md p-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground md:mx-0 md:mt-1 md:px-3"
    >
      <Icon className="h-5 w-5 md:h-4 md:w-4" />
      <span className="sr-only md:not-sr-only">{dark ? "Tema terang" : "Tema gelap"}</span>
    </button>
  );
}
