export type Role = "user" | "assistant";

export type AiConfig = {
  id: number;
  name: string;
  baseUrl: string;
  modelName: string;
};

export type PromptTemplate = {
  ID?: number;
  id?: number;
  name?: string;
  content?: string;
  type?: string;
};

export type SessionMessage = {
  role: Role;
  content: string;
  reasoning?: string;
  time?: string;
};

export async function getAiConfigs(): Promise<AiConfig[]> {
  const res = await fetch("/api/ai-configs");
  if (!res.ok) throw new Error(await res.text());
  return await res.json();
}

export async function getPrompts(): Promise<PromptTemplate[]> {
  const res = await fetch("/api/prompts?name=&type=");
  if (!res.ok) throw new Error(await res.text());
  return await res.json();
}

export async function getSession(): Promise<SessionMessage[]> {
  const res = await fetch("/api/session");
  if (!res.ok) throw new Error(await res.text());
  return await res.json();
}

export async function saveSession(messages: SessionMessage[]): Promise<void> {
  const res = await fetch("/api/session", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ messages }),
  });
  if (!res.ok) throw new Error(await res.text());
}

export async function shareText(text: string, title = "AI助手"): Promise<string> {
  const url = URL.createObjectURL(new Blob([text], { type: "text/markdown;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url; link.download = title.replace(/[\\/:*?"<>|]/g, "_") + ".md";
  link.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  return "已导出到本地";
}

