package models

import (
	"bytes"
	"strings"
	"testing"
)

func TestSubscriptionStatus(t *testing.T) {
	const init = `{"id":1,"result":{}}` + "\n"
	const signed = `{"id":2,"result":{"account":{"type":"chatgpt","planType":"plus"}}}` + "\n"
	for _, tc := range []struct{ name, response, want string }{
		{"unavailable", `{"id":2,"error":{"code":-1,"message":"private"}}`, accountUnavailable.Error()},
		{"invalid", `{"id":2,"result":{}}`, accountUnavailable.Error()},
		{"interrupted", "", accountUnavailable.Error()},
		{"unrecognized account", `{"id":2,"result":{"account":{"type":"other"}}}`, accountUnavailable.Error()},
		{"no auth required", `{"id":2,"result":{"account":null,"requiresOpenaiAuth":false}}`, accountUnavailable.Error()},
		{"signed in but unavailable", `{"id":2,"result":{"account":null,"requiresOpenaiAuth":true}}`, accountUnavailable.Error()},
		{"signed out", `{"id":2,"result":{"account":null,"requiresOpenaiAuth":true}}`, "Sign in to ChatGPT"},
		{"different mode", `{"id":2,"result":{"account":{"type":"apiKey"}}}`, "using an API key"},
		{"catalog offline", signed + `{"id":3,"error":{"code":503}}`, modelsUnavailable.Error()},
		{"empty catalog", signed + `{"id":3,"result":{"data":[]}}`, modelsUnavailable.Error()},
		{"hidden only", signed + `{"id":3,"result":{"data":[{"id":"secret","hidden":true}]}}`, modelsUnavailable.Error()},
		{"quota unavailable", signed + `{"id":3,"result":{"data":[{"id":"visible"}]}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests bytes.Buffer
			got, err := readSubscription(strings.NewReader(init+tc.response), &requests, func() bool {
				if tc.name != "signed out" && tc.name != "signed in but unavailable" {
					t.Fatal("unnecessary local login check")
				}
				return tc.name == "signed out"
			})
			if !strings.Contains(requests.String(), `"refreshToken":false`) {
				t.Fatal("unexpected account request")
			}
			if tc.want == "" {
				if err != nil || got.Plan != "plus" || len(got.Models) != 1 || got.Models[0].ID != "visible" {
					t.Fatal(got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatal(err)
			}
			if strings.Contains(err.Error(), "Sign in") != (tc.name == "signed out") {
				t.Fatal("incorrect sign-in prompt", err)
			}
		})
	}
}
