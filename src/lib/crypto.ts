import "server-only";
import { createCipheriv, createDecipheriv, createHash, randomBytes } from "node:crypto";

/**
 * At-rest encryption for sensitive client content (mood notes, goal titles,
 * supportive messages). AES-256-GCM with a key from DATA_ENCRYPTION_KEY.
 * Ciphertext format: base64(iv | authTag | ciphertext), prefixed "v1:".
 *
 * In local dev without the env var a deterministic dev-only key is derived
 * so the app still runs; production MUST set DATA_ENCRYPTION_KEY.
 */

function key(): Buffer {
  const secret = process.env.DATA_ENCRYPTION_KEY;
  if (secret) return createHash("sha256").update(secret).digest();
  if (process.env.NODE_ENV === "production") {
    throw new Error("DATA_ENCRYPTION_KEY is required in production");
  }
  return createHash("sha256").update("roshan-dev-only-key").digest();
}

export function encrypt(plaintext: string): string {
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key(), iv);
  const ct = Buffer.concat([cipher.update(plaintext, "utf8"), cipher.final()]);
  return `v1:${Buffer.concat([iv, cipher.getAuthTag(), ct]).toString("base64")}`;
}

export function decrypt(stored: string): string {
  if (!stored.startsWith("v1:")) throw new Error("Unknown ciphertext version");
  const raw = Buffer.from(stored.slice(3), "base64");
  const iv = raw.subarray(0, 12);
  const tag = raw.subarray(12, 28);
  const ct = raw.subarray(28);
  const decipher = createDecipheriv("aes-256-gcm", key(), iv);
  decipher.setAuthTag(tag);
  return Buffer.concat([decipher.update(ct), decipher.final()]).toString("utf8");
}
