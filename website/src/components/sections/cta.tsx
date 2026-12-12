import Link from "next/link";
import { ArrowRight, BookOpen, MessageCircle } from "lucide-react";
import { LiquidGlassCard } from "@/components/ui/liquid-glass-card";
import { LiquidGlassButton } from "@/components/ui/liquid-glass-button";
import { Reveal } from "@/components/reveal";

export function CtaSection() {
  return (
    <section className="px-4 py-16 sm:px-6 sm:py-24">
      <div className="mx-auto max-w-5xl">
        <Reveal>
          <LiquidGlassCard
            blur="lg"
            tint="rose"
            className="relative overflow-hidden rounded-[2rem] px-6 py-12 text-center sm:px-16 sm:py-16"
          >
            <div
              aria-hidden
              className="pointer-events-none absolute inset-x-0 -top-32 mx-auto h-64 w-[36rem] max-w-full rounded-full bg-[var(--sheen-color)] blur-3xl opacity-60"
            />
            <p className="text-[11px] font-semibold uppercase tracking-[0.18em] text-muted">
              Read the source, run the binary
            </p>
            <h2 className="mx-auto mt-3 max-w-2xl font-[family-name:var(--font-display)] text-3xl font-semibold tracking-[-0.03em] text-foreground sm:text-[2.6rem] sm:leading-[1.08]">
              Give your agents a shell,
              <br className="hidden sm:block" /> not a workflow.
            </h2>
            <p className="mx-auto mt-4 max-w-xl text-base leading-7 text-muted">
              One Go binary, twenty-one providers, a sandbox and a meter. Install
              it in a minute or read every line first.
            </p>
            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <Link href="/#install">
                <LiquidGlassButton size="lg" tone="accent">
                  Install OnlyBash <ArrowRight className="size-4" />
                </LiquidGlassButton>
              </Link>
              <Link href="/guides">
                <LiquidGlassButton size="lg">
                  <BookOpen className="size-4" /> Read the guides
                </LiquidGlassButton>
              </Link>
              <Link href="/contact">
                <LiquidGlassButton size="lg">
                  <MessageCircle className="size-4" /> Talk to us
                </LiquidGlassButton>
              </Link>
            </div>
            <p className="mt-6 font-mono text-[11px] text-muted/80">
              MIT licensed · Free to use · No account required
            </p>
          </LiquidGlassCard>
        </Reveal>
      </div>
    </section>
  );
}
