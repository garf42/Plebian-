package browser

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"plebian/server/models"
)

// scripted is a sub-agent model that answers with the given replies in turn (the last
// one repeats) and counts its calls.
type scripted struct {
	mu      sync.Mutex
	replies [][]models.Block
	calls   int
}

func (m *scripted) B(context.Context) int                              { return 1 << 20 }
func (m *scripted) Count(context.Context, models.Request) (int, error) { return 1, nil }
func (m *scripted) CountText(b []byte) int                             { return len(b) }
func (m *scripted) Send(context.Context, models.Request) (models.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.replies[min(m.calls, len(m.replies)-1)]
	m.calls++
	return models.Response{Content: r}, nil
}

func (m *scripted) called() int { m.mu.Lock(); defer m.mu.Unlock(); return m.calls }

// D17 (n.browser), G011: two browse tasks at once share the guard, so one task's Settle
// and the other's Step both raise the same group and one action's requests become two
// drafts. The interleaving is driven with channels: task A's Settle is inside Draft when
// task B starts; Draft returns only once B has drafted too or has ended. A Box runs one
// browse task at a time, so B is refused with a reading, its model never asked, and a
// task after A runs.
func TestOneBrowseTaskAtATime(t *testing.T) {
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "page", Version: "0"}, nil)
	srv.AddTool(&mcp.Tool{Name: "browser_click", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "clicked"}}}, nil
		})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "box", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	entered, second, bDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var groups []int64
	g := &Guard{Draft: func(_ context.Context, group int64, _ []Request) (int64, error) {
		mu.Lock()
		groups = append(groups, group)
		n := len(groups)
		mu.Unlock()
		switch n {
		case 1:
			close(entered)
			select { // B drafts the same group, or B ends
			case <-second:
			case <-bDone:
			}
		case 2:
			close(second)
		}
		return int64(100 + n), nil
	}}
	// Task A's action 0 held the page's POST.
	g.groups = map[int64][]held{0: {{req: Request{Method: "POST", URL: "https://shop.example/api/orders"}}}}
	g.drafted, g.byDraft = map[int64]int64{}, map[int64]int64{}
	g.open = true
	box := &Box{guard: g, session: s}

	text := func(s string) []models.Block { return []models.Block{{Type: "text", Text: s}} }
	click := []models.Block{{Type: "tool_use", ID: "c1", Name: "browser_click", Input: json.RawMessage(`{}`)}}
	a := &scripted{replies: [][]models.Block{text("Ordered.")}}
	b := &scripted{replies: [][]models.Block{click, text("Clicked.")}}
	in := json.RawMessage(`{"task":"order gravel"}`)

	aDone := make(chan string)
	go func() {
		r, _ := Browse{B: box, Model: a}.Run(ctx, in) // A ends: Settle raises group 0
		aDone <- string(r.Reading)
	}()
	<-entered
	var bRead string
	go func() {
		r, _ := Browse{B: box, Model: b}.Run(ctx, in) // B's action: Step raises its last action, group 0
		bRead = string(r.Reading)
		close(bDone)
	}()
	aRead := <-aDone
	<-bDone
	mu.Lock()
	raised := append([]int64(nil), groups...)
	mu.Unlock()
	if len(raised) != 1 {
		t.Fatalf("one group raised as %d drafts: groups %v; A said %q; B said %q", len(raised), raised, aRead, bRead)
	}
	if !strings.Contains(aRead, "draft 101") {
		t.Fatalf("task A's reading names no draft: %q", aRead)
	}
	if b.called() != 0 || !strings.Contains(bRead, "one runs at a time") {
		t.Fatalf("a browse task while another ran: its model asked %d times; it said %q", b.called(), bRead)
	}
	// Once A has ended a task runs.
	c := &scripted{replies: [][]models.Block{click, text("Clicked.")}}
	if r, _ := (Browse{B: box, Model: c}).Run(ctx, in); c.called() != 2 || r.Exit != 0 {
		t.Fatalf("the task after A: its model asked %d times; exit %d, %q", c.called(), r.Exit, r.Reading)
	}
}
