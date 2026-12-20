// SPDX-License-Identifier: Apache-2.0
package allocate

import (
	"fmt"
	"strings"
	"time"
)

const (
	Kev         = "kev"
	OpenJev     = "openjev"
	Jev         = "jev"
	DefaultPort = 19931
)

// LocalProvider only connects to loopback. It never receives a cloud key.
func LocalProvider(name, model string, port int) (*Client, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("local port must be between 1 and 65535")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/v1/systemone", port)
	switch name {
	case Kev:
		if model == "" {
			model = "Kev-9B-Q4_K_M"
		}
		return newClient(endpoint, "", model), nil
	case OpenJev:
		if model != "" {
			return nil, fmt.Errorf("openjev uses the model loaded by the workbench")
		}
		c := newClient(endpoint, "", "")
		c.textState = true
		c.http.Timeout = 120 * time.Second
		return c, nil
	default:
		return nil, fmt.Errorf("unknown local provider %q (expected kev or openjev)", name)
	}
}

// HostedJev is for synthetic simulator workloads only.
func HostedJev(model, key string) (*Client, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("jev requires TYPESAFE_API_KEY")
	}
	if model == "" {
		model = "jev-latest"
	}
	return newClient("https://api.typesafe.ai/v1/systemone", key, model), nil
}
