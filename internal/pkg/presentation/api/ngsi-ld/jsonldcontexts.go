package ngsild

import (
	"log/slog"
	"net/http"

	"github.com/diwise/context-broker/assets/jsonldcontexts"
	"github.com/go-chi/chi/v5"
)

// TODO: Load from file in file system instead of hardcoding a constant
const DefaultContext string = `{
    "@context": [
        "https://raw.githubusercontent.com/diwise/context-broker/main/assets/jsonldcontexts/default-context.jsonld"
    ]
}`

func NewServeContextHandler(logger *slog.Logger) http.HandlerFunc {
	contexts := map[string][]byte{
		"default-context.jsonld": []byte(DefaultContext),

		// Mintaka needs the core context at startup, but recent versions of Orion-LD do not serve it
		"ngsi-ld-core-context-v1.6.jsonld": jsonldcontexts.CoreContext,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contextID := chi.URLParam(r, "contextId")

		responseBytes, ok := contexts[contextID]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		logger.Info("context requested from client", "context", contextID)

		w.Header().Add("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(responseBytes)
	})
}
