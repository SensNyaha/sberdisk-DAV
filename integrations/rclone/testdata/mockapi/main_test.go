package main

import (
	"net/http/httptest"
	"testing"
)

func TestByteRange(t *testing.T) {
	tests := []struct {
		name      string
		header    string
		size      int
		wantStart int
		wantEnd   int
		wantOK    bool
	}{
		{name: "closed", header: "bytes=2-5", size: 10, wantStart: 2, wantEnd: 5, wantOK: true},
		{name: "open ended", header: "bytes=7-", size: 10, wantStart: 7, wantEnd: 9, wantOK: true},
		{name: "suffix", header: "bytes=-3", size: 10, wantStart: 7, wantEnd: 9, wantOK: true},
		{name: "suffix larger than object", header: "bytes=-30", size: 10, wantStart: 0, wantEnd: 9, wantOK: true},
		{name: "end clamped", header: "bytes=8-20", size: 10, wantStart: 8, wantEnd: 9, wantOK: true},
		{name: "start out of range", header: "bytes=10-", size: 10},
		{name: "reversed", header: "bytes=5-2", size: 10},
		{name: "multiple ranges", header: "bytes=0-1,4-5", size: 10},
		{name: "empty object suffix", header: "bytes=-1", size: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, ok := byteRange(tt.header, tt.size)
			if start != tt.wantStart || end != tt.wantEnd || ok != tt.wantOK {
				t.Fatalf("byteRange(%q, %d) = (%d, %d, %t), want (%d, %d, %t)", tt.header, tt.size, start, end, ok, tt.wantStart, tt.wantEnd, tt.wantOK)
			}
		})
	}
}

func TestSendRangeResponses(t *testing.T) {
	tests := []struct {
		name       string
		rangeValue string
		wantStatus int
		wantBody   string
		wantRange  string
	}{
		{name: "closed", rangeValue: "bytes=1-3", wantStatus: 206, wantBody: "ell", wantRange: "bytes 1-3/11"},
		{name: "open ended", rangeValue: "bytes=8-", wantStatus: 206, wantBody: "rld", wantRange: "bytes 8-10/11"},
		{name: "suffix", rangeValue: "bytes=-3", wantStatus: 206, wantBody: "rld", wantRange: "bytes 8-10/11"},
		{name: "unsatisfiable", rangeValue: "bytes=11-", wantStatus: 416, wantRange: "bytes */11"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/download/file/101", nil)
			req.Header.Set("Range", tt.rangeValue)
			res := httptest.NewRecorder()
			send(res, req, "hello world")
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantStatus)
			}
			if got := res.Body.String(); got != tt.wantBody {
				t.Fatalf("body = %q, want %q", got, tt.wantBody)
			}
			if got := res.Header().Get("Content-Range"); got != tt.wantRange {
				t.Fatalf("Content-Range = %q, want %q", got, tt.wantRange)
			}
			if got := res.Header().Get("Accept-Ranges"); got != "bytes" {
				t.Fatalf("Accept-Ranges = %q, want bytes", got)
			}
		})
	}
}
