//go:build integration

package scripts

var ratchetRegressionCases = []ratchetCase{
	{
		name: "carriage return selector whitespace",
		code: "import \"os\"\nvar f = os\r.\rReadFile", count: 1,
	},
	{
		name: "carriage return template method",
		code: "var f = tmpl.\rParseGlob", count: 1,
	},
	{
		name: "carriage return before linkname",
		code: "\r//go:linkname open os.Open", count: 1,
	},
	{
		name: "http line break",
		code: ratchetBody("import \"net/http\"", "http.\nServeFile(w, r, p)"), count: 1,
	},
	{
		name: "config line break",
		code: ratchetUses("config", "config.\nLoadSecretsFrom(p)"), count: 1,
	},
	{
		name: "tls line break",
		code: ratchetBody("import \"crypto/tls\"", "tls.\nLoadX509KeyPair(p, p)"), count: 1,
	},
	{
		name: "sql line break",
		code: ratchetBody("import \"database/sql\"", "sql.\nOpen(driver, p)"), count: 1,
	},
	{
		name: "standard alias calls",
		code: ratchetBody("import sf \"os\"", "sf.ReadFile(p); sf.Remove(p)"), count: 2,
	},
	{
		name: "module alias calls",
		code: ratchetBody("import g \"github.com/pilat/coagent/internal/git\"", "g.New(); g.New()"), count: 2,
	},
	{
		name: "external alias calls",
		code: ratchetBody("import h \"net/http\"", "h.ServeFile(w, r, p); h.\nFileServer(fs)"), count: 2,
	},
	{
		name: "config alias calls",
		code: ratchetBody(
			"import cfg \"github.com/pilat/coagent/internal/config\"",
			"cfg.\nLoadSecretsFrom(p)",
		),
		count: 1,
	},
	{
		name: "unreadable import calls",
		code: ratchetBody("import /* why */ \"os\"", "os.ReadFile(p); os.Remove(p)"), count: 2,
	},
	{
		name: "unreadable alias calls",
		code: ratchetBody("import /* why */ sf \"os\"", "sf.ReadFile(p)"), count: 1,
	},
	{
		name: "inline import block calls",
		code: ratchetBody("import (\"os\")", "os.ReadFile(p)"), count: 1,
	},
	{
		name: "inline import block alias calls",
		code: ratchetBody("import (sf \"os\")", "sf.ReadFile(p)"), count: 1,
	},
	{
		name: "quoted import comment before alias",
		code: ratchetBody("import /* \"other\" */ sf \"os\"", "sf.ReadFile(p)"), count: 1,
	},
	{
		name: "multiline import comment alias calls",
		code: ratchetBody("import /* explanation\n*/ sf \"os\"", "sf.ReadFile(p)"), count: 1,
	},
	{
		name: "multiline import comment calls",
		code: ratchetBody("import /* explanation\n*/ \"os\"", "os.ReadFile(p)"), count: 1,
	},
	{
		name: "uppercase underscore alias",
		code: ratchetBody("import OS_files \"os\"", "OS_files.ReadFile(p)"), count: 1,
	},
	{
		name: "alias harmless selector",
		code: "import sf \"os\"\nvar e = sf.ErrNotExist",
	},
	{
		name: "string text",
		code: ratchetStandardImports + "const help = \"use os.ReadFile now\"",
	},
	{
		name: "block comment text",
		code: ratchetStandardImports + "/* os.ReadFile(p)\nos.Remove(p) */",
	},
	{
		name: "trailing comment text",
		code: ratchetStandardImports + "var x = 1 // os.ReadFile(p)",
	},
	{
		name: "local package names",
		code: "func f() { os := local; exec := local; os.ReadFile(p); exec.Command(p) }",
	},
	{
		name: "unimported external names",
		code: ratchetBody(
			"",
			"http.ServeFile(w, r, p); tls.LoadX509KeyPair(p, p); sql.Open(p); config.LoadSecretsFrom(p)",
		),
	},
	{
		name: "multiline raw text",
		code: ratchetStandardImports + "const help = `\nos.ReadFile(p)\nexec.Command(p)\n`",
	},
	{
		name: "quote in raw text",
		code: ratchetStandardImports + "const help = `\"os.ReadFile(p)\nexec.Command(p)`",
	},
	{
		name: "quote in raw before code",
		code: ratchetBody(ratchetStandardImports, "var help = `\"`; os.ReadFile(p)"), count: 1,
	},
	{
		name: "comment in string before code",
		code: ratchetBody(ratchetStandardImports, "var help = \"//\"; os.ReadFile(p)"), count: 1,
	},
	{
		name: "comment in string text",
		code: ratchetStandardImports + "var help = \"// os.ReadFile(p)\"",
	},
	{
		name: "raw opener in string before code",
		code: ratchetBody(ratchetStandardImports, "var help = \"`\"; os.ReadFile(p)"), count: 1,
	},
	{
		name: "block opener in raw before code",
		code: ratchetBody(ratchetStandardImports, "var help = `/*`; os.ReadFile(p)"), count: 1,
	},
	{
		name: "block opener in raw text",
		code: ratchetStandardImports + "var help = `/* os.ReadFile(p)`",
	},
	{
		name: "literal openers in comment before code",
		code: ratchetBody(ratchetStandardImports, "/* ` \" */ os.ReadFile(p)"), count: 1,
	},
	{
		name: "literal openers in comment text",
		code: ratchetStandardImports + "/* ` \" os.ReadFile(p) */",
	},
	{
		name: "escaped quote before code",
		code: ratchetBody(ratchetStandardImports, "var help = \"\\\"//\"; os.ReadFile(p)"), count: 1,
	},
	{
		name: "rune literals before code",
		code: ratchetBody(ratchetStandardImports, "var a, b = '\"', '\\''; os.ReadFile(p)"), count: 1,
	},
	{
		name: "comment between dot and selector",
		code: ratchetBody("import \"net/http\"", "http. /* why */\nServeFile(w, r, p)"), count: 1,
	},
	{
		name: "split template method",
		code: ratchetBody("", "tmpl.\nParseGlob(p)"), count: 1,
	},
	{
		name: "template method text",
		code: "var help = \"tmpl.ParseFiles(p)\" /* tmpl.ParseGlob(p) */",
	},
	{
		name: "local template method",
		code: ratchetBody("", "tmpl := local; tmpl.ParseFiles(p); tmpl.\nParseGlob(p)"), count: 2,
	},
	{
		name: "method declarations",
		code: "type os struct{}\nfunc (os) ReadFile() {}\nfunc (os) ParseFiles() {}",
	},
	{
		name: "struct field names",
		code: ratchetStandardImports + "type local struct { os, exec struct { ReadFile, Command func(string) }; ParseFiles string }\n" +
			"func (s local) method() { s.os.ReadFile(p); s.exec.Command(p) }",
	},
	{
		name: "shadowed imports",
		code: ratchetBody(ratchetStandardImports, "os := local; exec := local; os.ReadFile(p); exec.Command(p)"),
	},
	{
		name: "receiver and parameter shadow imports",
		code: ratchetStandardImports + "type local struct{}\nfunc (os local) method(exec local) { os.ReadFile(p); exec.Command(p) }",
	},
	{
		name: "command fields and embedding",
		code: ratchetStandardImports + "type holder struct { exec.Cmd; named exec.Cmd; ptr *exec.Cmd }", count: 3,
	},
	{
		name: "command literals per occurrence",
		code: ratchetBody(
			ratchetStandardImports,
			"var a = exec.Cmd{}; var b = &exec.Cmd{}; a.Run(); b.Run()",
		),
		count: 2,
	},
}
