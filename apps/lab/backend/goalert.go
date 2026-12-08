package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// goalertQuery is the document of the tablet's GoAlert API key. GoAlert
// binds a GraphQL API key to one document, so the user pastes this text
// when creating the key, and the tablet then sends only an operation name
// and variables: the server fills in the query from the key.
const goalertQuery = `query LabAlerts($status: [AlertStatus!], $first: Int, $start: ISOTimestamp!, $end: ISOTimestamp!) {
  alerts(input: {filterByStatus: $status, first: $first, sort: dateIDReverse}) {
    nodes { alertID status summary details createdAt service { id name } state { lastEscalation stepNumber repeatCount } }
  }
  schedules(input: {first: 50}) {
    nodes { id name timeZone shifts(start: $start, end: $end) { userID user { name } start end truncated } }
  }
}

query LabAlert($id: Int!) {
  alert(id: $id) {
    alertID status summary details createdAt service { id name }
    state { lastEscalation stepNumber repeatCount }
    meta { key value }
    recentEvents(input: {limit: 30}) { nodes { timestamp message } }
  }
}

mutation LabUpdate($ids: [Int!]!, $status: AlertStatus!) {
  updateAlerts(input: {alertIDs: $ids, newStatus: $status}) { alertID status }
}
`

type gaService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type gaState struct {
	LastEscalation string `json:"lastEscalation"`
	StepNumber     int    `json:"stepNumber"`
	RepeatCount    int    `json:"repeatCount"`
}

type gaAlert struct {
	AlertID   int        `json:"alertID"`
	Status    string     `json:"status"`
	Summary   string     `json:"summary"`
	Details   string     `json:"details"`
	CreatedAt string     `json:"createdAt"`
	Service   *gaService `json:"service"`
	State     *gaState   `json:"state"`
	Meta      []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"meta"`
	RecentEvents *struct {
		Nodes []struct {
			Timestamp string `json:"timestamp"`
			Message   string `json:"message"`
		} `json:"nodes"`
	} `json:"recentEvents"`
}

type gaShift struct {
	UserID string `json:"userID"`
	User   *struct {
		Name string `json:"name"`
	} `json:"user"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Truncated bool   `json:"truncated"`
}

func (s gaShift) name() string {
	if s.User != nil && s.User.Name != "" {
		return s.User.Name
	}
	return s.UserID
}

type gaSchedule struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	TimeZone string    `json:"timeZone"`
	Shifts   []gaShift `json:"shifts"`
}

type gaOverview struct {
	Alerts    []gaAlert
	Schedules []gaSchedule
}

type goalertClient struct {
	http *http.Client
	base string
	key  string
}

var errNotPaired = errors.New("not paired")

func (c goalertClient) call(ctx context.Context, op string, vars map[string]any, out any) error {
	if c.key == "" {
		return errNotPaired
	}
	body, _ := json.Marshal(map[string]any{"operationName": op, "variables": vars})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("GoAlert unreachable: %s", shortError(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string         `json:"message"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &env) != nil {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return errors.New("GoAlert refused the tablet's API key")
		}
		return fmt.Errorf("GoAlert answered %s", resp.Status)
	}
	if len(env.Errors) > 0 {
		msg := env.Errors[0].Message
		if code, _ := env.Errors[0].Extensions["code"].(string); code == "invalid_query" {
			msg = "the API key holds another query; create it again with the text from the pairing page"
		}
		if strings.Contains(strings.ToLower(msg), "unauthorized") || strings.Contains(strings.ToLower(msg), "expired") {
			msg = "GoAlert refused the tablet's API key (" + msg + ")"
		}
		return errors.New(msg)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GoAlert answered %s", resp.Status)
	}
	if out != nil {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// overview returns alerts in the given states and every schedule with its
// shifts over the next week.
func (c goalertClient) overview(ctx context.Context, statuses []string, first int, now time.Time) (gaOverview, error) {
	var data struct {
		Alerts    struct{ Nodes []gaAlert }    `json:"alerts"`
		Schedules struct{ Nodes []gaSchedule } `json:"schedules"`
	}
	err := c.call(ctx, "LabAlerts", map[string]any{
		"status": statuses,
		"first":  first,
		"start":  now.UTC().Format(time.RFC3339),
		"end":    now.Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339),
	}, &data)
	return gaOverview{Alerts: data.Alerts.Nodes, Schedules: data.Schedules.Nodes}, err
}

func (c goalertClient) alert(ctx context.Context, id int) (gaAlert, error) {
	var data struct {
		Alert *gaAlert `json:"alert"`
	}
	if err := c.call(ctx, "LabAlert", map[string]any{"id": id}, &data); err != nil {
		return gaAlert{}, err
	}
	if data.Alert == nil {
		return gaAlert{}, fmt.Errorf("alert #%d not found", id)
	}
	return *data.Alert, nil
}

// update acknowledges or closes alerts.
func (c goalertClient) update(ctx context.Context, ids []int, status string) (int, error) {
	if status != "StatusAcknowledged" && status != "StatusClosed" {
		return 0, fmt.Errorf("unknown alert status %q", status)
	}
	var data struct {
		UpdateAlerts []gaAlert `json:"updateAlerts"`
	}
	err := c.call(ctx, "LabUpdate", map[string]any{"ids": ids, "status": status}, &data)
	return len(data.UpdateAlerts), err
}

// verify checks a key by running its read query once.
func (c goalertClient) verify(ctx context.Context) (int, error) {
	o, err := c.overview(ctx, []string{"StatusUnacknowledged", "StatusAcknowledged"}, 1, time.Now())
	return len(o.Schedules), err
}
