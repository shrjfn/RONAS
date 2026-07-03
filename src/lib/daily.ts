import "server-only";

/**
 * Daily.co REST helpers. Rooms are private and created server-side only;
 * clients never talk to the Daily REST API directly (see CLAUDE.md).
 * Without DAILY_API_KEY (local dev) room creation returns null and the
 * session page explains that video is not configured.
 */

const DAILY_API = "https://api.daily.co/v1";

function apiKey() {
  return process.env.DAILY_API_KEY ?? null;
}

async function dailyFetch(path: string, body: unknown) {
  const key = apiKey();
  if (!key) return null;
  const res = await fetch(`${DAILY_API}${path}`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${key}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    // Never include booking/user details here — status only.
    throw new Error(`Daily API ${path} failed with status ${res.status}`);
  }
  return res.json();
}

export type SessionFormat = "video" | "audio" | "chat";

/**
 * Create a private, non-recorded room for a session.
 * The room only admits token holders and expires shortly after the session.
 * The client's chosen format shapes the room: audio sessions start with
 * cameras off, chat sessions with cameras and mics off (in-room text chat
 * is always available). Knocking is on so anyone without a token waits for
 * the therapist (room owner) to admit them.
 */
export async function createSessionRoom(opts: {
  startsAt: Date;
  durationMin: number;
  format?: SessionFormat;
}): Promise<{ url: string; name: string } | null> {
  const format = opts.format ?? "video";
  const nbf = Math.floor(opts.startsAt.getTime() / 1000) - 15 * 60;
  const exp = Math.floor(opts.startsAt.getTime() / 1000) + (opts.durationMin + 30) * 60;
  const room = await dailyFetch("/rooms", {
    privacy: "private",
    properties: {
      nbf,
      exp,
      enable_prejoin_ui: true,
      enable_screenshare: false,
      enable_chat: true,
      enable_knocking: true,
      start_video_off: format !== "video",
      start_audio_off: format === "chat",
      eject_at_room_exp: true,
    },
  });
  if (!room) return null;
  return { url: room.url as string, name: room.name as string };
}

/**
 * Create a private, non-recorded multi-party room for a group session
 * (PRD 4.7). Same privacy posture as 1:1 rooms; the facilitator joins as
 * owner and admits knockers.
 */
export async function createGroupRoom(opts: {
  startsAt: Date;
  durationMin: number;
}): Promise<{ url: string; name: string } | null> {
  const nbf = Math.floor(opts.startsAt.getTime() / 1000) - 15 * 60;
  const exp = Math.floor(opts.startsAt.getTime() / 1000) + (opts.durationMin + 30) * 60;
  const room = await dailyFetch("/rooms", {
    privacy: "private",
    properties: {
      nbf,
      exp,
      enable_prejoin_ui: true,
      enable_screenshare: false,
      enable_chat: true,
      enable_knocking: true,
      eject_at_room_exp: true,
    },
  });
  if (!room) return null;
  return { url: room.url as string, name: room.name as string };
}

/** Mint a short-lived meeting token for one participant of a private room. */
export async function createMeetingToken(opts: {
  roomName: string;
  userName: string;
  isTherapist: boolean;
  expiresAt: Date;
}): Promise<string | null> {
  const token = await dailyFetch("/meeting-tokens", {
    properties: {
      room_name: opts.roomName,
      user_name: opts.userName,
      is_owner: opts.isTherapist,
      exp: Math.floor(opts.expiresAt.getTime() / 1000),
    },
  });
  return token ? (token.token as string) : null;
}

/** Room name is the last path segment of the Daily room URL. */
export function roomNameFromUrl(url: string): string {
  return new URL(url).pathname.split("/").filter(Boolean).pop() ?? "";
}
