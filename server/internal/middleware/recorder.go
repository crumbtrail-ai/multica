package middleware

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// A request recorder stands in front of the server. It gives each request an id
// and takes the answer header below off again, so callers never see it. With it
// the recorder knows whose login session a request was.
//
// A check of a change sends recorded requests to a private copy, where nobody's
// session cookie is valid. There, and only there, a request runs as the person
// who made it. Two locks have to be open for that: the key that the check made
// for its copy, and the mark that it wrote into the copy's database.
//
// Keys of agents, daemons and programs (mat_, mdt_, mul_) are not told: a copy
// knows them already, by their hash.
const (
	recorderRequestHeader = "X-Crumbtrail-Request"
	recorderUserHeader    = "X-Crumbtrail-User"
	recorderRunAsHeader   = "X-Crumbtrail-Run-As"
	recorderKeyHeader     = "X-Crumbtrail-Replay-Key"
	recorderKeyEnv        = "CRUMBTRAIL_REPLAY_KEY"
	recorderKeyMinLen     = 32
)

var (
	recordedLive   = regexp.MustCompile("^[0-9a-f]{1,16}\\.[0-9]{1,20}$")
	recordedReplay = regexp.MustCompile("^s\\.[0-9]{1,18}$")
)

type recordedKey struct{}

// recordedRequest is what the recorder's headers say of one request.
type recordedRequest struct {
	// runAs is the user a check replays the request as; empty on the live app.
	runAs string
}

// Recorder reads the recorder's headers. It has to stand before Auth.
func Recorder(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	key := os.Getenv(recorderKeyEnv)
	if len(key) < recorderKeyMinLen {
		key = ""
	}
	if key != "" {
		slog.Error("this server is a private copy for a check: recorded requests run as the people who made them. Never set " + recorderKeyEnv + " on a live server")
	}
	var marked atomic.Bool
	onCopy := func(ctx context.Context) bool {
		if key == "" || pool == nil {
			return false
		}
		if marked.Load() {
			return true
		}
		digest := sha256.Sum256([]byte(key))
		var one int
		if err := pool.QueryRow(ctx, "select 1 from crumbtrail_scan.copy_mark where key_digest = $1", hex.EncodeToString(digest[:])).Scan(&one); err != nil {
			return false
		}
		marked.Store(true)
		return true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ids := strings.Split(strings.Join(r.Header.Values(recorderRequestHeader), ","), ",")
			id := strings.TrimSpace(ids[len(ids)-1])
			switch {
			case recordedLive.MatchString(id):
				r = r.WithContext(context.WithValue(r.Context(), recordedKey{}, recordedRequest{}))
			case recordedReplay.MatchString(id) && onCopy(r.Context()):
				var rec recordedRequest
				if subtle.ConstantTimeCompare([]byte(r.Header.Get(recorderKeyHeader)), []byte(key)) == 1 {
					rec.runAs = r.Header.Get(recorderRunAsHeader)
				}
				r = r.WithContext(context.WithValue(r.Context(), recordedKey{}, rec))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// replayedUser is the person a check replays this request as, if there is one.
func replayedUser(r *http.Request, queries *db.Queries) (db.User, bool) {
	rec, ok := r.Context().Value(recordedKey{}).(recordedRequest)
	if !ok || rec.runAs == "" || queries == nil {
		return db.User{}, false
	}
	id, err := util.ParseUUID(rec.runAs)
	if err != nil {
		return db.User{}, false
	}
	user, err := queries.GetUser(r.Context(), id)
	return user, err == nil
}

// tellRecorder names the signed-in person on the answer to a recorded request.
func tellRecorder(w http.ResponseWriter, r *http.Request, userID string) {
	if _, ok := r.Context().Value(recordedKey{}).(recordedRequest); ok {
		w.Header().Set(recorderUserHeader, userID)
	}
}
