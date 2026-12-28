package convert

import (
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
)

// Document returns the PDF of a Word or PowerPoint file. The converter is Gotenberg, which runs
// LibreOffice and recognizes the type by the name.
func Document(ctx context.Context, url, name string, file io.Reader) (io.ReadCloser, error) {
	body, w := io.Pipe()
	// Stops the writer if the converter does not read everything.
	defer body.Close()
	form := multipart.NewWriter(w)
	go func() { w.CloseWithError(writeForm(form, name, file)) }()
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
	return nil, failure(res)
}

func writeForm(form *multipart.Writer, name string, file io.Reader) error {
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
