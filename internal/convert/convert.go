// Package convert makes files that every browser can show, or play over a slow connection, of
// what people upload. The programs that open those files run in containers of their own.
package convert

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Error is what a converter says about a file that it could not convert. Any other error is
// not about the file.
type Error struct {
	// Final means that another attempt would end in the same way, for example because the file
	// is damaged or protected with a password.
	Final   bool
	Message string
}

func (e *Error) Error() string { return "converter: " + e.Message }

// failure returns the error for an answer without the result.
func failure(res *http.Response) error {
	text, _ := io.ReadAll(io.LimitReader(res.Body, 500))
	message := res.Status + " " + strings.TrimSpace(string(text))
	switch res.StatusCode {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return &Error{Final: true, Message: message}
	case http.StatusInternalServerError, http.StatusServiceUnavailable:
		// For example because it took too long.
		return &Error{Message: message}
	}
	return fmt.Errorf("no converter at %s: %s", res.Request.URL, message)
}
