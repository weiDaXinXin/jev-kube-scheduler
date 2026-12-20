// SPDX-License-Identifier: Apache-2.0
package allocate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"volcano.sh/volcano/pkg/scheduler/api"
)

const Reject = "unschedulable"
const instructions = "Choose a node meeting all pod requests for CPU, memory and GPU. Minimize unused GPU count after placement among feasible nodes. Choose unschedulable only if no node fits."

type Resources struct {
	CPU    float64 `json:"cpuCores"`
	Memory float64 `json:"memoryGiB"`
	GPU    float64 `json:"gpuCount"`
}

func Snapshot(r *api.Resource) Resources {
	return Resources{r.MilliCPU / 1000, r.Memory / (1 << 30), r.Get("nvidia.com/gpu") / 1000}
}

type State struct {
	Pod     string               `json:"-"` // Local correlation only.
	Request Resources            `json:"podRequests"`
	Nodes   map[string]Resources `json:"availableByNode"`
}
type Client struct {
	endpoint, key, model string
	http                 *http.Client
	textState            bool
}

func newClient(endpoint, key, model string) *Client {
	return &Client{
		endpoint: endpoint, key: key, model: model,
		http: &http.Client{
			Timeout:       5 * time.Second,
			Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Cluster-backed sessions can only reach a local System One service.
func LocalClient() *Client {
	client, err := LocalProvider(Kev, "", DefaultPort)
	if err != nil {
		panic(err)
	}
	return client
}

func (c *Client) Choose(state State) (string, error) {
	criteria := map[string]string{Reject: "No feasible node"}
	for name := range state.Nodes {
		if name == Reject {
			return "", fmt.Errorf("reserved node name %q", name)
		}
		criteria[name] = "Place on " + name
	}
	var input any = state
	if c.textState {
		// Open Jev Workbench accepts a string. Keep the same JSON fields and units.
		raw, err := json.Marshal(state)
		if err != nil {
			return "", err
		}
		input = string(raw)
	}
	payload := map[string]any{"state": input, "questions": map[string]any{
		"schedule": map[string]any{"type": "choice", "instructions": instructions, "criteria": criteria},
	}}
	if c.model != "" {
		payload["model"] = c.model
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Choice API HTTP %d", resp.StatusCode)
	}
	var result struct {
		Answers map[string]struct{ Type, Choice string }
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(data, &result); err != nil {
		return "", err
	}
	ans := result.Answers["schedule"]
	if _, ok := criteria[ans.Choice]; !ok || ans.Type != "choice" {
		return "", fmt.Errorf("invalid node choice")
	}
	return ans.Choice, nil
}
