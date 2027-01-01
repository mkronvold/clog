package query

import (
	"fmt"
	"sort"

	"github.com/mkronvold/clog/internal/parser"
)

// HistoryEvent is one line in the session history.
type HistoryEvent struct {
	Key       string  `json:"key"`
	SessionID string  `json:"session_id"`
	Day       string  `json:"day"`
	At        string  `json:"at"`
	Kind      string  `json:"kind"`
	Text      string  `json:"text"`
	Hidden    bool    `json:"hidden"`
	Item      string  `json:"item,omitempty"`
	Qty       float64 `json:"qty,omitempty"`
	AUEC      int64   `json:"auec,omitempty"`
	Side      string  `json:"side,omitempty"`
	Raw       string  `json:"raw,omitempty"`
}

// History lists session events, newest session first. Hidden events are omitted unless all is set.
func History(sessions []parser.Session, hidden map[string]bool, all bool) []HistoryEvent {
	var out []HistoryEvent
	for _, s := range sessions {
		out = append(out, sessionHistory(s, hidden, all)...)
	}
	return out
}

func sessionHistory(s parser.Session, hidden map[string]bool, all bool) []HistoryEvent {
	var out []HistoryEvent
	add := func(ev HistoryEvent) {
		ev.SessionID = s.ID
		ev.Day = SessionDay(s)
		ev.Hidden = hidden[ev.Key]
		if ev.Hidden && !all {
			return
		}
		out = append(out, ev)
	}
	for _, sh := range s.Shards {
		add(HistoryEvent{
			Key:  fmt.Sprintf("hist:%s:shard:%s:%s", s.ID, parser.JSONTime(sh.JoinedAt), sh.Shard),
			At:   parser.JSONTime(sh.JoinedAt),
			Kind: "shard",
			Text: parser.ShardDisplay(sh.Shard),
			Raw:  sh.Shard,
		})
	}
	for _, d := range s.Disconnects {
		add(HistoryEvent{
			Key:  fmt.Sprintf("hist:%s:disc:%s:%d", s.ID, parser.JSONTime(d.At), d.Code),
			At:   parser.JSONTime(d.At),
			Kind: "disconnect",
			Text: d.Message,
		})
	}
	for _, m := range s.Missions {
		at := m.AcceptedAt
		if m.Status == "completed" && !m.EndedAt.IsZero() {
			at = m.EndedAt
		}
		add(HistoryEvent{
			Key:  "mission:" + m.ID,
			At:   parser.JSONTime(at),
			Kind: "mission",
			Text: m.Status + " · " + m.Title,
		})
	}
	for i, t := range s.Trades {
		if t.Virtual {
			continue
		}
		add(HistoryEvent{
			Key:  fmt.Sprintf("hist:%s:trade:%d:%s", s.ID, i, parser.JSONTime(t.At)),
			At:   parser.JSONTime(t.At),
			Kind: "trade",
			Text: t.Commodity,
			Item: t.Commodity,
			Qty:  t.SCU,
			AUEC: t.AUEC,
			Side: t.Side,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}
