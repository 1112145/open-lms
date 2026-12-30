package content

import "testing"

func TestCleanHTML(t *testing.T) {
	const img = "/api/files/0b8e3d5c-6a0f-4f4e-9a57-3f0c5f0f1a11"
	for in, want := range map[string]string{
		`<h2>Chào</h2><p>a <strong>b</strong></p>`:      `<h2>Chào</h2><p>a <strong>b</strong></p>`,
		`<p onclick="x()">a</p><script>x()</script>`:    `<p>a</p>`,
		`<a href="javascript:x()">a</a>`:                `a`,
		`<img src="` + img + `" alt="A" onerror="x()">`: `<img src="` + img + `" alt="A">`,
		`<img src="https://evil.example/x.png">`:        ``,
		`<iframe src="https://evil.example"></iframe>`:  ``,
	} {
		if got := CleanHTML(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestEmbedURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=5": "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ":                    "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		" https://player.vimeo.com/video/1 ":              "https://player.vimeo.com/video/1",
		"http://example.com":                              "",
		`<iframe src="https://player.example.com/embed/default/v1?token={token}" allow="fullscreen" height="600px"></iframe>`: "https://player.example.com/embed/default/v1?token={token}",
		`<div style="padding:1px"><iframe title="x" src="https://player.vimeo.com/video/1?h=a&amp;b=2"></iframe></div>`:       "https://player.vimeo.com/video/1?h=a&b=2",
		`<iframe src="javascript:alert(1)"></iframe>`:           "",
		`<iframe src="https://lms.example.com/users"></iframe>`: "",
		`<script src="https://example.com/x.js"></script>`:      "",
		"javascript:alert(1)":                                   "",
		"https://lms.example.com/api/me":                        "",
		"https://LMS.example.vn/":                               "",
	} {
		got, ok := EmbedURL(in, "lms.example.com", "lms.example.vn")
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %v", in, got, ok)
		}
	}
}

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"": "",
		`<h2>An  toàn</h2><p>Khi có <strong>cháy</strong>, gọi&nbsp;114 &amp; báo <em>ngay</em>.</p><p>Hết<br>rồi</p>`:          "## An toàn\n\nKhi có cháy, gọi 114 & báo ngay.\n\nHết\nrồi",
		`<p>Do:</p><ul><li><p>one</p></li><li><p>two</p><ol><li><p>a</p></li><li>b</li></ol></li><li>three</li></ul><p>End</p>`: "Do:\n\n- one\n- two\n  1. a\n  2. b\n- three\n\nEnd",
		`<ol><li>x</li><li>y</li></ol><h3>Next</h3>`:                                                                 "1. x\n2. y\n\n### Next",
		`<blockquote><p>Safety first</p></blockquote><hr><p>a</p>`:                                                   "> Safety first\n\n---\n\na",
		"<p>Run</p><pre><code>if x {\n  y &lt; 1\n}</code></pre><p>it</p>":                                           "Run\n\n```\nif x {\n  y < 1\n}\n```\n\nit",
		`<p>See <a href="https://a.example/b">the map</a> or <a href="https://b.example">https://b.example</a>.</p>`: "See the map (https://a.example/b) or https://b.example.",
		`<p><img src="/api/files/1" alt="Exit plan"></p><p><img src="/api/files/2"></p><p>x</p>`:                     "[Picture: Exit plan]\n\nx",
		`plain <script>text`: "plain text",
	} {
		if got := Text(in); got != want {
			t.Errorf("%s\n got %q\nwant %q", in, got, want)
		}
	}
}
