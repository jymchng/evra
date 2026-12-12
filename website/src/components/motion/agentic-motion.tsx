"use client";

/**
 * cpnui `agentic-motion-*` animations, adapted to the site's monochrome theme.
 * Each pauses when inactive and honours prefers-reduced-motion, as the
 * originals do.
 */

const stageCss = (name: string) =>
  `[data-active="false"] .${name}__stage,[data-active="false"] .${name}__stage *{animation-play-state:paused!important}` +
  `@media(prefers-reduced-motion:reduce){.${name}__stage,.${name}__stage *{animation:none!important;transition:none!important;transform:none!important;filter:none!important}}`;

/* ---------- runtime-heartbeat ---------- */
const heartbeat = "am-heartbeat";
const heartbeatCss =
  `@keyframes ${heartbeat}-k{0%,100%{opacity:.38;transform:scale(.72)}50%{opacity:.95;transform:scale(1.1)}}` +
  `.${heartbeat}__pulse{animation:${heartbeat}-k 1.7s ease-in-out infinite}` +
  `.${heartbeat}__ring{animation:${heartbeat}-k 1.7s ease-out infinite}` +
  stageCss(heartbeat);

export function RuntimeHeartbeat({ active = true, className }: { active?: boolean; className?: string }) {
  return (
    <span
      role="img"
      aria-label="Agent runtime heartbeat"
      data-active={active ? "true" : "false"}
      className={className}
    >
      <style>{heartbeatCss}</style>
      <span className={`relative grid size-8 place-items-center ${heartbeat}__stage`}>
        <i className={`${heartbeat}__ring absolute size-7 rounded-full border border-foreground/25`} />
        <i className={`${heartbeat}__pulse size-3 rounded-full bg-foreground/85`} />
      </span>
    </span>
  );
}

/* ---------- tool-orbit-indicator ---------- */
const orbit = "am-orbit";
const orbitCss =
  `@keyframes ${orbit}-k{to{transform:rotate(360deg)}}` +
  `.${orbit}__ring{animation:${orbit}-k 2.04s linear infinite;transform-origin:center}` +
  stageCss(orbit);

export function ToolOrbitIndicator({ active = true, className }: { active?: boolean; className?: string }) {
  return (
    <span
      role="img"
      aria-label="Run waiting on a tool"
      data-active={active ? "true" : "false"}
      className={className}
    >
      <style>{orbitCss}</style>
      <span className={`relative grid size-8 place-items-center ${orbit}__stage`}>
        <i className={`${orbit}__ring absolute size-7 rounded-full border border-dashed border-foreground/30`}>
          <b className="absolute -top-[3px] left-1/2 size-1.5 -translate-x-1/2 rounded-full bg-foreground/80" />
        </i>
        <i className="size-3 rounded-full border-2 border-foreground/50" />
      </span>
    </span>
  );
}

/* ---------- trace-path-draw ---------- */
const trace = "am-trace";
const traceCss =
  `@keyframes ${trace}-k{to{stroke-dashoffset:-80}}` +
  `.${trace}__path{stroke-dasharray:8 5;animation:${trace}-k 1.7s linear infinite}` +
  stageCss(trace);

export function TracePathDraw({ active = true, className }: { active?: boolean; className?: string }) {
  return (
    <span
      role="img"
      aria-label="A trace across planner, tool and response"
      data-active={active ? "true" : "false"}
      className={className}
    >
      <style>{traceCss}</style>
      <svg viewBox="0 0 180 60" aria-hidden className={`h-9 w-full ${trace}__stage`}>
        <path
          d="M8 46 C38 46 35 14 66 18 S98 49 125 34 S152 12 172 16"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          className={`${trace}__path`}
        />
        <circle cx="66" cy="18" r="3.5" fill="currentColor" />
        <circle cx="125" cy="34" r="3" fill="currentColor" />
      </svg>
    </span>
  );
}

/* ---------- token-stream-shimmer ---------- */
const shimmer = "am-shimmer";
const shimmerCss =
  `@keyframes ${shimmer}-k{0%{background-position:130% 0}100%{background-position:-130% 0}}` +
  `.${shimmer}__shine{animation:${shimmer}-k 1.7s ease-in-out infinite;background-size:240% 100%}` +
  stageCss(shimmer);

export function TokenStreamShimmer({
  active = true,
  className,
}: {
  active?: boolean;
  className?: string;
}) {
  // A moving highlight for text being generated token by token.
  const grad = (a: number) =>
    `linear-gradient(90deg, rgba(0,0,0,${a * 0.25}) 0%, rgba(0,0,0,${a}) 50%, rgba(0,0,0,${a * 0.25}) 100%)`;
  return (
    <span
      role="img"
      aria-label="Tokens streaming"
      data-active={active ? "true" : "false"}
      className={className}
    >
      <style>{shimmerCss}</style>
      <span className={`flex w-full flex-col gap-1.5 ${shimmer}__stage`}>
        <i
          className={`${shimmer}__shine block h-1.5 rounded-full bg-foreground/[0.12]`}
          style={{ backgroundImage: grad(0.22) }}
        />
        <i
          className={`${shimmer}__shine block h-1.5 w-3/4 rounded-full bg-foreground/[0.12]`}
          style={{ backgroundImage: grad(0.18), animationDelay: "120ms" }}
        />
        <i
          className={`${shimmer}__shine block h-1.5 w-1/2 rounded-full bg-foreground/[0.12]`}
          style={{ backgroundImage: grad(0.14), animationDelay: "240ms" }}
        />
      </span>
    </span>
  );
}
