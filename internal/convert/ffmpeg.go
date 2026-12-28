package convert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// quality is one of the versions of a video.
type quality struct {
	width, height int
	// kbps limits the bit rate of the picture.
	kbps int
}

// The usual sizes of the shorter side, with bit rates that are enough for them.
var steps = []struct{ size, kbps int }{{1080, 4500}, {720, 2400}, {480, 1100}, {360, 600}, {240, 300}}

// qualities returns the versions to make of a picture, largest first. None is larger than the
// picture itself.
func qualities(width, height int) []quality {
	short, long := min(width, height), max(width, height)
	size := min(short, 1080, 1920*short/long)
	even := func(n int) int { return max(2, (n+1)/2*2) }
	var list []quality
	last := math.MaxInt
	for i, s := range steps {
		if i+1 < len(steps) && steps[i+1].size >= size {
			continue // The next bit rate is enough, too.
		}
		// Versions of nearly the same size would only cost time and space.
		if now := min(size, s.size); now <= last/5*4 {
			last = now
			q := quality{even(now * long / short), even(now), s.kbps}
			if width < height {
				q.width, q.height = q.height, q.width
			}
			list = append(list, q)
		}
	}
	return list
}

// source is what matters about an uploaded video.
type source struct {
	// picture and sound are the numbers of the streams in the file. sound is -1 if there is none.
	picture, sound int
	// width and height are those that people see.
	width, height int
	rate          string
	seconds       float64
	// interlaced videos come from old cameras. transfer is set for the bright colors of new phones.
	interlaced bool
	transfer   string
}

var (
	errNoPicture = errors.New("there is no picture in it")
	// What people upload is only read as a video. Some formats would otherwise open further files
	// or addresses.
	limits = []string{"-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,avi,asf,flv,mpegts,mpeg,ogg"}
)

func probe(ctx context.Context, dir string) (source, error) {
	out, err := run(ctx, dir, "ffprobe", append(limits, "-v", "error", "-show_streams", "-of", "json", "source")...)
	if err != nil {
		return source{}, err
	}
	var found struct {
		Streams []struct {
			Index         int
			Type          string `json:"codec_type"`
			Codec         string `json:"codec_name"`
			Width, Height int
			Aspect        string `json:"sample_aspect_ratio"`
			Rate          string `json:"r_frame_rate"`
			Average       string `json:"avg_frame_rate"`
			Order         string `json:"field_order"`
			Transfer      string `json:"color_transfer"`
			Disposition   struct {
				Cover int `json:"attached_pic"`
			}
			SideData []struct{ Rotation float64 } `json:"side_data_list"`
		}
	}
	if err := json.Unmarshal(out, &found); err != nil {
		return source{}, err
	}
	s := source{picture: -1, sound: -1}
	for _, f := range found.Streams {
		switch {
		case f.Type == "audio" && f.Codec != "" && s.sound < 0:
			s.sound = f.Index
		case f.Type == "video" && f.Width > 0 && f.Height > 0 && f.Disposition.Cover == 0 && s.picture < 0:
			s.picture, s.width, s.height = f.Index, f.Width, f.Height
			// The dots of some old formats are not square.
			var x, y int
			if _, err := fmt.Sscanf(f.Aspect, "%d:%d", &x, &y); err == nil && x > 0 && y > 0 {
				s.width = max(1, s.width*x/y)
			}
			for _, d := range f.SideData {
				if int(math.Abs(d.Rotation))%180 == 90 {
					s.width, s.height = s.height, s.width
				}
			}
			s.rate = rate(f.Rate, f.Average)
			s.interlaced = slices.Contains([]string{"tt", "bb", "tb", "bt"}, f.Order)
			if f.Transfer == "smpte2084" || f.Transfer == "arib-std-b67" {
				s.transfer = f.Transfer
			}
		}
	}
	if s.picture < 0 {
		return source{}, errNoPicture
	}
	// What files say about their length is often missing or wrong.
	out, err = run(ctx, dir, "ffprobe", append(limits, "-v", "error", "-show_entries", "packet=stream_index,pts_time,dts_time,duration_time", "-of", "csv=p=0", "source")...)
	s.seconds = length(string(out), s.picture, s.sound)
	return s, err
}

// rate returns how many pictures per second to use. Recordings of screens and calls have no
// regular rate, and more than 30 cost a lot without helping anyone to learn.
func rate(usual, average string) string {
	var n, d int
	var a, b float64
	_, _ = fmt.Sscanf(usual, "%d/%d", &n, &d)
	_, _ = fmt.Sscanf(average, "%f/%f", &a, &b)
	r := float64(n) / float64(d)
	// Unknown rates are 0/0, which fails every comparison.
	if regular := r <= 120 && math.Abs(a/b/r-1) < 0.02; !regular {
		return "30"
	}
	for float64(n)/float64(d) > 31 {
		d *= 2
	}
	return fmt.Sprintf("%d/%d", n, d)
}

