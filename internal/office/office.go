// Package office makes PDFs of Word and PowerPoint files with Gotenberg, which runs LibreOffice
// in a container of its own.
package office

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
)

// Error is what the converter says about a file that it could not convert. Any other error is
// not about the file.
type Error struct {
	// Final means that another attempt would end in the same way, for example because the file
	// is damaged or protected with a password.
	Final   bool
	Message string
}

func (e *Error) Error() string { return "converter: " + e.Message }

// Convert returns the PDF of a file. The converter recognizes the type by the name.
func Convert(ctx context.Context, url, name string, file io.Reader) (io.ReadCloser, error) {
	body, w := io.Pipe()
	// Stops the writer if the converter does not read everything.
	defer body.Close()
	form := multipart.NewWriter(w)
	go func() { w.CloseWithError(write(form, name, file)) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/forms/libreoffice/convert", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK && res.Header.Get("Content-Type") == "application/pdf" {
		return res.Body, nil
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(res.Body, 500))
	message := res.Status + " " + strings.TrimSpace(string(text))
	switch res.StatusCode {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return nil, &Error{Final: true, Message: message}
	case http.StatusInternalServerError, http.StatusServiceUnavailable:
		// For example because it took too long.
		return nil, &Error{Message: message}
	}
	return nil, fmt.Errorf("no converter at %s: %s", url, message)
}

func write(form *multipart.Writer, name string, file io.Reader) error {
	// Photos in full size make PDFs that are too heavy for phones, and take a lot of memory.
	if err := form.WriteField("downscaleImagesTo", "2000"); err != nil {
		return err
	}
	part, err := form.CreateFormFile("files", "document"+strings.ToLower(filepath.Ext(name)))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, file); err != nil {
		return err
	}
	return form.Close()
}
