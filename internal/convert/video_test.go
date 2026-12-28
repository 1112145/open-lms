package convert

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestVideo(t *testing.T) {
	answer := func(w http.ResponseWriter, r *http.Request) {}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { answer(w, r) }))
	defer srv.Close()
	var got string
	save := func(name string, part io.Reader) error {
		text, err := io.ReadAll(part)
		got += name + ": " + string(text) + "; "
		return err
	}
	parts := func(cut int64, names ...string) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			file, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/x-tar")
			out := tar.NewWriter(w)
			for _, name := range names {
				_ = out.WriteHeader(&tar.Header{Name: name, Size: int64(len(file)) + cut})
				_, _ = out.Write(file)
			}
		}
	}
	answer = parts(0, "0.mp4", playlist)
	if err := Video(t.Context(), srv.URL, strings.NewReader("video"), save); err != nil || got != "0.mp4: video; master.m3u8: video; " {
		t.Errorf("got %q, %v", got, err)
	}

	status := func(code int) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			http.Error(w, "a reason", code)
		}
	}
	long, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	stopped, stop := context.WithCancel(t.Context())
	for name, c := range map[string]struct {
		ctx          context.Context
		answer       func(http.ResponseWriter, *http.Request)
		about, final bool
	}{
		"damaged":  {t.Context(), status(422), true, true},
		"too much": {t.Context(), status(500), true, false},
		"crashed": {t.Context(), func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			panic(http.ErrAbortHandler)
		}, true, false},
		"too long":      {long, func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body); <-r.Context().Done() }, true, true},
		"disk full":     {t.Context(), status(507), false, false},
		"wrong address": {t.Context(), status(404), false, false},
		"other page":    {t.Context(), func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") }, false, false},
		"part missing":  {t.Context(), parts(0, "0.mp4"), false, false},
		"part cut off":  {t.Context(), parts(9, "0.mp4", playlist), false, false},
		"the worker stops": {stopped, func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			stop()
			<-r.Context().Done()
		}, false, false},
		"crashed too early": {t.Context(), func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false, false},
	} {
		answer = c.answer
		// Too much for the buffers of the connection, so all of it is only sent if it is read.
		err := Video(c.ctx, srv.URL, strings.NewReader(strings.Repeat("video", 5<<20)), func(_ string, part io.Reader) error {
			_, err := io.Copy(io.Discard, part)
			return err
		})
		var about *Error
		if err == nil || errors.As(err, &about) != c.about || c.about && about.Final != c.final {
			t.Errorf("%s: %v", name, err)
		}
		if name == "the worker stops" && !errors.Is(err, context.Canceled) {
			t.Errorf("a job that was stopped has to run again: %v", err)
		}
	}

	var about *Error
	answer = parts(0, playlist)
	if err := Video(t.Context(), srv.URL, iotest.ErrReader(io.ErrNoProgress), save); !errors.Is(err, io.ErrNoProgress) || errors.As(err, &about) {
		t.Errorf("a file that cannot be read: %v", err)
	}
	full := errors.New("full")
	if err := Video(t.Context(), srv.URL, strings.NewReader("video"), func(string, io.Reader) error { return full }); err != full {
		t.Errorf("a part that cannot be stored: %v", err)
	}
	srv.Close()
	if err := Video(t.Context(), srv.URL, strings.NewReader("video"), save); err == nil || errors.As(err, &about) {
		t.Errorf("no converter: %v", err)
	}
}

func TestQualities(t *testing.T) {
	for _, c := range []struct {
		width, height int
		want          string
	}{
		{1920, 1080, "1920x1080:4500 1280x720:2400 854x480:1100 640x360:600 426x240:300"},
		{1080, 1920, "1080x1920:4500 720x1280:2400 480x854:1100 360x640:600 240x426:300"},
		{3840, 2160, "1920x1080:4500 1280x720:2400 854x480:1100 640x360:600 426x240:300"},
		// Two screens next to each other.
		{3840, 1080, "1920x540:2400 1280x360:600 854x240:300"},
		// Too similar to 720.
		{1422, 800, "1422x800:4500 854x480:1100 640x360:600 426x240:300"},
		{1280, 720, "1280x720:2400 854x480:1100 640x360:600 426x240:300"},
		{640, 480, "640x480:1100 480x360:600 320x240:300"},
		{321, 241, "322x242:600"},
		{100, 100, "100x100:300"},
	} {
		var got []string
		for _, q := range qualities(c.width, c.height) {
			got = append(got, fmt.Sprintf("%dx%d:%d", q.width, q.height, q.kbps))
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%dx%d: %s, want %s", c.width, c.height, s, c.want)
		}
	}
	for n := 1; n < 1200; n++ {
		if list := qualities(n*16/9+1, n); list[len(list)-1].height > 480 {
			t.Errorf("height %d has no version for phones", n)
		}
	}
}

func TestRate(t *testing.T) {
	for _, c := range []struct{ usual, average, want string }{
		{"25/1", "25/1", "25/1"},
		{"24000/1001", "24000/1001", "24000/1001"},
		{"60000/1001", "60000/1001", "60000/2002"},
		{"120/1", "120/1", "120/4"},
		{"30/1", "2997000/100001", "30/1"},
		// The rate changes.
		{"60/1", "2347/100", "30"},
		// Recorded in a browser.
		{"1000/1", "0/0", "30"},
		{"1000/1", "1000/1", "30"},
		{"0/0", "0/0", "30"},
		{"", "", "30"},
	} {
		if got := rate(c.usual, c.average); got != c.want {
			t.Errorf("%s with %s on average: %s, want %s", c.usual, c.average, got, c.want)
		}
	}
}

