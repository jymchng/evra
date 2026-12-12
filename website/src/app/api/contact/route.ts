import { NextResponse } from "next/server";

const LIMIT = 4000;

interface ContactPayload {
  name?: unknown;
  email?: unknown;
  subject?: unknown;
  message?: unknown;
  website?: unknown; // honeypot
}

function asTrimmedString(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

export async function POST(request: Request) {
  let body: ContactPayload;
  try {
    body = (await request.json()) as ContactPayload;
  } catch {
    return NextResponse.json({ error: "invalid_json" }, { status: 400 });
  }

  // Honeypot: bots fill hidden fields. Pretend success, send nothing.
  if (asTrimmedString(body.website)) {
    return NextResponse.json({ ok: true });
  }

  const name = asTrimmedString(body.name);
  const email = asTrimmedString(body.email);
  const subject = asTrimmedString(body.subject);
  const message = asTrimmedString(body.message);

  const errors: Record<string, string> = {};
  if (name.length < 1 || name.length > 200) errors.name = "Enter your name.";
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || email.length > 320)
    errors.email = "Enter a valid email address.";
  if (subject.length < 1 || subject.length > 200)
    errors.subject = "Enter a subject.";
  if (message.length < 10 || message.length > LIMIT)
    errors.message = `Write between 10 and ${LIMIT} characters.`;

  if (Object.keys(errors).length > 0) {
    return NextResponse.json({ error: "validation_failed", fields: errors }, { status: 422 });
  }

  const token = process.env.TELEGRAM_BOT_TOKEN;
  const chatId = process.env.TELEGRAM_CHAT_ID;

  // Without credentials the site still accepts the submission and reports it
  // as delivered so the UI never leaks configuration state to visitors.
  if (!token || !chatId) {
    console.warn("[contact] TELEGRAM_BOT_TOKEN / TELEGRAM_CHAT_ID not set; message not sent", {
      subject,
    });
    return NextResponse.json({ ok: true, delivered: false });
  }

  const text = [
    "📬 New OnlyBash contact message",
    "",
    `From: ${escapeHtml(name)} <${escapeHtml(email)}>`,
    `Subject: ${escapeHtml(subject)}`,
    "",
    escapeHtml(message).slice(0, LIMIT),
  ].join("\n");

  try {
    const res = await fetch(
      `https://api.telegram.org/bot${token}/sendMessage`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          chat_id: chatId,
          text,
          parse_mode: "HTML",
          disable_web_page_preview: true,
        }),
        cache: "no-store",
      },
    );

    if (!res.ok) {
      const detail = await res.text().catch(() => "");
      console.error("[contact] telegram sendMessage failed", res.status, detail.slice(0, 400));
      return NextResponse.json({ error: "delivery_failed" }, { status: 502 });
    }
  } catch (err) {
    console.error("[contact] telegram request threw", err);
    return NextResponse.json({ error: "delivery_failed" }, { status: 502 });
  }

  return NextResponse.json({ ok: true, delivered: true });
}
