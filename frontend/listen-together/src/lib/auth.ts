import { API_BASE } from "./config";

export type AuthCredentials = { username: string; password: string };
export type RegistrationData = AuthCredentials & { email: string };

export type AuthResponse = {
  token?: string;
  user?: { username?: string };
  [key: string]: unknown;
};

export async function submitAuth<T>(path: string, body: T): Promise<AuthResponse> {
  let response: Response;
  try {
    response = await fetch(`${API_BASE}/${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new Error("Could not reach the server. Check your connection and try again.");
  }

  const data: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const payload = data && typeof data === "object" ? data as Record<string, unknown> : {};
    const detail = payload.detail ?? payload.message ?? payload.error;
    throw new Error(typeof detail === "string" ? detail : response.status === 401
      ? "Invalid username or password."
      : "The request failed. Please try again.");
  }

  return data && typeof data === "object" ? data as AuthResponse : {};
}
