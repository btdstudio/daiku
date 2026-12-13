package viewrules

import (
	"strconv"
	"time"

	"github.com/btdstudio/daiku/internal/core/views"
)

const sep = " · "

// Age is the nudge's age suffix: "" up to 24 hours, " · Nh" up to 48, then
// " · Nd", rounded down. A missing or unparseable since gives "" (frame/nudge.ts:9-18).
func Age(since *string, now time.Time) string {
	if since == nil || *since == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, *since)
	if err != nil {
		return ""
	}
	hours := float64(now.Sub(t)) / float64(time.Hour)
	switch {
	case hours <= 24:
		return ""
	case hours < 48:
		return sep + strconv.Itoa(int(hours)) + "h"
	}
	return sep + strconv.Itoa(int(hours/24)) + "d"
}

// Marks are the ticket row and plan the next items point at: the first build
// item's ticket, as the path of the row with that id (the smallest path), and the
// first plan-loop approve or start item's change (frame/useNudge.ts:52-57).
func Marks(items []views.NextItem, rows []Row) (ticket, plan string) {
	for _, it := range items {
		if it.Kind == "build" {
			found := false
			for _, r := range rows {
				if r.ID == it.Ticket && (!found || r.Ticket < ticket) {
					ticket, found = r.Ticket, true
				}
			}
			break
		}
	}
	for _, it := range items {
		if (it.Kind == "approve" || it.Kind == "start") && it.Loop == "plan" {
			plan = it.Change
			break
		}
	}
	return ticket, plan
}

// NudgeFor is the first item's text in both forms, its stamp and its target
// (frame/nudge.ts:20-51, frame/useNudge.ts:49-82). Values go in unchanged.
func NudgeFor(items []views.NextItem, tickets []views.TicketView, now time.Time) Nudge {
	if len(items) == 0 {
		const none = "Nothing is waiting on you"
		return Nudge{Long: none, Short: none}
	}
	it := items[0]
	pathOf := func(id string) (string, bool) {
		for _, t := range tickets {
			if t.ID == id {
				return t.Path, true
			}
		}
		return "", false
	}
	ticketTarget := func(id string) *Target {
		if p, ok := pathOf(id); ok {
			return &Target{Kind: "ticket", Path: p}
		}
		return nil
	}
	age := Age(it.Since, now)
	n := Nudge{Since: it.Since}
	switch it.Kind {
	case "build":
		status := ""
		for _, t := range tickets {
			if t.ID == it.Ticket {
				status = t.Status
				break
			}
		}
		is := ""
		switch status {
		case "":
		case "draft":
			is = " is a draft"
		default:
			is = " is " + status
		}
		n.Long = "Next: " + it.Ticket + is + ". Start its build when you're ready." + age
		n.Short = "Next: " + it.Ticket
		if status != "" {
			n.Short += sep + status
		}
		n.Short += age
		n.Target = ticketTarget(it.Ticket)
	case "approve":
		n.Long = "Next: " + it.Change + " " + it.Phase + " is waiting for your approval" + age
		n.Short = "Next: " + it.Change + sep + it.Phase + age
		n.Target = loopTarget(it, ticketTarget)
	case "start":
		n.Long = "Next: start " + it.Phase + " for " + it.Change + age
		n.Short = "Next: " + it.Change + sep + "start " + it.Phase + age
		n.Target = loopTarget(it, ticketTarget)
	default:
		n.Long = "Next: something needs you"
		n.Short = n.Long
	}
	return n
}

func loopTarget(it views.NextItem, ticketTarget func(string) *Target) *Target {
	switch it.Loop {
	case "plan":
		return &Target{Kind: "plan", Name: it.Change, Phase: it.Phase}
	case "build":
		return ticketTarget(it.Change)
	}
	return nil
}
