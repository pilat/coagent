import { describe, expect, it } from "vitest";
import { plainText } from "./ProcessOutput";

describe("captured output as text", () => {
  const text = (value: string, omitted = 1n) => plainText(new TextEncoder().encode(value), omitted);

  it("drops the cut first line only when earlier output is omitted", () => {
    expect(text("alf line\nnext\n")).toBe("next\n");
    expect(text("alf line\r\nnext\r\n")).toBe("next\n");
    expect(text("one endless line")).toBe("one endless line");
    expect(text("one endless line\n")).toBe("one endless line\n");
    expect(text("8%\r 9%\r10%\r100%\n")).toBe("100%\n");
    expect(text("first\nnext\n", 0n)).toBe("first\nnext\n");
    expect(text("x".repeat(128 * 1024), 0n)).toHaveLength(128 * 1024);
  });

  it("drops colour codes and progress that was overwritten", () => {
    const headers = "HTTP/1.1 200 OK\r\nA: b\r\n\r\nbody\n";
    expect(text(headers, 0n)).toBe("HTTP/1.1 200 OK\nA: b\n\nbody\n");
    expect(text("frame=1 fps=25\rframe=2 fps=25\r", 0n)).toBe("frame=2 fps=25");
    expect(text("\u001b[32mok\u001b[0m", 0n)).toBe("ok");
  });
});
