package md2txt

import (
	"os"
	"strings"
	"testing"
)

// TestLikePandoc: each expectation is what pandoc 3.1.3 -t plain writes, apart
// from its wider list markers.
func TestLikePandoc(t *testing.T) {
	for in, want := range map[string]string{
		"| Name | Ört |\n| --- | --- |\n| Jürgen | Köln |\n": "  Name     Ört\n  -------- ------\n  Jürgen   Köln\n",
		"wenn a < b und c > d ist\n":                         "wenn a < b und c > d ist\n",
		"[ ] (text) und [1] (x)\n":                           "[ ] (text) und [1] (x)\n",
		"````\n```\nx\n```\n````\n":                          "    ```\n    x\n    ```\n",
		"**fett über\nzwei Zeilen** und *kursiv\nauch*\n":    "fett über zwei Zeilen und kursiv auch\n",
		"Titel\n=====\n\nText\n":                             "Titel\n\nText\n",
		"Titel\n-----\n\nText\n":                             "Titel\n\nText\n",
		"> # Kopf\n>\n> - a\n> - b\n>\n> Text\n":             "  Kopf\n\n  - a\n  - b\n\n  Text\n",
		"Tom &amp; Jerry &copy; x&nbsp;y &unbekannt;\n":      "Tom & Jerry © x\u00a0y &unbekannt;\n",
		"C:\\Users und 5\\*3\n":                              "C:\\Users und 5*3\n",
		"- eins ist\n  lang\n  - tief\n- zwei\n":             "- eins ist lang\n  - tief\n- zwei\n",
		"a\\\nb\n":                                           "a\nb\n",
		"- " + strings.Repeat("wort ", 20) + "\n":            "- " + strings.TrimSpace(strings.Repeat("wort ", 14)) + "\n  " + strings.TrimSpace(strings.Repeat("wort ", 6)) + "\n",
	} {
		if got := Convert(in); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// TestFullDiskIsAnError: the exit code said that the text had been written.
func TestFullDiskIsAnError(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer full.Close()
	in := t.TempDir() + "/a.md"
	if err := os.WriteFile(in, []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if code := Run([]string{in}, null, full, null); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}
