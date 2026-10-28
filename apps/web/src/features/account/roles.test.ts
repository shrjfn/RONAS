import { describe, expect, it } from "vitest";
import { isStaff, landingFor } from "./roles";

describe("landingFor", () => {
  it("sends staff to the admin cockpit and never to an onboarding screen", () => {
    expect(landingFor("admin")).toBe("/admin");
    expect(landingFor("super_admin")).toBe("/admin");
  });

  it("sends clients and therapists to their dashboard", () => {
    expect(landingFor("client")).toBe("/dashboard");
    expect(landingFor("therapist")).toBe("/dashboard");
  });

  it("falls back to the dashboard shell, which decides for an unknown role", () => {
    expect(landingFor(undefined)).toBe("/dashboard");
  });

  it("agrees with isStaff", () => {
    for (const role of ["client", "therapist", "admin", "super_admin"] as const) {
      expect(landingFor(role) === "/admin").toBe(isStaff(role));
    }
  });
});
