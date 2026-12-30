package subtitle

import (
	"testing"
	"unicode/utf16"
)

func TestWebVTT(t *testing.T) {
	srt := "1\r\n00:00:01,000 --> 00:00:04,000\r\nXin chào <I>các bạn</I>\r\n\r\n2\r\n0:00:05.5 --> 0:01:07,25 X1:0 X2:9\r\n" +
		"{\\an8}<font color=\"#fff\">A & B</font> --> 1 < 2\r\n\r\n<script>1</script>\r\n2027\r\n\r\n3\r\n100:00:00,000 --> 100:00:01,000\r\n12\r\n"
	want := "WEBVTT\n\n00:00:01.000 --> 00:00:04.000\nXin chào <i>các bạn</i>\n\n00:00:05.500 --> 00:01:07.250\n" +
		"A &amp; B --&gt; 1 &lt; 2\n&lt;script&gt;1&lt;/script&gt;\n2027\n\n100:00:00.000 --> 100:00:01.000\n12\n"
	wide := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(srt)) {
		wide = append(wide, byte(u), byte(u>>8))
	}
	vtt := "WEBVTT - sample\n\nNOTE by hand\n\n00:01.000 --> 00:02.000 align:start\n<v An>Chào</v>\n"
	for name, c := range map[string]struct{ in, want string }{
		"srt":        {srt, want},
		"UTF-8 mark": {"\ufeff" + srt, want},
		"UTF-16":     {string(wide), want},
		"vtt":        {"\ufeff" + vtt, vtt},
	} {
		if got, err := WebVTT([]byte(c.in)); err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n%s\nwant\n%s", name, err, got, c.want)
		}
	}
	for name, in := range map[string]string{
		"empty": "", "text": "Hello\n1\n", "empty vtt": "WEBVTT\n", "old letters": "1\n00:00:01,000 --> 00:00:02,000\nch\xe0o\n", "picture": "\x89PNG\x00",
	} {
		if got, err := WebVTT([]byte(in)); err == nil {
			t.Errorf("%s: got %q", name, got)
		}
	}
	if !Is("Bài 1.vi.SRT") || !Is("a.vtt") || Is("a.srt.mp4") || Is("srt") {
		t.Error("wrong names")
	}
}

func TestText(t *testing.T) {
	vtt := "WEBVTT - sample\n\nNOTE by hand\n\n1\n00:01.000 --> 00:02.000 align:start\n<v An>Chào &amp; hỏi</v>\n<i>nhau</i>\n\n00:02.000 --> 00:03.000\n12 &lt; 13\n"
	if got, want := Text([]byte(vtt)), "Chào & hỏi\nnhau\n12 < 13"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
