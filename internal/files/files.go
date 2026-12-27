// Package files keeps uploaded files on local disk or in an S3-compatible service.
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// Upload tells the browser where to send a file.
type Upload struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	// Parts is true when the file may be sent in several requests, see Disk.Save.
	Parts bool `json:"parts"`
}

type Storage interface {
	UploadTarget(ctx context.Context, f store.File) (Upload, error)
	// Size returns the size of what was uploaded, or an error when there is nothing.
	Size(ctx context.Context, id uuid.UUID) (int64, error)
	Serve(w http.ResponseWriter, r *http.Request, f store.File) error
	// Open reads a file on the server.
	Open(ctx context.Context, id uuid.UUID) (io.ReadSeekCloser, error)
	// Put stores a file that the server has made. If reading it fails, nothing is stored.
	Put(ctx context.Context, id uuid.UUID, r io.Reader) error
	Delete(ctx context.Context, id uuid.UUID) error
	// Origin is the other site that browsers talk to, or empty.
	Origin() string
}

func New(cfg config.Config) (Storage, error) {
	if cfg.S3.Endpoint != "" {
		return newS3(cfg.S3)
	}
	if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
		return nil, fmt.Errorf("storage folder: %w", err)
	}
	return &Disk{dir: cfg.StorageDir}, nil
}

// Types that browsers show without running any code from the file. Everything else, such as
// HTML and SVG, is only offered as a download.
var inline = map[string]bool{
	"application/pdf": true,
	"image/png":       true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"video/mp4": true, "video/webm": true,
	"audio/mpeg": true, "audio/mp4": true, "audio/ogg": true, "audio/wav": true,
}

func headers(f store.File) (contentType, disposition string) {
	kind := "attachment"
	contentType = "application/octet-stream"
	if inline[f.ContentType] {
		kind, contentType = "inline", f.ContentType
	}
	return contentType, mime.FormatMediaType(kind, map[string]string{"filename": f.Name})
}

type Disk struct{ dir string }

func (d *Disk) Origin() string { return "" }

func (d *Disk) path(id uuid.UUID) string {
	s := id.String()
	return filepath.Join(d.dir, s[:2], s)
}

func (d *Disk) UploadTarget(_ context.Context, f store.File) (Upload, error) {
	return Upload{URL: "/api/files/" + f.ID.String() + "/content", Headers: map[string]string{}, Parts: true}, nil
}

var ErrMissingPart = errors.New("an earlier part of the upload is missing")

// Save writes one part of a file, starting at offset. Nobody can open the file before all of
// it has arrived, so a part that was cut off is simply sent again. Nothing is ever removed:
// the same part arriving twice, even at the same time, writes the same bytes to the same place.
func (d *Disk) Save(f store.File, offset int64, body io.Reader) (err error) {
	path := d.path(f.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if offset > info.Size() {
		return ErrMissingPart
	}
	_, err = io.Copy(io.NewOffsetWriter(file, offset), body)
	return err
}

func (d *Disk) Size(_ context.Context, id uuid.UUID) (int64, error) {
	info, err := os.Stat(d.path(id))
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (d *Disk) Serve(w http.ResponseWriter, r *http.Request, f store.File) error {
	file, err := os.Open(d.path(f.ID))
	if err != nil {
		return err
	}
	defer file.Close()
	contentType, disposition := headers(f)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	// Handles the partial requests that video players make.
	http.ServeContent(w, r, "", f.CreatedAt, file)
	return nil
}

func (d *Disk) Open(_ context.Context, id uuid.UUID) (io.ReadSeekCloser, error) {
	return os.Open(d.path(id))
}

func (d *Disk) Put(_ context.Context, id uuid.UUID, r io.Reader) error {
	path := d.path(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), id.String()+"-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(file, r)
	if err = errors.Join(err, file.Close()); err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}

func (d *Disk) Delete(_ context.Context, id uuid.UUID) error {
	if err := os.Remove(d.path(id)); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type s3 struct {
	client *minio.Client
	bucket string
}

const linkLife = 6 * time.Hour

func newS3(c config.S3) (*s3, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, err
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Secure: u.Scheme == "https", Region: c.Region,
		// Keeps every file on the endpoint's own address, which the page's security policy allows.
		BucketLookup: minio.BucketLookupPath,
	})
	return &s3{client, c.Bucket}, err
}

func (s *s3) Origin() string {
	return s.client.EndpointURL().Scheme + "://" + s.client.EndpointURL().Host
}

func (s *s3) UploadTarget(ctx context.Context, f store.File) (Upload, error) {
	u, err := s.client.PresignedPutObject(ctx, s.bucket, f.ID.String(), linkLife)
	if err != nil {
		return Upload{}, err
	}
	return Upload{URL: u.String(), Headers: map[string]string{}}, nil
}

func (s *s3) Size(ctx context.Context, id uuid.UUID) (int64, error) {
	info, err := s.client.StatObject(ctx, s.bucket, id.String(), minio.StatObjectOptions{})
	return info.Size, err
}

func (s *s3) Serve(w http.ResponseWriter, r *http.Request, f store.File) error {
	contentType, disposition := headers(f)
	u, err := s.client.PresignedGetObject(r.Context(), s.bucket, f.ID.String(), linkLife, url.Values{
		"response-content-type": {contentType}, "response-content-disposition": {disposition},
	})
	if err != nil {
		return err
	}
	// The link stops working later, so the browser must not remember it for long.
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.Redirect(w, r, u.String(), http.StatusFound)
	return nil
}

func (s *s3) Open(ctx context.Context, id uuid.UUID) (io.ReadSeekCloser, error) {
	return s.client.GetObject(ctx, s.bucket, id.String(), minio.GetObjectOptions{})
}

func (s *s3) Put(ctx context.Context, id uuid.UUID, r io.Reader) error {
	// The size is not known, and without a size for the parts the client would keep 500 MB in memory.
	_, err := s.client.PutObject(ctx, s.bucket, id.String(), strict{r}, -1, minio.PutObjectOptions{PartSize: 16 << 20})
	return err
}

// strict reports input that was cut off in a way that the client notices. It takes the usual
// error, io.ErrUnexpectedEOF, for the end of the file.
type strict struct{ io.Reader }

func (s strict) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if err == io.ErrUnexpectedEOF {
		err = fmt.Errorf("cut off: %w", err)
	}
	return n, err
}

func (s *s3) Delete(ctx context.Context, id uuid.UUID) error {
	return s.client.RemoveObject(ctx, s.bucket, id.String(), minio.RemoveObjectOptions{})
}
