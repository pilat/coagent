import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { useDetails } from "./sessionRows";

it("keeps an unread details response distinct from an empty answer", () => {
  let observed: ReturnType<typeof useDetails> | undefined;
  function Probe() {
    observed = useDetails();
    return null;
  }
  renderToStaticMarkup(<Probe />);
  expect(observed?.details).toBeNull();
  expect(observed?.ended).toEqual([]);
});
