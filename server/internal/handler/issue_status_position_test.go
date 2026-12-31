package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Only an explicit position moves an issue: dragging sends one, a plain status
// change does not.

func issuePosition(t *testing.T, issueID string) float64 {
	t.Helper()
	var pos float64
	dbfx.QueryRow(t, `SELECT position FROM issue WHERE id = $1`, issueID).Scan(&pos)
	return pos
}

// TestUpdateIssueStatusKeepsExplicitPosition covers cross-column drag-and-drop,
// which sends status and position together and means the slot it dropped on.
func TestUpdateIssueStatusKeepsExplicitPosition(t *testing.T) {
	dbfx.Issue(t, "status-position explicit destination issue", testutil.Cols{
		"status":   "done",
		"position": -1000.0,
	})
	moving := dbfx.Issue(t, "status-position explicit moving issue", testutil.Cols{
		"status":   "todo",
		"position": -1.0,
	})

	const dropped = -12.5
	var updated IssueResponse
	testutil.Call(t, testHandler.UpdateIssue, testutil.WithURLParams(
		newRequest(http.MethodPut, "/api/issues/"+moving, map[string]any{
			"status":   "done",
			"position": dropped,
		}),
		"id", moving,
	)).Want(http.StatusOK).JSON(&updated)

	if updated.Position != dropped {
		t.Errorf("position after drag = %v, want the dropped slot %v", updated.Position, dropped)
	}
}

// TestUpdateIssueWithoutStatusChangeKeepsPosition guards the other direction:
// editing an issue in place must not shuffle the column it is already in.
func TestUpdateIssueWithoutStatusChangeKeepsPosition(t *testing.T) {
	issueID := dbfx.Issue(t, "status-position untouched issue", testutil.Cols{
		"status":   "todo",
		"position": -3.5,
	})

	var updated IssueResponse
	testutil.Call(t, testHandler.UpdateIssue, testutil.WithURLParams(
		newRequest(http.MethodPut, "/api/issues/"+issueID, map[string]any{
			"title":  "status-position untouched issue, retitled",
			"status": "todo",
		}),
		"id", issueID,
	)).Want(http.StatusOK).JSON(&updated)

	if updated.Position != -3.5 {
		t.Errorf("position after in-place edit = %v, want it left at -3.5", updated.Position)
	}
}

// TestUpdateIssueStatusQueryNoopKeepsPosition pins the same-status write: a
// re-delivered GitHub webhook or a repeated completion must not walk the issue
// further up its own column on every call.
func TestUpdateIssueStatusQueryNoopKeepsPosition(t *testing.T) {
	issueID := dbfx.Issue(t, "direct status-position noop issue", testutil.Cols{
		"status":   "done",
		"position": -4.25,
	})

	if _, err := testHandler.Queries.UpdateIssueStatus(context.Background(), db.UpdateIssueStatusParams{
		ID:          parseUUID(issueID),
		Status:      "done",
		WorkspaceID: parseUUID(testWorkspaceID),
	}); err != nil {
		t.Fatalf("UpdateIssueStatus: %v", err)
	}

	if got := issuePosition(t, issueID); got != -4.25 {
		t.Errorf("position after same-status write = %v, want it left at -4.25", got)
	}
}
