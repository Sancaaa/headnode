package agent

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for download and file send as another account (M13 Part 3, D-73): the helper's
// halves here, and the agent's halves through a real helper process in
// transfer_runas_linux_test.go.

// splitHead cuts what a `helper download` wrote into its first line and the bytes after it.
func splitHead(t *testing.T, out []byte) (helperDownloadHead, []byte) {
	t.Helper()
	line, rest, found := bytes.Cut(out, []byte("\n"))
	if !found {
		t.Fatalf("no first line in %q", out)
	}
	var head helperDownloadHead
	if err := json.Unmarshal(line, &head); err != nil {
		t.Fatalf("the first line %q is not a header: %v", line, err)
	}
	return head, rest
}

func TestServeDownloadWritesTheHeaderLineThenTheBytes(t *testing.T) {
	content := bytes.Repeat([]byte("abcdefgh"), 30000) // more than one chunk
	path := filepath.Join(t.TempDir(), "data.bin")
	write(t, path, string(content))

	var out bytes.Buffer
	if err := serveDownload(context.Background(), path, &out); err != nil {
		t.Fatal(err)
	}
	head, body := splitHead(t, out.Bytes())
	if head.Error != "" || head.Name != "data.bin" || head.Size != int64(len(content)) {
		t.Errorf("header = %+v", head)
	}
	if !bytes.Equal(body, content) {
		t.Errorf("%d bytes after the header, want the file's %d", len(body), len(content))
	}
}

func TestServeDownloadOfAFolderIsAZipOfUnknownSize(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "index.html"), "<h1>hi</h1>")

	var out bytes.Buffer
	if err := serveDownload(context.Background(), dir, &out); err != nil {
		t.Fatal(err)
	}
	head, body := splitHead(t, out.Bytes())
	if head.Name != "site.zip" || head.Size != -1 {
		t.Errorf("header = %+v, want site.zip of unknown size", head)
	}
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("what follows the header is not a zip: %v", err)
	}
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "site/index.html") {
		t.Errorf("archive holds %v", names)
	}
}

// A file that cannot be read is an answer (an error line and nothing else), not a crash.
func TestServeDownloadReportsAFileItCannotSend(t *testing.T) {
	for _, p := range []string{filepath.Join(t.TempDir(), "missing"), "relative/path"} {
		var out bytes.Buffer
		if err := serveDownload(context.Background(), p, &out); err != nil {
			t.Errorf("%s: %v", p, err)
		}
		head, rest := splitHead(t, out.Bytes())
		if head.Error == "" || head.Name != "" || len(rest) != 0 {
			t.Errorf("%s: header %+v with %d bytes after it, want only an error line", p, head, len(rest))
		}
	}
}

func putArgs(dest, mode, body string, extra ...string) []string {
	return append([]string{"-dest", dest, "-mode", mode, "-sha256", sum(body), "-size", itoa64(int64(len(body)))}, extra...)
}

func itoa64(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestServePutSavesTheVerifiedFile(t *testing.T) {
	body := "the program"
	dest := filepath.Join(t.TempDir(), "tool")
	if err := servePut(putArgs(dest, "0644", body), strings.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != body {
		t.Errorf("the file holds %q, %v", got, err)
	}
	if len(partFiles(t, dest)) != 0 {
		t.Error("a .part file was left behind")
	}
}

// What saveVerified promises in the agent's own account holds as another account too:
// a file that is not whole never appears at the destination.
func TestServePutLeavesTheDestinationAloneWhenTheFileIsNotWhole(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "tool")
	write(t, dest, "the old one")

	for name, c := range map[string]struct {
		args []string
		in   string
		want error
	}{
		"wrong bytes": {putArgs(dest, "0644", "the program"), "the PROGRAM", errBadChecksum},
		"too short":   {putArgs(dest, "0644", "the program"), "the prog", errBadSize},
		"too long":    {putArgs(dest, "0644", "the program"), "the program!", errBadSize},
	} {
		err := servePut(c.args, strings.NewReader(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want.Error()) {
			t.Errorf("%s: error = %v, want %v", name, err, c.want)
		}
		if got, _ := os.ReadFile(dest); string(got) != "the old one" {
			t.Errorf("%s: the destination holds %q", name, got)
		}
		if len(partFiles(t, dest)) != 0 {
			t.Errorf("%s: a .part file was left behind", name)
		}
	}
}

func TestServePutChecksItsOwnArguments(t *testing.T) {
	dir := t.TempDir()
	body := "x"
	good := filepath.Join(dir, "f")
	for name, args := range map[string][]string{
		"a relative destination": putArgs("f", "0644", body),
		"setuid":                 putArgs(good, "04755", body),
		"not a mode":             putArgs(good, "rwx", body),
		"no checksum":            {"-dest", good, "-mode", "0644", "-size", "1"},
		"an unknown option":      putArgs(good, "0644", body, "-evil"),
		"a stray argument":       putArgs(good, "0644", body, "extra"),
	} {
		if err := servePut(args, strings.NewReader(body)); err == nil {
			t.Errorf("%s was accepted", name)
		}
		if exists(good) {
			t.Errorf("%s: a file was written", name)
		}
	}
}

func TestPlainFileNameAndPlainText(t *testing.T) {
	for _, ok := range []string{"a.txt", "site.zip", "naïve café.txt", ".env"} {
		if !plainFileName(ok) {
			t.Errorf("%q was refused", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b", "line\nbreak", strings.Repeat("a", 256), "../etc/passwd"} {
		if plainFileName(bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
	if got := plainText("a\x1b[31mred\nnext", 100); got != "a[31mrednext" {
		t.Errorf("plainText left control characters: %q", got)
	}
}

func TestBoundedBufferKeepsTheStartAndNeverFails(t *testing.T) {
	b := &boundedBuffer{max: 10}
	for i := 0; i < 100; i++ {
		if n, err := b.Write([]byte("0123456789")); n != 10 || err != nil {
			t.Fatalf("write: %d, %v", n, err)
		}
	}
	if b.String() != "0123456789" {
		t.Errorf("kept %q", b.String())
	}
}

func TestRunHelperDownloadAndPutNeedTheirArguments(t *testing.T) {
	if err := RunHelper([]string{"download"}); err == nil {
		t.Error("download without a path was accepted")
	}
	if err := RunHelper([]string{"download", "/a", "/b"}); err == nil {
		t.Error("download with two paths was accepted")
	}
	if err := RunHelper([]string{"put", "-dest", "/nope"}); err == nil {
		t.Error("put without a checksum was accepted")
	}
}