func TestLength(t *testing.T) {
	list := "0,1.500000,1.500000,0.040000\n1,1.400000,1.400000,0.021333\n2,0.000000,0.000000,3600.000000\n" +
		"0,1.540000,1.520000,0.040000,\n0,N/A,2.000000,N/A\n0,N/A,N/A,N/A\n1,1.421333,1.421333\n\n"
	if got := length(list, 0, 1); fmt.Sprintf("%.3f", got) != "0.600" {
		t.Errorf("got %f", got)
	}
	if got := length(list, 5, -1); got != 0 {
		t.Errorf("nothing lasts %f", got)
	}
}

// Uses the real ffmpeg, which is only in the image of the converter.
func TestRealVideo(t *testing.T) {
	if os.Getenv("TEST_FFMPEG") == "" {
		t.Skip("TEST_FFMPEG is not set")
	}
	converter, err := VideoServer("")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(converter.Handler)
	defer srv.Close()
	convert := func(source, out string) error {
		t.Helper()
		file, err := os.Open(source)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		return Video(t.Context(), srv.URL, file, func(name string, part io.Reader) error {
			b, err := io.ReadAll(part)
			return errors.Join(err, os.WriteFile(filepath.Join(out, name), b, 0o600))
		})
	}
	ffmpeg := func(name, args string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if out, err := exec.Command("ffmpeg", append(strings.Fields("-v error "+args), path)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
		return path
	}
	const sound = " -f lavfi -i sine=440:d="
	phone := ffmpeg("phone.mov", "-f lavfi -i testsrc2=s=1280x720:r=60:d=5"+sound+"2 -pix_fmt yuv420p10le -c:v libx265 -preset ultrafast -x265-params log-level=error"+
		" -color_trc arib-std-b67 -color_primaries bt2020 -colorspace bt2020nc -metadata location=+10.7769+106.7009/")
	for _, c := range []struct {
		name, path, qualities string
		seconds               float64
		sound                 bool
	}{
		// Held upright, with bright colors, a place, and sound that ends early.
		{"phone", ffmpeg("turned.mov", "-display_rotation 90 -i "+phone+" -c copy -map_metadata 0 -movflags use_metadata_tags"), "480x854 360x640 240x426 720x1280", 5, true},
		// The picture ends early, and the file does not say how long it is.
		{"recording", ffmpeg("recording.webm", "-f lavfi -i testsrc2=s=640x360:r=30:d=1"+sound+"6 -c:v libvpx -live 1"), "640x360 426x240", 6, true},
		// Half pictures, and dots that are not square.
		{"camera", ffmpeg("camera.mpg", "-f lavfi -i testsrc2=s=720x576:r=50:d=4 -vf tinterlace=interleave_top,setsar=16/11 -c:v mpeg2video -flags +ildct+ilme"), "640x360 426x240 1024x576", 4, false},
	} {
		out := t.TempDir()
		if err := convert(c.path, out); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		read := func(name string) string {
			b, err := os.ReadFile(filepath.Join(out, name))
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		var sizes []string
		for _, m := range regexp.MustCompile(`RESOLUTION=(\w+)`).FindAllStringSubmatch(read(playlist), -1) {
			sizes = append(sizes, m[1])
		}
		if got := strings.Join(sizes, " "); got != c.qualities {
			t.Errorf("%s: qualities %s, want %s", c.name, got, c.qualities)
		}
		if !strings.HasPrefix(read("cover.jpg"), "\xff\xd8") {
			t.Errorf("%s: no cover", c.name)
		}
		for i := range sizes {
			total := 0.0
			for _, m := range regexp.MustCompile(`#EXTINF:([\d.]+)`).FindAllStringSubmatch(read(fmt.Sprint(i, ".m3u8")), -1) {
				seconds, _ := strconv.ParseFloat(m[1], 64)
				total += seconds
			}
			video := fmt.Sprint(i, ".mp4")
			if strings.Contains(read(video), "106.7009") {
				t.Errorf("%s: the place is still in the file", c.name)
			}
			list, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "packet=stream_index,pts_time,dts_time,duration_time", "-of", "csv=p=0", filepath.Join(out, video)).Output()
			if err != nil {
				t.Fatal(err)
			}
			got := []float64{total, length(string(list), 0)}
			if c.sound {
				got = append(got, length(string(list), 1))
			}
			if slices.ContainsFunc(got, func(s float64) bool { return s < c.seconds-0.1 || s > c.seconds+0.1 }) {
				t.Errorf("%s: the parts, the picture and the sound of version %d last %.2f seconds, want %.2f", c.name, i, got, c.seconds)
			}
		}
	}

	text := filepath.Join(t.TempDir(), "text.mp4")
	for name, content := range map[string]string{
		"text":     "This is not a video.",
		"playlist": "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\n" + phone + "\n#EXT-X-ENDLIST\n",
		"list":     "ffconcat version 1.0\nfile '" + phone + "'\n",
	} {
		if err := os.WriteFile(text, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var bad *Error
		if err := convert(text, t.TempDir()); !errors.As(err, &bad) || !bad.Final {
			t.Errorf("%s: %v", name, err)
		}
	}
	var bad *Error
	if err := convert(ffmpeg("sound.mp4", sound+"2"), t.TempDir()); !errors.As(err, &bad) || !bad.Final || !strings.Contains(bad.Message, errNoPicture.Error()) {
		t.Errorf("only sound: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "open-lms-video")); left != nil {
		t.Error("the converter leaves files behind")
	}
}
