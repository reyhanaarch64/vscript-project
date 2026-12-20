package engine

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestURLModuleParsesResolvesAndEncodesQueries(t *testing.T) {
	if err := RunTest(`
import std from "std:url";
let parsed = std.url.parse("https://user:pass@example.org:8443/a/b?q=one&q=two#part");
assert(parsed.scheme == "https");
assert(parsed.username == "user");
assert(parsed.password == "pass");
assert(parsed.hostname == "example.org");
assert(parsed.port == "8443");
assert(parsed.query.q[0] == "one" && parsed.query.q[1] == "two");
assert(std.url.resolve("https://example.org/a/b", "../c") == "https://example.org/c");
let query = std.url.queryEncode({ name: "a b", tag: ["one", "two"] });
assert(query == "name=a+b&tag=one&tag=two");
let decoded = std.url.queryDecode(query);
assert(decoded.name == "a b" && decoded.tag[1] == "two");
`, "url_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestZIPModuleRejectsConflictingCreatePaths(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.txt")
	if err := os.WriteFile(sourcePath, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "conflict.zip")
	source := `import std from "std:zip"; std.zip.create(` + quoteGeatsString(archivePath) +
		`, [{ source: ` + quoteGeatsString(sourcePath) + `, name: "a" }, { source: ` +
		quoteGeatsString(sourcePath) + `, name: "a/b" }]);`
	if err := Run(source, "zip-conflict.gts"); err == nil || !strings.Contains(err.Error(), "conflicts with file") {
		t.Fatalf("got error %v, want conflicting path rejection", err)
	}
	if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
		t.Fatalf("invalid archive was created: stat error %v", err)
	}
}

