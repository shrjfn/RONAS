/** Shapes `GET /api/v1/progress` returns. Timestamps are RFC3339 strings. */
export type MoodPoint = { id: string; score: number; note: string | null; createdAt: string };
export type Goal = { id: string; title: string; status: "active" | "done"; createdAt: string };

/** One row of `GET /api/v1/therapist/clients`. */
export type TherapistClient = { clientId: string; name: string; sharing: boolean };
