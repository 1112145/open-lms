package convert

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptrace"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// playlist is the last part of a video, and leads to the others.
const playlist = "master.m3u8"

// Video makes versions of a video in several qualities, between which players can change at any
// time, as described by the standard HLS. The converter is a VideoServer. save gets the parts.
func Video(ctx context.Context, url string, file io.Reader, save func(name string, part io.Reader) error) error {
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteRequest: func(i httptrace.WroteRequestInfo) { sent.Store(i.Err == nil) }}
	// The file belongs to the caller, who also closes it.
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, url+"/video", io.NopCloser(file))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	switch {
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return &Error{Final: true, Message: "it takes too long"}
	case err != nil && ctx.Err() == nil && sent.Load():
		// The converter had the whole file, which may have been too much for it.
		return &Error{Message: err.Error()}
	case err != nil:
		return err
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Type") != "application/x-tar" {
		return failure(res)
	}
	parts, last := tar.NewReader(res.Body), ""
	for {
		h, err := parts.Next()
		if err == io.EOF && last == playlist {
			return nil
		}
		if err != nil {
			return fmt.Errorf("the answer ends after %q: %w", last, err)
		}
		last = h.Name
		if err := save(last, parts); err != nil {
			return err
		}
	}
}

// VideoServer answers the requests that Video makes. It uses ffmpeg.
func VideoServer(addr string) (*http.Server, error) {
	for _, program := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(program); err != nil {
			return nil, err
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(http.ResponseWriter, *http.Request) {})
	// One video keeps all processors busy, so others have to wait.
	var one sync.Mutex
	mux.HandleFunc("POST /video", func(w http.ResponseWriter, r *http.Request) {
		one.Lock()
		defer one.Unlock()
		start := time.Now()
		dir := filepath.Join(os.TempDir(), "open-lms-video")
		defer os.RemoveAll(dir)
		if err := makeParts(r, dir); err != nil {
			slog.Warn("a video was not converted", "after", time.Since(start).String(), "error", err)
			http.Error(w, err.Error(), status(err))
			return
		}
		slog.Info("a video was converted", "after", time.Since(start).String())
		w.Header().Set("Content-Type", "application/x-tar")
		parts := tar.NewWriter(w)
		// The parts come in the order of their names, so the playlist is the last one.
		if err := errors.Join(parts.AddFS(os.DirFS(dir)), parts.Close()); err != nil {
			slog.Warn("a video was not sent", "error", err)
		}
	})
	// Large videos take hours, so only the start of a request has a limit.
	return &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}, nil
}

// makeParts leaves the folder with nothing but the parts of the video in the request.
func makeParts(r *http.Request, dir string) error {
	// Something is left there if the last video was too much for the whole program.
	if err := errors.Join(os.RemoveAll(dir), os.Mkdir(dir, 0o700)); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(dir, "source"))
	if err != nil {
		return err
	}
	_, err = io.Copy(file, r.Body)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := stream(r.Context(), dir); err != nil {
		return err
	}
	return os.Remove(file.Name())
}

// status tells whether an error is about the file. See failure.
func status(err error) int {
	var exit *exec.ExitError
	switch {
	case errors.Is(err, errNoPicture):
		return http.StatusUnprocessableEntity
	case !errors.As(err, &exit) || strings.Contains(err.Error(), "No space left on device"):
		return http.StatusInsufficientStorage
	case exit.Exited():
		return http.StatusUnprocessableEntity
	}
	// Something stopped ffmpeg, for example because it needed too much memory.
	return http.StatusInternalServerError
}
