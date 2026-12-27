//go:build integration

package scripts

var ratchetRegressionCases = []ratchetCase{
	{
		name: "http line break",
		code: ratchetBody("import \"net/http\"", "http.\nServeFile(w, r, p)"), count: 1,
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
		name: "alias harmless selector",
		code: "import sf \"os\"\nvar e = sf.ErrNotExist",
	},
	{
		name: "string text",
		code: ratchetStandardImports + "const help = \"use os.ReadFile now\"",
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
		name: "split template method",
		code: ratchetBody("", "tmpl.\nParseGlob(p)"), count: 1,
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
