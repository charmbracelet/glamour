package ansi

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestHTMLImagesAreShownAsLinks(t *testing.T) {
	for in, want := range map[string]string{
		`<img src="http://x.y/a.png" alt="pic">`:                                     "Image: pic → http://x.y/a.png",
		`<IMG alt="a > b" SRC=a.png>`:                                                "Image: a > b → a.png",
		`<img alt="only alt">`:                                                       "Image: only alt",
		`<img src="http://e.com/?a=1&amp;copy=2" alt="&amp;lt;b">`:                   "Image: &lt;b → http://e.com/?a=1&copy=2",
		`<div><object><img src="a.png" alt="p"></object><iframe></iframe>text</div>`: "text",
		`<div><script>hidden</script>shown &amp;amp; <b>bold</b></div>`:              "shown &amp; bold",
		`<img>`: "",
		`before <img src="a.png" alt="pic"> after`:                   "before Image: pic → a.png after",
		`<a href="http://e.com"><img src="a.png" alt="badge"></a> b`: "Image: badge → a.png b",
		"<p>\n<img src='a.png' alt='one'>\n<b>Some text</b>\n</p>":   "Image: one → a.png Some text",
		`<!-- <img src="hidden.png"> -->`:                            "",
		`<img src="a.png" alt="x &amp; &#27;[2Jy">`:                  "Image: x & y → a.png",
		`<img src="a&#27;]52;c;Zm9v&#7;b.png">`:                      "ab.png",
		"`<img src=\"a.png\">`":                                      `<img src="a.png">`,
		"| h |\n|---|\n| <img src=\"a.png\" alt=\"pic\"> |":          "h Image: pic → a.png",
	} {
		out, _ := renderImage(t, Options{WordWrap: 80}, in)
		if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]52") {
			t.Errorf("%s: a command reaches the terminal: %q", in, out)
		}
		text := strings.ReplaceAll(strings.ReplaceAll(xansi.Strip(out), "─", " "), "\u00a0", " ")
		if got := strings.Join(strings.Fields(text), " "); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestHTMLBlocksAreOnTheirOwnLines(t *testing.T) {
	for in, want := range map[string]string{
		"<div>\na\n</div>\n\n<div>\nb\n</div>":             "a\nb",
		"<div>a</div>\n\n<!-- c -->\n\n<div>b</div>":       "a\nb",
		"<!-- c -->\n\n<div>a</div>":                       "a",
		"a\n\n<div>b</div>\n\nc":                           "a\nb\nc",
		"> <div>a</div>\n>\n> <div>b</div>":                "│ a\n│ b",
		"- a\n  <pre>b</pre>\n  c":                         "• a\n  b\n  c",
		"- a\n\n  <div>b</div>\n\n  <div>c</div>\n\n  d":   "• a\n  b\n  c\n  d",
		"- a\n  <!-- c -->\n  b":                           "• a\n  b",
		"- a\n\n  - n\n\n  <p>x</p>\n\n  <p>y</p>\n\n  z":  "• a\n  • n\n  x\n  y\n  z",
		"- a\n\n  <div>\n  x\n  y\n  </div>\n\n  b":        "• a\n  x\n  y\n  b",
		"- <div>\n  x\n  y\n  </div>":                      "• x\n  y",
		"10. a\n\n    ```\n    c\n    ```\n\n    <p>x</p>": "10. a\n    c\n    x",
		"- <!-- c -->\n\n  <div>a</div>":                   "• a",
		"- <div>a</div>\n- b":                              "• a\n• b",
	} {
		out, _ := renderImage(t, Options{WordWrap: 60}, in)
		var lines []string
		for _, line := range strings.Split(xansi.Strip(out), "\n") {
			// The document has a margin of two.
			if line = strings.TrimPrefix(strings.TrimRight(line, " "), "  "); line != "" {
				lines = append(lines, line)
			}
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestHTMLBlocksWithoutOutputAddNoLines(t *testing.T) {
	want, _ := renderImage(t, Options{WordWrap: 60}, "<div>a</div>\n\n<div>b</div>")
	got, _ := renderImage(t, Options{WordWrap: 60}, "<div>a</div>\n\n<!-- c -->\n\n<div></div>\n\n<div>b</div>\n\n<!-- d -->")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
func TestHTMLImagesUseImageRenderer(t *testing.T) {
	empty := ""
	options := Options{
		WordWrap:                 200,
		ImageProtocol:            ImageProtocolKitty,
		RemoteImageNotLoadedNote: &empty,
	}
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "html block",
			in:   `<p><img src="https://example.com/a.png" alt="preview"></p>`,
			want: "Image: preview → https://example.com/a.png",
		},
		{
			name: "inline raw html",
			in:   `before <img src="https://example.com/a.png" alt="preview"> after`,
			want: "before Image: preview → https://example.com/a.png after",
		},
		{
			name: "extra attributes and self-closing tag",
			in:   `<IMG alt="preview" src="https://example.com/a.png" width="600" height="200" />`,
			want: "Image: preview → https://example.com/a.png",
		},
		{
			name: "multiple images",
			in:   `<p><img src="https://example.com/a.png" alt="one"><img src="https://example.com/b.png" alt="two"></p>`,
			want: "Image: one → https://example.com/a.png Image: two → https://example.com/b.png",
		},
		{
			name: "entities",
			in:   `<img src="https://example.com/a.png?x=1&amp;y=2" alt="a &lt; b">`,
			want: "Image: a < b → https://example.com/a.png?x=1&y=2",
		},
		{
			name: "other tags",
			in:   `<div>text</div>`,
			want: "text",
		},
		{
			name: "line break",
			in:   `<br>`,
			want: "",
		},
		{
			name: "image without src",
			in:   `<img alt="no src">`,
			want: "Image: no src",
		},
		{
			name: "empty image tag",
			in:   `<img>`,
			want: "",
		},
		{
			name: "comment",
			in:   `<!-- <img src="https://example.com/a.png"> -->`,
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := renderImage(t, options, tc.in)
			if got := strings.Join(strings.Fields(visibleText(out)), " "); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHTMLImageDisplayed(t *testing.T) {
	imgPath, err := filepath.Abs(filepath.Join("testdata", "TestImageProtocol", "test.png"))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := renderImage(t, Options{
		WordWrap:      80,
		ImageProtocol: ImageProtocolKitty,
	}, `<img src="`+imgPath+`" alt="preview" width="600" height="300">`)

	if !strings.Contains(out, "\x1b_G") {
		t.Errorf("expected kitty graphics sequence, got: %q", out)
	}
	text := visibleText(out)
	if !strings.Contains(text, "preview") {
		t.Errorf("expected alt text, got: %q", text)
	}
	if strings.Contains(text, imgPath) {
		t.Errorf("expected no URL next to the displayed image, got: %q", text)
	}
}

func TestHTMLRemoteImageDisabled(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/png")
	}))
	defer srv.Close()

	imgURL := srv.URL + "/img.png"
	out, _ := renderImage(t, Options{
		WordWrap:      80,
		ImageProtocol: ImageProtocolKitty,
	}, `<img src="`+imgURL+`" alt="remote">`)

	if requests.Load() != 0 {
		t.Errorf("expected no requests with remote images disabled, got %d", requests.Load())
	}
	if strings.Contains(out, "\x1b_G") {
		t.Errorf("expected remote image to be skipped, got: %q", out)
	}
	text := strings.Join(strings.Fields(visibleText(out)), " ")
	if !strings.Contains(text, imgURL) {
		t.Errorf("expected the image URL to render, got: %q", text)
	}
	if !strings.Contains(text, "not loaded: remote image loading is disabled") {
		t.Errorf("expected the default not-loaded note, got: %q", text)
	}
}
