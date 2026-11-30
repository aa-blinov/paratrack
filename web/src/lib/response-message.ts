import { translate } from "@/i18n"

// The server answers a failed request with JSON {"error": "..."}, and older
// routes with a short HTML or text body. The person sees the message, not the
// markup or the braces around it.
export async function responseMessage(response: Response): Promise<string> {
  const body = (await response.text()).trim()
  if (!body) return response.statusText || "Request failed"
  try {
    const parsed = JSON.parse(body) as { error?: unknown }
    if (typeof parsed.error === "string" && parsed.error) return parsed.error
  } catch {
    // not JSON: fall through to the markup or text
  }
  const text = body.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim()
  // A body that is only the status line — "500 Internal Server Error" — is
  // the server's words, not the product's: a person reading it in a red band
  // learns nothing they can act on. The band says what to do instead.
  if (!text || text === `${response.status} ${response.statusText}`.trim() || /^\d{3}\b/.test(text) && text.length < 80) {
    return translate(documentLang(), "err.serverAnswer")
  }
  return text
}

function documentLang(): string {
  if (typeof document === "undefined") return "ru"
  return document.documentElement.lang === "en" ? "en" : "ru"
}

// fetch rejects with a TypeError when the request never left the browser, and
// that message ("Failed to fetch") is English on every screen. The caller
// swaps it for a phrase of its own language.
export function isNetworkError(cause: unknown): boolean {
  return typeof cause === "object" && cause !== null && (cause as { name?: unknown }).name === "TypeError"
}
