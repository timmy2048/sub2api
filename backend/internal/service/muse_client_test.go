package service

import (
	"net/http"
	"testing"
	"time"
)

// Image generation queues per pool account upstream, so its engine call
// must outlast the default client timeout; other calls keep 300s.
func TestMuseClientImageTimeout(t *testing.T) {
	c := &MuseEngineClient{}
	if got := c.client().Timeout; got != museDefaultTimeout {
		t.Fatalf("default timeout = %v, want %v", got, museDefaultTimeout)
	}
	if got := c.clientWithTimeout(museImageTimeout).Timeout; got != 450*time.Second {
		t.Fatalf("image timeout = %v, want 450s", got)
	}
	if museImageTimeout <= museDefaultTimeout {
		t.Fatalf("image timeout %v must exceed default %v", museImageTimeout, museDefaultTimeout)
	}
	// The studio worker context must leave room after the engine call to
	// publish the result, and the stale sweeper must stay well above it.
	if studioImageTimeout <= museImageTimeout {
		t.Fatalf("studio worker timeout %v must exceed image timeout %v", studioImageTimeout, museImageTimeout)
	}
	if studioImageStaleAfter <= studioImageTimeout {
		t.Fatalf("stale window %v must exceed worker timeout %v", studioImageStaleAfter, studioImageTimeout)
	}
}

// A configured client keeps its transport; only the timeout is raised, and
// a longer configured timeout is never shortened.
func TestMuseClientWithTimeoutClones(t *testing.T) {
	transport := &http.Transport{}
	c := &MuseEngineClient{HTTPClient: &http.Client{Transport: transport, Timeout: time.Minute}}
	got := c.clientWithTimeout(museImageTimeout)
	if got.Timeout != museImageTimeout || got.Transport != transport {
		t.Fatalf("cloned client = %+v, want timeout %v with original transport", got, museImageTimeout)
	}
	if c.HTTPClient.Timeout != time.Minute {
		t.Fatalf("configured client mutated: timeout = %v", c.HTTPClient.Timeout)
	}
	long := &MuseEngineClient{HTTPClient: &http.Client{Timeout: time.Hour}}
	if got := long.clientWithTimeout(museImageTimeout); got.Timeout != time.Hour {
		t.Fatalf("longer timeout shortened to %v", got.Timeout)
	}
}
