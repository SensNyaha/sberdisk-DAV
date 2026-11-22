//go:build linux

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLargeStockReviewHelperChild(t *testing.T) {
	switch os.Getenv("SBERDISK_LARGE_STOCK_REVIEW_CHILD") {
	case "pass":
		os.Stdout.WriteString("REVIEW_PASS_STDOUT\n")
		os.Stderr.WriteString("REVIEW_PASS_STDERR\n")
	case "fail":
		os.Stdout.WriteString("REVIEW_FAIL_EVIDENCE\n")
		t.Fatal("deliberate failure in review subprocess")
	case "cancel":
		os.Stdout.WriteString("REVIEW_CANCEL_EVIDENCE\n")
		time.Sleep(5 * time.Second)
	default:
		t.Skip("not a review subprocess")
	}
}

func TestLargeStockReviewDurableLogSuccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.log")
	cmdCtx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	cmd := []string{"-test.run=^TestLargeStockReviewHelperChild$", "-test.v"}
	t.Setenv("SBERDISK_LARGE_STOCK_REVIEW_CHILD", "pass")
	got, err := runLargeStockReviewWithLog(cmdCtx, os.Args[0], cmd, path, nil)
	if err != nil || !strings.Contains(string(got), "REVIEW_PASS_STDOUT") || !strings.Contains(string(got), "REVIEW_PASS_STDERR") {
		t.Fatalf("completed review log missing: %v, %q", err, got)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil || string(onDisk) != string(got) {
		t.Fatalf("review log not durable: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("review log not private: %v, %v", fi, err)
	}
	if _, err := runLargeStockReviewWithLog(cmdCtx, os.Args[0], cmd, path, nil); !errors.Is(err, os.ErrExist) {
		t.Fatalf("review log was silently overwritten: %v", err)
	}
}

func TestLargeStockReviewRetainsFailedProcessLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.log")
	t.Setenv("SBERDISK_LARGE_STOCK_REVIEW_CHILD", "fail")
	log, err := runLargeStockReviewWithLog(t.Context(), os.Args[0], []string{"-test.run=^TestLargeStockReviewHelperChild$"}, path, nil)
	if err == nil || !strings.Contains(string(log), "REVIEW_FAIL_EVIDENCE") {
		t.Fatalf("failed review did not preserve evidence: %q, %v", log, err)
	}
	if persisted, readErr := os.ReadFile(path); readErr != nil || string(log) != string(persisted) {
		t.Fatalf("failed review evidence vanished: %v", readErr)
	}
}

func TestLargeStockReviewCancelledProcessRetainsLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.log")
	t.Setenv("SBERDISK_LARGE_STOCK_REVIEW_CHILD", "cancel")
	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()
	log, err := runLargeStockReviewWithLog(ctx, os.Args[0], []string{"-test.run=^TestLargeStockReviewHelperChild$"}, path, nil)
	if err == nil || !strings.Contains(string(log), "REVIEW_CANCEL_EVIDENCE") {
		t.Fatalf("cancelled review did not persist progress: %q, %v", log, err)
	}
}
