package handler

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

// decodeBody reads a JSON request body into dst. It answers 400 and returns
// false when the body is not valid JSON for dst.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// sentText is the value of an optional field, or null when the body did not
// name it.
func sentText(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

// decodeBodyFields is decodeBody for a partial update: it also returns the
// fields the body names, so a handler can tell an omitted one from an empty one.
func decodeBodyFields(w http.ResponseWriter, r *http.Request, dst any) (map[string]json.RawMessage, bool) {
	fields, err := decodeJSONBodyWithRawFields(r.Body, dst)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	return fields, true
}