// length returns the time from the first to the last moment in the given streams. Every line of
// the list has a stream and two times and the duration of one of its parts.
func length(list string, streams ...int) float64 {
	first, last := math.Inf(1), math.Inf(-1)
	for line := range strings.Lines(list) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 4 {
			continue
		}
		if n, err := strconv.Atoi(f[0]); err != nil || !slices.Contains(streams, n) {
			continue
		}
		at, err := strconv.ParseFloat(f[1], 64)
		if err != nil {
			if at, err = strconv.ParseFloat(f[2], 64); err != nil {
				continue
			}
		}
		lasts, _ := strconv.ParseFloat(f[3], 64)
		first, last = min(first, at), max(last, at+lasts)
	}
	return max(0, last-first)
}

// arguments tell ffmpeg to make all versions of a video at once. Each is one file, with a list of
// its parts of four seconds. Players choose a version for every part.
func (s source) arguments() []string {
	list := qualities(s.width, s.height)
	// What the versions have in common is done only once, in the largest size.
	picture := fmt.Sprintf("[0:%d]", s.picture)
	if s.interlaced {
		picture += "yadif=deint=interlaced,"
	}
	picture += fmt.Sprintf("fps=%s:start_time=0,scale=%d:%d:out_range=tv,", s.rate, list[0].width, list[0].height)
	if s.transfer != "" {
		// Keeps faces as bright as they were, and only makes lights darker.
		picture += "zscale=tin=" + s.transfer + ":min=bt2020nc:pin=bt2020:t=linear:npl=203,format=gbrpf32le," +
			"zscale=p=bt709,tonemap=mobius:desat=0,zscale=t=bt709:m=bt709:r=tv,"
	}
	// Players stop for ever where either the sound or the picture ends. So the last picture stays,
	// and silence follows the sound, until -t ends both.
	picture += fmt.Sprintf("format=yuv420p,tpad=stop=-1:stop_mode=clone,split=%d", len(list))
	sound := fmt.Sprintf(";[0:%d]aresample=48000:async=1:first_pts=0,apad,asplit=%d", s.sound, len(list))
	var sizes string
	var maps, versions []string
	for i, q := range list {
		n := strconv.Itoa(i)
		picture += "[p" + n + "]"
		sizes += fmt.Sprintf(";[p%d]scale=%d:%d,setsar=1[v%d]", i, q.width, q.height, i)
		maps = append(maps, "-map", "[v"+n+"]", "-maxrate:v:"+n, strconv.Itoa(q.kbps)+"k", "-bufsize:v:"+n, strconv.Itoa(2*q.kbps)+"k")
		version := "v:" + n
		if s.sound >= 0 {
			sound += "[a" + n + "]"
			maps = append(maps, "-map", "[a"+n+"]")
			version += ",a:" + n
		}
		versions = append(versions, version)
	}
	filter := picture + sizes
	if s.sound >= 0 {
		filter += sound
	}
	// Some players start with the first version, which must not be too much for a phone.
	middle := slices.IndexFunc(list, func(q quality) bool { return min(q.width, q.height) <= 480 })
	versions = slices.Concat(versions[middle:], versions[:middle])
	threads := strconv.Itoa(min(runtime.GOMAXPROCS(0), 8))
	return slices.Concat([]string{"-nostdin", "-v", "error", "-filter_complex_threads", threads, "-threads", threads},
		limits, []string{"-i", "source", "-filter_complex", filter}, maps, []string{
			// Phones write the place of a recording into the file.
			"-map_metadata", "-1", "-map_chapters", "-1",
			"-t", strconv.FormatFloat(s.seconds, 'f', 3, 64), "-threads", threads,
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-force_key_frames", "expr:gte(t,n_forced*4)",
			"-c:a", "aac", "-b:a", "96k", "-ac", "2",
			"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_segment_type", "fmp4",
			"-hls_flags", "single_file+independent_segments", "-master_pl_name", playlist,
			"-var_stream_map", strings.Join(versions, " "), "-hls_segment_filename", "%v.mp4", "%v.m3u8"})
}

// stream makes all versions of the file "source" in the same folder.
func stream(ctx context.Context, dir string) error {
	s, err := probe(ctx, dir)
	if err != nil {
		return err
	}
	if _, err := run(ctx, dir, "ffmpeg", s.arguments()...); err != nil {
		return err
	}
	// The picture to show before the video starts is a typical one of the first seconds.
	_, err = run(ctx, dir, "ffmpeg", "-nostdin", "-v", "error", "-i", "0.mp4", "-vf", "thumbnail", "-frames:v", "1", "-update", "1", "-q:v", "4", "cover.jpg")
	return err
}

func run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	var messages tail
	cmd.Stdout, cmd.Stderr = &out, &messages
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, messages)
	}
	return out.Bytes(), nil
}

// tail keeps the end of what a program writes, because a damaged video can cause a message for
// every picture.
type tail []byte

func (t *tail) Write(b []byte) (int, error) {
	*t = append(*t, b...)
	*t = (*t)[max(0, len(*t)-500):]
	return len(b), nil
}
