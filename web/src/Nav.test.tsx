import { create } from "@bufbuild/protobuf";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { InputSender, OutputPreviewSchema, ProjectSchema, RuntimeState } from "./gen/coagent/v1/coagent_pb";
import { N } from "./lib/navstate";
import { S, markSeen, type Root } from "./lib/store";
import { Nav, RailNav } from "./Nav";

const DIR = "/srv/api";

function root(key: string, over: Partial<Root> = {}): Root {
  return {
    id: BigInt(key),
    key,
    name: "",
    project: "api",
    projectDir: DIR,
    title: "task " + key,
    scheduled: false,
    workDir: DIR,
    model: "",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    worktree: "",
    at: 0,
    state: RuntimeState.IDLE,
    ctx: 0,
    win: 0,
    ask: InputSender.HUMAN,
    askFrom: 0n,
    ...over,
  };
}

const project = (workDir: string, temporary = false) =>
  create(ProjectSchema, { name: workDir.split("/").pop(), workDir, temporary });
const put = (...rs: Root[]) => (S.roots = new Map(rs.map((r) => [r.key, r])));
const working = { state: RuntimeState.RUNNING };
/** An output newer than what this browser has seen of the root. */
const unread = (key: string) => {
  markSeen(key, 1n);
  return create(OutputPreviewSchema, { id: 2n });
};
const html = (phone = false) => renderToStaticMarkup(<Nav phone={phone} />);
const count = (out: string, part: string) => out.split(part).length - 1;

beforeEach(() => {
  vi.stubGlobal("document", { querySelector: () => null });
  localStorage.clear();
  N.more = {};
  N.err = null;
  Object.assign(S, { loaded: true, projects: [], roots: new Map(), shut: {}, filter: null, view: "home", open: "" });
});

describe("the project lists", () => {
  it("show every project and every temporary project, with no row to reveal more", () => {
    S.projects = [
      ...Array.from({ length: 14 }, (_, i) => project("/srv/p" + i)),
      ...Array.from({ length: 7 }, (_, i) => project("/tmp/t" + i, true)),
    ];
    const out = html();
    expect(count(out, 'class="pg k-perm"')).toBe(14);
    expect(count(out, 'class="pg k-temp"')).toBe(7);
    expect(out).not.toContain("more-l");
    expect(count(renderToStaticMarkup(<RailNav onOpen={() => {}} />), 'class="rp k-')).toBe(21);
  });
});

describe("the Temporary zone", () => {
  it("shows a failed create's message in the foot that holds New temporary chat", () => {
    N.err = "no room for another project";
    const foot = html().match(/<div class="tfoot">.*?<\/div>/)?.[0] ?? "";
    expect(foot).toContain("New temporary chat");
    expect(foot).toContain('<p class="nv-err">no room for another project</p>');
  });
});

describe("an expanded project", () => {
  it("keeps the cap on its sessions and carries no count", () => {
    S.projects = [project(DIR)];
    put(...["1", "2", "3", "4", "5", "6", "7"].map((k) => root(k)));
    const out = html();
    expect(out).toContain('aria-expanded="true"');
    expect(count(out, 'class="srw"')).toBe(5);
    expect(out).toContain("Show 2 more");
    expect(out).not.toContain('class="cnt');
  });
});

describe("a collapsed project", () => {
  beforeEach(() => {
    S.projects = [project(DIR)];
    S.shut[DIR] = true;
  });

  it("is one row: no session under it, working or open, and no row to reveal them", () => {
    put(root("1", working), root("2"), root("3"));
    S.view = "thread";
    S.open = "2";
    const out = html();
    expect(out).toContain('aria-expanded="false"');
    expect(out).not.toContain('class="srw"');
    expect(out).not.toContain("more-l");
    expect(out).not.toMatch(/\d+ more/);
  });

  it("counts its sessions next to the name, and shows no count at zero", () => {
    put(root("1"), root("2"), root("3"));
    expect(html()).toContain('<span class="nm">api</span><i class="cnt" title="3 sessions">3</i>');
    put(root("1"));
    expect(html()).toContain('<i class="cnt" title="1 session">1</i>');
    put();
    expect(html()).not.toContain('class="cnt');
  });

  it("keeps the count free of any state class, whatever its sessions are doing", () => {
    put(root("2", working), root("3", { latest: unread("3") }), root("4", { state: RuntimeState.ERROR, latest: unread("4") }));
    const out = html();
    expect(out).toContain('<i class="a-n blk" title="2 need you">2</i><i class="a-w" title="1 working">1</i>');
    expect(out).toContain('<i class="cnt" title="3 sessions">3</i>');
  });

  it("still lists what a filter matches, and on the phone what is lit", () => {
    put(root("1"), root("2", working));
    const phone = html(true);
    expect(count(phone, 'class="srw"')).toBe(1);
    expect(phone).not.toContain('class="cnt');
    S.filter = "working";
    const out = html();
    expect(count(out, 'class="srw"')).toBe(1);
    expect(out).not.toContain('class="cnt');
  });
});
