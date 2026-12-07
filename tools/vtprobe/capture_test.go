package vtprobe

import (
	"errors"
	"testing"
	"time"
)

func TestCaptureWaitsForMarkerAndPreservesOrder(t *testing.T) {
	c := newCapture(1024)
	go func() {
		_, _ = c.Write([]byte("reply"))
		_, _ = c.Write([]byte("|marker|tail"))
	}()
	got, err := c.Take([]byte("|marker|"), time.Second)
	if err != nil || string(got) != "reply" {
		t.Fatalf("Take = %q, %v", got, err)
	}
}

func TestCaptureTimeoutAndOverflowAreDistinct(t *testing.T) {
	c := newCapture(4)
	if _, err := c.Take([]byte("absent"), 20*time.Millisecond); !errors.Is(err, errCaptureTimeout) {
		t.Fatalf("timeout = %v", err)
	}
	_, _ = c.Write([]byte("abcdef"))
	if _, err := c.Take([]byte("f"), time.Second); !errors.Is(err, errCaptureOverflow) {
		t.Fatalf("overflow = %v", err)
	}
}

func TestCaptureTakeNHandlesFragmentedFixedWidthRecords(t *testing.T) {
	c := newCapture(1024)
	if got, err := c.TakeN(0, time.Second); err != nil || len(got) != 0 {
		t.Fatalf("empty record = %q, %v", got, err)
	}
	if _, err := c.TakeN(-1, time.Second); err == nil {
		t.Fatal("negative-length record was accepted")
	}
	go func() {
		_, _ = c.Write([]byte("R 0010"))
		_, _ = c.Write([]byte("1b5b3f36313b323263tail"))
	}()
	got, err := c.TakeN(5, time.Second)
	if err != nil || string(got) != "R 001" {
		t.Fatalf("header = %q, %v", got, err)
	}
	got, err = c.TakeN(19, time.Second)
	if err != nil || string(got) != "01b5b3f36313b323263" {
		t.Fatalf("body = %q, %v", got, err)
	}
	got, err = c.TakeN(4, time.Second)
	if err != nil || string(got) != "tail" {
		t.Fatalf("remainder = %q, %v", got, err)
	}
}

func TestCaptureCloseUnblocksTake(t *testing.T) {
	c := newCapture(1024)
	done := make(chan error, 1)
	go func() {
		_, err := c.Take([]byte("never"), time.Second)
		done <- err
	}()
	_ = c.Close()
	select {
	case err := <-done:
		if !errors.Is(err, errCaptureClosed) {
			t.Fatalf("close error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Take remained blocked after Close")
	}
}
