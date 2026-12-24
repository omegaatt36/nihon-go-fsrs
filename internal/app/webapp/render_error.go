package webapp

import (
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

func renderError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	webpart.RenderError(w, r, status, msg)
}