func TestXMLModulePreservesNamespaceNames(t *testing.T) {
	if err := RunTest(`
import std from "std:xml";
let node = std.xml.parse("<ns:root xmlns:ns=\"urn:root\" xmlns:a=\"urn:attr\" a:id=\"7\"/>");
assert(node.name == "root" && node.namespace == "urn:root");
assert(node.attributes["{urn:attr}id"] == "7");
let again = std.xml.parse(std.xml.encode(node));
assert(again.namespace == node.namespace && again.attributes["{urn:attr}id"] == "7");
`, "xml-namespace_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestURLModuleRejectsInvalidArgumentsAndQuery(t *testing.T) {
	for _, source := range []string{
		`import std from "std:url"; std.url.parse("http://[");`,
		`import std from "std:url"; std.url.queryDecode("x=%ZZ");`,
		`import std from "std:url"; std.url.resolve("relative", "path");`,
		`import std from "std:url"; std.url.queryEncode({ x: {} });`,
	} {
		if err := Run(source, "url-invalid.gts"); err == nil {
			t.Errorf("Run(%q) should fail", source)
		}
	}
}

func TestCSVModuleParsesAndEncodesRows(t *testing.T) {
	if err := RunTest(`
import std from "std:csv";
let text = "name,note\nrei,\"line 1\nline 2\"\n";
let rows = std.csv.parse(text);
assert(rows[1][1] == "line 1\nline 2");
let objects = std.csv.parseObjects(text);
assert(objects[0].name == "rei");
let encoded = std.csv.encode([["name", "note"], ["rei", "a,b"]]);
assert(encoded == "name,note\nrei,\"a,b\"\n");
let objectCSV = std.csv.encodeObjects(["name", "age"], [{ name: "hana", age: 20 }]);
assert(std.csv.parseObjects(objectCSV)[0].age == "20");
`, "csv_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestCSVTablePreservesHeaderOrderAndCastsOnlyRequestedColumns(t *testing.T) {
	if err := RunTest(`
import std from "std:csv";
let source = "tanggal,id,jumlah\n2024-01-05,001,2\n";
let table = std.csv.parseTable(source);
assert(table.headers[0] == "tanggal" && table.headers[1] == "id" && table.headers[2] == "jumlah");
assert(table.rows[0].id == "001" && table.rows[0].jumlah == "2");
let typed = std.csv.parseTable(source, { numberColumns: ["jumlah"] });
assert(typed.rows[0].id == "001" && typed.rows[0].jumlah == 2);
assert(std.csv.encodeTable(table) == source);
let casted = std.csv.castTable(table, { numberColumns: ["jumlah"] });
assert(casted.headers[0] == "tanggal" && casted.rows[0].jumlah == 2);
`, "csv-table_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestCSVModuleRejectsMalformedAndInconsistentRecords(t *testing.T) {
	for _, source := range []string{
		`import std from "std:csv"; std.csv.parse("\"unterminated");`,
		`import std from "std:csv"; std.csv.parseObjects("a,b\n1\n");`,
		`import std from "std:csv"; std.csv.parseObjects("a,a\n1,2\n");`,
		`import std from "std:csv"; std.csv.parseTable("a,a\n1,2\n");`,
		`import std from "std:csv"; std.csv.parseTable("a,b\n1\n");`,
		`import std from "std:csv"; std.csv.parseTable("a,b\nx,not-a-number\n", { numberColumns: ["b"] });`,
		`import std from "std:csv"; std.csv.parseTable("a,b\n1,2\n", { numberColumns: ["missing"] });`,
	} {
		if err := Run(source, "csv-invalid.gts"); err == nil {
			t.Errorf("Run(%q) should fail", source)
		}
	}
}

func TestYAMLModuleParsesAndEncodesGeatsValues(t *testing.T) {
	if err := RunTest(`
import std from "std:yaml";
let parsed = std.yaml.parse("name: geats\ncount: 2\nitems:\n  - ok\n  - null\n");
assert(parsed.name == "geats" && parsed.count == 2);
assert(parsed.items[0] == "ok" && parsed.items[1] == null);
let aliases = std.yaml.parse("base: &base {value: 1}\ncopy: *base\n");
assert(aliases.copy.value == 1);
let encoded = std.yaml.encode({ name: "geats", ready: true, values: [1, "two"] });
let roundTrip = std.yaml.parse(encoded);
assert(roundTrip.name == "geats" && roundTrip.ready && roundTrip.values[1] == "two");
`, "yaml_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestYAMLTablePreservesHeaderOrderAndScalarTypes(t *testing.T) {
	if err := RunTest(`
import std from "std:yaml";
let source = "- tanggal: \"2024-01-05\"\n  jumlah: 2\n  id: \"001\"\n- tanggal: \"2024-01-06\"\n  jumlah: 5\n  id: \"002\"\n";
let table = std.yaml.parseTable(source);
assert(table.headers[0] == "tanggal" && table.headers[1] == "jumlah" && table.headers[2] == "id");
assert(table.rows[0].jumlah == 2 && table.rows[0].id == "001");
let encoded = std.yaml.encodeTable(table);
let roundTrip = std.yaml.parseTable(encoded);
assert(roundTrip.headers[0] == "tanggal" && roundTrip.headers[1] == "jumlah" && roundTrip.headers[2] == "id");
assert(roundTrip.rows[1].jumlah == 5 && roundTrip.rows[1].id == "002");
`, "yaml-table_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestYAMLModuleRejectsDuplicateKeysMultipleDocumentsAndCycles(t *testing.T) {
	for _, source := range []string{
		`import std from "std:yaml"; std.yaml.parse("x: 1\nx: 2\n");`,
		`import std from "std:yaml"; std.yaml.parse("x: 1\n---\ny: 2\n");`,
		`import std from "std:yaml"; std.yaml.parseTable("- a: 1\n- b: 2\n");`,
		`import std from "std:yaml"; std.yaml.parseTable("- a: 1\n- a: 2\n  b: 3\n");`,
	} {
		if err := Run(source, "yaml-invalid.gts"); err == nil {
			t.Errorf("Run(%q) should fail", source)
		}
	}
	if err := Run(`
import std from "std:yaml";
let value = {};
value.self = value;
std.yaml.encode(value);
`, "yaml-cycle.gts"); err == nil || !strings.Contains(err.Error(), "cyclic values") {
		t.Fatal("expected YAML encoding of a cyclic object to fail")
	}
	if err := Run(`import std from "std:yaml"; import std from "std:math"; std.yaml.encode(std.math.sqrt(-1));`, "yaml-nan.gts"); err == nil {
		t.Fatal("expected YAML encoding of a non-finite number to fail")
	}
}

func TestXMLModuleParsesAndEncodesOrderedMixedContent(t *testing.T) {
	if err := RunTest(`
import std from "std:xml";
let node = std.xml.parse("<?xml version=\"1.0\"?><root id=\"a&amp;b\">hello <bold>world</bold>!</root>");
assert(node.name == "root" && node.attributes.id == "a&b");
assert(node.children[0].text == "hello ");
assert(node.children[1].name == "bold" && node.children[1].children[0].text == "world");
assert(node.children[2].text == "!");
let output = std.xml.encode({ name: "root", attributes: { id: "x&y" }, children: [{ text: "hi <" }] });
let again = std.xml.parse(output);
assert(again.attributes.id == "x&y" && again.children[0].text == "hi <");
`, "xml_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestXMLModuleRejectsUnsafeOrMalformedXML(t *testing.T) {
	for _, source := range []string{
		`import std from "std:xml"; std.xml.parse("<root>");`,
		`import std from "std:xml"; std.xml.parse("<!DOCTYPE root><root/>");`,
		`import std from "std:xml"; std.xml.encode({ name: "root", children: [1] });`,
		`import std from "std:xml"; std.xml.encode({ name: "root", unknown: true });`,
	} {
		if err := Run(source, "xml-invalid.gts"); err == nil {
			t.Errorf("Run(%q) should fail", source)
		}
	}
}

func TestZIPModuleCreatesAndExtractsArchive(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.txt")
	archivePath := filepath.Join(root, "files.zip")
	destination := filepath.Join(root, "extracted")
	if err := os.WriteFile(sourcePath, []byte("geats archive"), 0600); err != nil {
		t.Fatal(err)
	}
	program := `import std from "std:zip";
std.zip.create(` + quoteGeatsString(archivePath) + `, [{ source: ` + quoteGeatsString(sourcePath) + `, name: "folder/message.txt" }]);
std.zip.extract(` + quoteGeatsString(archivePath) + `, ` + quoteGeatsString(destination) + `);
`
	if err := Run(program, "zip.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(destination, "folder", "message.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "geats archive" {
		t.Fatalf("extracted content = %q", got)
	}
}

func TestZIPModuleRejectsTraversalAndDoesNotWriteOutsideDestination(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "malicious.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("../outside.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("no")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "out")
	err = Run(`import std from "std:zip"; std.zip.extract(`+quoteGeatsString(archivePath)+`, `+quoteGeatsString(destination)+`);`, "zip-invalid.gts")
	if err == nil || !strings.Contains(err.Error(), "unsafe archive entry") {
		t.Fatalf("got error %v, want unsafe entry rejection", err)
	}
	if _, err := os.Stat(filepath.Join(root, "outside.txt")); !os.IsNotExist(err) {
		t.Fatalf("archive wrote outside destination: stat error %v", err)
	}
}

func TestZIPModuleRejectsAlternateStreamPaths(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "alternate-stream.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("folder/file:stream")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("no")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "out")
	err = Run(`import std from "std:zip"; std.zip.extract(`+quoteGeatsString(archivePath)+`, `+quoteGeatsString(destination)+`);`, "zip-alternate-stream.gts")
	if err == nil || !strings.Contains(err.Error(), "drive-qualified paths") {
		t.Fatalf("got error %v, want alternate stream rejection", err)
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("invalid archive created destination: stat error %v", err)
	}
}

func TestZIPModuleRejectsSymlinkEntries(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "symlink.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)
	header := &zip.FileHeader{Name: "link"}
	header.SetMode(os.ModeSymlink | 0777)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("target")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	err = Run(`import std from "std:zip"; std.zip.extract(`+quoteGeatsString(archivePath)+`, `+quoteGeatsString(filepath.Join(root, "out"))+`);`, "zip-symlink.gts")
	if err == nil || !strings.Contains(err.Error(), "not a regular file or directory") {
		t.Fatalf("got error %v, want symlink rejection", err)
	}
}
