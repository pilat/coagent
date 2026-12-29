import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { SecretSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import { SecretTable } from "./SecretsPage";

it("shows each name with its hosts", () => {
  const secret = create(SecretSchema, { name: "FORGE", hosts: ["example.com", "api.example.com"] });
  const html = render(<SecretTable secrets={[secret]} />);
  for (const text of ["FORGE", ">example.com<", "api.example.com"]) expect(html).toContain(text);
});
