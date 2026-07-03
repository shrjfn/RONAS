import { describe, expect, it } from "vitest";
import { matchesCrisisKeywords } from "./crisis-keywords";

describe("crisis keyword screen", () => {
  it("flags English crisis language", () => {
    expect(matchesCrisisKeywords("I want to kill myself")).toBe(true);
    expect(matchesCrisisKeywords("thinking about suicide a lot")).toBe(true);
    expect(matchesCrisisKeywords("I don't want to live anymore")).toBe(true);
  });

  it("flags Persian crisis language", () => {
    expect(matchesCrisisKeywords("به خودکشی فکر می‌کنم")).toBe(true);
    expect(matchesCrisisKeywords("نمی‌خواهم زنده باشم")).toBe(true);
  });

  it("does not flag ordinary distress", () => {
    expect(matchesCrisisKeywords("I had a stressful week at work")).toBe(false);
    expect(matchesCrisisKeywords("این هفته خیلی خسته بودم")).toBe(false);
  });
});
