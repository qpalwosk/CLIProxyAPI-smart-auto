// Basic screening only. Never assume that unrecognized text is public.
export function safePrompt(text) {
  return !/(-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|ghp_|github_pat_|AIza)[a-z0-9_-]{16,}|\bBearer\s+\S+|(?:api[_-]?key|password|access_token|cookie|密碼)\s*[:=：]\s*\S+)/i.test(text);
}
