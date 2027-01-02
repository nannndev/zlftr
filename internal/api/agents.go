package api

import (
	"cmp"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	// Jeda berpikir agent di antara dua tool masih dihitung sedang memakai
	agentActiveFor  = 2 * time.Minute
	agentNameLength = 40
)

type agentActivity struct {
	Name     string    `json:"name"`
	Tool     string    `json:"tool"`
	Busy     bool      `json:"busy"`
	LastSeen time.Time `json:"last_seen"`

	session string
	running int
}

// agentTracker mengingat agent MCP yang sedang memakai zlftr. Hanya di memori: isinya basi setelah server mati.
type agentTracker struct {
	mu     sync.Mutex
	agents map[string]*agentActivity
	broker *SSEBroker
	now    func() time.Time
}

func newAgentTracker(broker *SSEBroker) *agentTracker {
	return &agentTracker{agents: map[string]*agentActivity{}, broker: broker, now: time.Now}
}

func (t *agentTracker) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := r.Header.Get("X-Zlftr-Session")
		if session == "" {
			next.ServeHTTP(w, r)
			return
		}
		name := []rune(cmp.Or(r.Header.Get("X-Zlftr-Agent"), "Agent"))
		t.mark(session, string(name[:min(len(name), agentNameLength)]), r.Header.Get("X-Zlftr-Tool"), 1)
		defer t.mark(session, "", "", -1)
		next.ServeHTTP(w, r)
	})
}

func (t *agentTracker) mark(session, name, tool string, running int) {
	t.mu.Lock()
	a := t.agents[session]
	if a == nil {
		a = &agentActivity{session: session}
		t.agents[session] = a
	}
	a.Name, a.Tool = cmp.Or(name, a.Name), cmp.Or(tool, a.Tool)
	a.running += running
	a.LastSeen = t.now().UTC()
	t.mu.Unlock()
	if t.broker != nil {
		t.broker.Publish(Event{Type: "agent.activity", Payload: map[string]any{"agents": t.active("")}})
	}
}

// active mengembalikan agent yang masih dipakai, yang terbaru lebih dulu, tanpa sesi except.
func (t *agentTracker) active(except string) []agentActivity {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []agentActivity{}
	for id, a := range t.agents {
		if a.running == 0 && t.now().Sub(a.LastSeen) > agentActiveFor {
			delete(t.agents, id)
			continue
		}
		if id != except {
			item := *a
			item.Busy = a.running > 0
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b agentActivity) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

func (t *agentTracker) list(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"agents": t.active(r.Header.Get("X-Zlftr-Session"))})
}
