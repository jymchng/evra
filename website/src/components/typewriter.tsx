"use client";
import * as React from "react";
import { cn } from "@/lib/utils";

export interface TypewriterProps {
  words: string[];
  typeMs?: number;
  deleteMs?: number;
  holdMs?: number;
  loop?: boolean;
  className?: string;
}

const REDUCED_QUERY = "(prefers-reduced-motion: reduce)";

/** Reads the media query without branching the server render. */
function usePrefersReducedMotion(): boolean {
  return React.useSyncExternalStore(
    (onChange) => {
      const mq = window.matchMedia(REDUCED_QUERY);
      mq.addEventListener("change", onChange);
      return () => mq.removeEventListener("change", onChange);
    },
    () => window.matchMedia(REDUCED_QUERY).matches,
    () => false,
  );
}

/**
 * Types and deletes words in place.
 *
 * The longest word is rendered invisibly to reserve the full width, so the
 * surrounding line never re-wraps — the "vibration" a shrinking inline element
 * causes. Server and first client render both show an empty string, so there
 * is no hydration mismatch.
 */
export function Typewriter({ words, typeMs = 70, deleteMs = 35, holdMs = 1400, loop = true, className }: TypewriterProps) {
  const reduce = usePrefersReducedMotion();
  const [wordIndex, setWordIndex] = React.useState(0);
  const [length, setLength] = React.useState(0);
  const [deleting, setDeleting] = React.useState(false);
  const word = words[wordIndex] ?? "";

  const longest = React.useMemo(
    () => words.reduce((a, b) => (b.length > a.length ? b : a), ""),
    [words],
  );

  React.useEffect(() => {
    if (reduce || words.length === 0) return;

    let delay = deleting ? deleteMs : typeMs;
    if (!deleting && length === word.length) delay = holdMs;
    const timer = setTimeout(() => {
      if (!deleting && length < word.length) setLength(length + 1);
      else if (!deleting) {
        if (words.length > 1 && (loop || wordIndex < words.length - 1)) setDeleting(true);
      } else if (length > 0) setLength(length - 1);
      else {
        setDeleting(false);
        setWordIndex((wordIndex + 1) % words.length);
      }
    }, delay);
    return () => clearTimeout(timer);
  }, [reduce, words, word, wordIndex, length, deleting, typeMs, deleteMs, holdMs, loop]);

  const shown = reduce ? word : word.slice(0, length);

  return (
    <span className={cn("relative inline-block whitespace-nowrap align-baseline", className)}>
      <span className="sr-only">{words.join(", ")}</span>

      {/* Reserves the widest state so the line never re-wraps. */}
      <span aria-hidden className="invisible">
        {longest}
      </span>

      <span aria-hidden className="absolute inset-0 flex items-center">
        <span className="whitespace-nowrap">{shown}</span>
        {!reduce && (
          <span className="ml-0.5 inline-block h-[1.05em] w-[2px] animate-pulse bg-current motion-reduce:animate-none" />
        )}
      </span>
    </span>
  );
}
