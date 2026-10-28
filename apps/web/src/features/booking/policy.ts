// Cancellation policy (PRD 4.2): the therapist picks how many hours before a
// session a client cancel forfeits the payment. The API applies the rule; the
// form only needs the upper bound it accepts.

export const MAX_CANCELLATION_WINDOW_HOURS = 168; // one week
