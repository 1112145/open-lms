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
		"javascript:alert(1)":                             "",
		"https://lms.example.com/api/me":                  "",
		"https://LMS.example.vn/":                         "",
	} {
		got, ok := EmbedURL(in, "lms.example.com", "lms.example.vn")
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %v", in, got, ok)
		}
	}
}
