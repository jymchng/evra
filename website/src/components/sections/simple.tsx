import { Reveal, RevealGroup, RevealItem } from "@/components/reveal";
import { LiquidGlassCard } from "@/components/ui/liquid-glass-card";
import { SectionHeading } from "@/components/section-heading";
import {
  RuntimeHeartbeat,
  ToolOrbitIndicator,
  TracePathDraw,
  TokenStreamShimmer,
} from "@/components/motion/agentic-motion";

/**
 * The complete tool set — nothing else is wired into the runtime.
 * Keep this list in sync with REQUIREMENTS.md.
 */
const tools = [
  { name: "bash", detail: "Run a shell command now, or background it.", glyph: "bash" },
  { name: "read / write / edit", detail: "Files in the workspace, edited in place.", glyph: "trace" },
  { name: "task", detail: "Spawn a subagent with its own workspace and halved budget.", glyph: "orbit" },
  { name: "ask_user_question", detail: "Pause and ask a human instead of guessing.", glyph: "shimmer" },
  { name: "send_message", detail: "Deliver a message to another session.", glyph: "trace" },
  { name: "web_search / web_fetch", detail: "Search the web or read a URL.", glyph: "orbit" },
  { name: "skill / transcript", detail: "Load a project skill; edit the model's own memory.", glyph: "bash" },
] as const;

function Glyph({ kind }: { kind: (typeof tools)[number]["glyph"] }) {
  const common = "mx-auto flex h-8 items-center justify-center text-foreground";
  switch (kind) {
    case "bash":
      return <RuntimeHeartbeat className={common} />;
    case "orbit":
      return <ToolOrbitIndicator className={common} />;
    case "shimmer":
      return <TokenStreamShimmer className={`${common} w-12`} />;
    default:
      return <TracePathDraw className={`${common} w-16`} />;
  }
}

export function SimpleSection() {
  return (
    <section id="simple" className="scroll-mt-28 px-4 py-16 sm:px-6 sm:py-20">
      <div className="mx-auto max-w-6xl">
        <Reveal>
          <SectionHeading
            align="center"
            eyebrow="Keep it simple"
            title={
              <>
              A short tool set. <span className="text-gradient">No filler.</span>
              </>
            }
            description="Run a shell, touch files, delegate, talk to agents, ask a person, search, fetch. Everything else — planning, retries, structure — is the model's job, and limits are enforced by the sandbox, the budget and approvals."
          />
        </Reveal>

        <RevealGroup
          className="mt-10 grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4"
          stagger={0.05}
        >
          {tools.map((t) => (
            <RevealItem key={t.name}>
              <LiquidGlassCard className="h-full p-4">
                <Glyph kind={t.glyph} />
                <p className="mt-2.5 truncate font-mono text-[13px] font-medium text-foreground">
                  {t.name}
                </p>
                <p className="mt-1 text-[12px] leading-5 text-muted">{t.detail}</p>
              </LiquidGlassCard>
            </RevealItem>
          ))}
          <RevealItem>
            <LiquidGlassCard className="flex h-full flex-col justify-center p-4" tint="rose">
              <p className="font-[family-name:var(--font-display)] text-2xl font-semibold text-foreground">
                5
              </p>
              <p className="mt-1 text-[12px] leading-5 text-muted">
                groups, covering every built-in tool. Not a plugin zoo.
              </p>
            </LiquidGlassCard>
          </RevealItem>
        </RevealGroup>
      </div>
    </section>
  );
}
