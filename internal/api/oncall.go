package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/FadhlanHawali/lajurops/internal/auth"
	"github.com/FadhlanHawali/lajurops/internal/store"
)

// The on-call schedule of the whole bureau (docs/design/oncall.md). Everyone
// sees it; only admins change it. It isn't under /admin, which also needs a
// Keycloak admin client.

// requireAdmin writes the error response for everyone but admins.
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if auth.From(r.Context()).IsAdmin {
		return true
	}
	forbidden(w, levelAdmin)
	return false
}

// dayRange reads the optional days ?from= and ?to=.
func dayRange(r *http.Request) (from, to string, err error) {
	from, to = r.URL.Query().Get("from"), r.URL.Query().Get("to")
	for _, day := range []string{from, to} {
		if day != "" {
			if err := store.ParseOnCallDay(day); err != nil {
				return "", "", err
			}
		}
	}
	return from, to, nil
}

// onCallViewer is whose turns the caller may see the details of ("" for
// admins: everyone's), and the workspaces they can open.
func (a *API) onCallViewer(r *http.Request) (userID string, visible []string, err error) {
	if p := auth.From(r.Context()); !p.IsAdmin {
		userID = p.ID
	}
	visible, err = a.visible(r)
	return userID, visible, err
}

func (a *API) onCallDays(w http.ResponseWriter, r *http.Request) {
	from, to, err := dayRange(r)
	if err != nil {
		respond(w, nil, err)
		return
	}
	out, err := a.store.OnCallSchedule(r.Context(), time.Now(), from, to)
	respond(w, out, err)
}

func (a *API) onCallClashes(w http.ResponseWriter, r *http.Request) {
	from, to, err := dayRange(r)
	if err != nil {
		respond(w, nil, err)
		return
	}
	userID, visible, err := a.onCallViewer(r)
	if err != nil {
		respond(w, nil, err)
		return
	}
	out, err := a.store.OnCallClashes(r.Context(), time.Now(), userID, visible, from, to)
	respond(w, out, err)
}

// onCallSwaps lists teammates who could take over ?turn=<first day>&pic=<1-4>.
// When people share the turn, an admin says whose part with &user=<id>.
func (a *API) onCallSwaps(w http.ResponseWriter, r *http.Request) {
	turn, pic := r.URL.Query().Get("turn"), r.URL.Query().Get("pic")
	if err := store.ParseOnCallDay(turn); err != nil {
		respond(w, nil, err)
		return
	}
	if len(pic) != 1 || pic < "1" || pic > "4" {
		respond(w, nil, store.InvalidError{Msg: "pic must be 1 to 4"})
		return
	}
	userID, visible, err := a.onCallViewer(r)
	if err != nil {
		respond(w, nil, err)
		return
	}
	admin := userID == ""
	if admin {
		userID = r.URL.Query().Get("user")
	}
	out, err := a.store.OnCallSwaps(r.Context(), time.Now(), userID, visible, turn, int(pic[0]-'0'))
	if errors.Is(err, store.ErrNotYourTurn) && admin {
		err = store.ErrNotFound // they don't hold it any more
	} else if errors.Is(err, store.ErrNotYourTurn) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "you can only see swaps for your own turns"})
		return
	}
	respond(w, out, err)
}

// onCallFree lists the teammates of ?user=<id> who could do a task from ?start=
// to ?end= instead, for the task form. ?task=<id> is that task, if it exists.
func (a *API) onCallFree(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	start, err1 := time.Parse(time.RFC3339, q.Get("start"))
	end, err2 := time.Parse(time.RFC3339, q.Get("end"))
	if err1 != nil || err2 != nil {
		respond(w, nil, store.InvalidError{Msg: "start and end must be times"})
		return
	}
	out, err := a.store.OnCallFree(r.Context(), time.Now(), q.Get("user"), start, end, q.Get("task"))
	respond(w, out, err)
}

func (a *API) onCallSettings(w http.ResponseWriter, r *http.Request) {
	st, err := a.store.OnCallSettings(r.Context(), auth.From(r.Context()).IsAdmin)
	respond(w, st, err)
}

func (a *API) saveOnCallSettings(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var in store.OnCallSettingsInput
	if err := decode(r, &in); err != nil {
		respond(w, nil, err)
		return
	}
	st, err := a.store.SaveOnCallSettings(r.Context(), in)
	respond(w, st, err)
}

// importOnCall checks pasted rows (?dry_run=true) or saves them.
func (a *API) importOnCall(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var in store.OnCallImport
	if err := decode(r, &in); err != nil {
		respond(w, nil, err)
		return
	}
	dryRun := r.URL.Query().Get("dry_run") == "true"
	out, err := a.store.ImportOnCall(r.Context(), time.Now(), auth.From(r.Context()).ID, in, dryRun)
	if errors.Is(err, store.ErrOnCallChanged) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "oncall_changed"})
		return
	}
	respond(w, out, err)
}

// setInitial sets or clears (null) a person's initials: {"initial": "ABC"}.
func (a *API) setInitial(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var in struct {
		Initial *string `json:"initial"`
	}
	if err := decode(r, &in); err != nil {
		respond(w, nil, err)
		return
	}
	u, err := a.store.SetInitial(r.Context(), chi.URLParam(r, "id"), in.Initial)
	respond(w, u, err)
}
