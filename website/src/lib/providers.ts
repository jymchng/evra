import providersJson from "@/data/providers.json";

export type ApiKind = "openai" | "anthropic" | "codex" | "fake";

export interface Provider {
  name: string;
  title: string;
  api: ApiKind;
  baseUrl?: string;
  aliases?: string[];
  auth?: string;
  apiKeyEnv?: string[];
  models?: string[];
  discoverModels?: boolean;
}

const raw = providersJson.providers as unknown as Record<string, Omit<Provider, "name">>;

export const providers: Provider[] = Object.entries(raw)
  .filter(([name]) => name !== "fake")
  .map(([name, provider]) => ({ name, ...provider }));

export const providerCount = providers.length;

export const localProviders = providers.filter((p) => p.auth === "none" || p.name === "ollama");
export const hostedProviders = providers.filter((p) => p.auth !== "none");

export function authLabel(provider: Provider): string {
  if (provider.auth === "chatgpt-oauth") return "ChatGPT sign-in";
  if (provider.auth === "none") return "No key needed";
  if (provider.auth === "optional") return "Key optional";
  if (provider.apiKeyEnv?.length) return provider.apiKeyEnv[0];
  return "API key";
}

export function apiLabel(api: ApiKind): string {
  switch (api) {
    case "anthropic":
      return "Anthropic Messages";
    case "codex":
      return "Codex subscription";
    case "fake":
      return "Scripted";
    default:
      return "OpenAI-compatible";
  }
}

export const allModels = Array.from(
  new Set(providers.flatMap((p) => p.models ?? [])),
).sort();
