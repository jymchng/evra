import Link from "next/link";
import { CodeBlock } from "@/components/code-block";
import { SectionHeading } from "@/components/section-heading";
import { LiquidGlassCard } from "@/components/ui/liquid-glass-card";
import { LiquidGlassButton } from "@/components/ui/liquid-glass-button";
import { Download, KeyRound, Play, ServerCog } from "lucide-react";
import { Reveal, RevealGroup, RevealItem } from "@/components/reveal";

const install = `curl -fsSL https://raw.githubusercontent.com/jymchng/onlybash/main/install.sh | sh`;

const start = `$ onlybash auth login        # sign in, or export a key
$ onlybash                     # the TUI
$ onlybash -p "list the files" # print and exit
$ onlybash --bg "run tests"    # background session`;

const daemon = `$ onlybash status | restart | stop
$ onlybash doctor              # check settings, daemon, provider
$ onlybash server --addr :8080
$ onlybash attach ID|NAME      # open a running session`;

const cards = [
  {
    icon: Download,
    title: "Verified installer",
    body: "Downloads the latest release, verifies it against checksums.txt, installs to ~/.local/bin. Pin with ONLYBASH_VERSION.",
  },
  {
    icon: KeyRound,
    title: "Any provider",
    body: "ChatGPT subscription sign-in or any API key. Providers are data in settings.json — override or add your own.",
  },
  {
    icon: Play,
    title: "Zero-setup start",
    body: "Bare onlybash opens the TUI and starts a per-user daemon on demand, sharing sessions and agents across windows.",
  },
  {
    icon: ServerCog,
    title: "Sessions everywhere",
    body: "Background a session with --bg, list it with agents, reattach from another terminal with attach. The daemon keeps them alive.",
  },
];

export function InstallSection() {
  return (
    <section id="install" className="scroll-mt-28 px-4 py-20 sm:px-6">
      <div className="mx-auto max-w-6xl">
        <Reveal>
        <SectionHeading
          eyebrow="Install"
          title={
            <>
              One binary. <span className="text-gradient">Every surface.</span>
            </>
          }
          description="The installer, the daemon, the TUI and the API server are the same Go binary — verified downloads, no runtime to configure."
        />
        </Reveal>

        <div className="mt-12 grid min-w-0 grid-cols-1 items-start gap-4 lg:grid-cols-[1.05fr_0.95fr]">
          <div className="min-w-0 space-y-3">
            <CodeBlock code={install} label="install.sh" prompt="$" />
            <CodeBlock code={start} label="quick start" />
            <CodeBlock code={daemon} label="daemon & server" />
          </div>

          <RevealGroup className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
            {cards.map((c) => (
              <RevealItem key={c.title}>
              <LiquidGlassCard className="h-full p-5">
                <c.icon className="size-5 text-foreground" />
                <h3 className="mt-3 text-sm font-medium text-foreground">{c.title}</h3>
                <p className="mt-2 text-[13px] leading-6 text-muted">{c.body}</p>
              </LiquidGlassCard>
              </RevealItem>
            ))}
          </RevealGroup>
        </div>

        <LiquidGlassCard
          className="mt-6 flex flex-col items-start justify-between gap-4 p-6 sm:flex-row sm:items-center"
          tint="rose"
          blur="lg"
        >
          <div>
            <h3 className="font-[family-name:var(--font-display)] text-lg font-semibold text-foreground">
              Read the specs, then build on the API.
            </h3>
            <p className="mt-1 text-sm text-muted">
              Architecture, protocol, API and TUI docs live in the repository.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Link href="/docs">
              <LiquidGlassButton tone="accent">Open docs</LiquidGlassButton>
            </Link>
            <a
              href="https://github.com/jymchng/onlybash"
              target="_blank"
              rel="noreferrer"
            >
              <LiquidGlassButton>GitHub</LiquidGlassButton>
            </a>
          </div>
        </LiquidGlassCard>
      </div>
    </section>
  );
}
