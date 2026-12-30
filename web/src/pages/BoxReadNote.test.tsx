import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it } from "vitest";
import { GetConfigurationResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { S } from "../lib/store";
import { render } from "../test/render";
import { BoxReadNote } from "./BoxReadNote";

afterEach(() => {
  C.value = null;
  C.error = "";
  C.restart = { state: "no", since: 0, changes: [] };
  S.error = null;
});

it("does not blame Docker when configuration credentials prevent reading boxes", () => {
  C.value = create(GetConfigurationResponseSchema, {
    problem: "the secrets file is not valid (dotenv syntax); correct it on the server",
    inUse: { defaultBoxImage: "image:in-use" },
  });
  C.error = "";
  S.error = null;
  const html = render(<BoxReadNote read={{ boxes: null, readAt: null, error: "the configuration cannot be shown right now" }} />);
  expect(html).toContain("Boxes could not be read");
  expect(html).not.toContain("Docker does not answer");
  expect(html).not.toContain("Start Docker");
});
