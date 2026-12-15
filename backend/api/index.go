package handler

import (
	"net/http"

	"github.com/flow-payment-app/backend/vercelbridge"
)

// Handler is the sole Vercel Go Serverless entrypoint.
func Handler(w http.ResponseWriter, r *http.Request) {
	vercelbridge.ServeHTTP(w, r)
}
