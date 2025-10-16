// ABOUTME: Tests for NTS API client wrapper
// ABOUTME: Uses mocked HTTP responses to test error handling and data fetching
package nts

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockHTTPClient struct {
	response *http.Response
	err      error
}

func (m *mockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return m.response, m.err
}

func TestFetchLive(t *testing.T) {
	mockResp := `{"results":[{"channel_name":"1","now":{"broadcast_title":"Test Show"}}]}`
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(mockResp)),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	data, err := client.FetchLive()
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}

func TestFetchMixtapes(t *testing.T) {
	mockResp := `{"results":[{"mixtape_alias":"poolside","title":"Poolside"}]}`
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(mockResp)),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	data, err := client.FetchMixtapes()
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}

func TestFetchLiveNon200Status(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 500,
				Body:       io.NopCloser(strings.NewReader("")),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchLive()
	if err == nil {
		t.Error("Expected error for non-200 status")
	}
}

func TestFetchLiveNetworkError(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			err: fmt.Errorf("network error"),
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchLive()
	if err == nil {
		t.Error("Expected error for network failure")
	}
}

func TestFetchMixtapesNon200Status(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 404,
				Body:       io.NopCloser(strings.NewReader("")),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchMixtapes()
	if err == nil {
		t.Error("Expected error for non-200 status")
	}
}

func TestFetchMixtapesNetworkError(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			err: fmt.Errorf("connection timeout"),
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchMixtapes()
	if err == nil {
		t.Error("Expected error for network failure")
	}
}

func TestFetchTracklist(t *testing.T) {
	mockResp := `[{"artist":"Hanan Townshend","title":"Water Theme No. 1","offset":143,"duration":212}]`
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(mockResp)),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	url := "https://www.nts.live/api/v2/shows/test/episodes/test/tracklist"
	data, err := client.FetchTracklist(url)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}

func TestFetchTracklistError(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			err: fmt.Errorf("network error"),
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	url := "https://www.nts.live/api/v2/shows/test/episodes/test/tracklist"
	_, err := client.FetchTracklist(url)
	if err == nil {
		t.Error("Expected error for network failure")
	}
}
