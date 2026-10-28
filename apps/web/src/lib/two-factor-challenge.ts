/**
 * The five-minute token sign-in hands back when an account has TOTP on. It
 * only travels from the sign-in form to the verify step, so it lives in this
 * module's memory: no storage, gone on a reload (the person signs in again).
 */
let challenge: string | null = null;

export function setChallengeToken(token: string | null) {
  challenge = token;
}

export function getChallengeToken(): string | null {
  return challenge;
}
