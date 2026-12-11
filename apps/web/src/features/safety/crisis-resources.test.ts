import { describe, expect, it } from "vitest";
import { COUNTRY_RESOURCES, countryForZone, resourcesFor } from "./crisis-resources";

describe("crisis resources", () => {
  it("gives every country an emergency number and at least one crisis line", () => {
    for (const c of COUNTRY_RESOURCES) {
      expect(c.emergency).toMatch(/^\d{3}$/);
      expect(c.lines.length).toBeGreaterThan(0);
      for (const line of c.lines) {
        expect(line.tel).toMatch(/^\+?\d{3,15}$/);
        expect(line.display.replace(/\D/g, "")).toBe(line.tel.replace(/\D/g, ""));
      }
    }
  });

  it("covers the audit's minimum set", () => {
    for (const code of ["DE", "GB", "US", "CA"]) expect(resourcesFor(code)).not.toBeNull();
  });

  it("maps zones to countries and falls back to null", () => {
    expect(countryForZone("Europe/Berlin")).toBe("DE");
    expect(countryForZone("Europe/London")).toBe("GB");
    expect(countryForZone("America/Los_Angeles")).toBe("US");
    expect(countryForZone("America/Toronto")).toBe("CA");
    expect(countryForZone("Australia/Sydney")).toBe("AU");
    expect(countryForZone("Asia/Dubai")).toBeNull();
    expect(countryForZone("")).toBeNull();
    expect(resourcesFor(null)).toBeNull();
  });
});
