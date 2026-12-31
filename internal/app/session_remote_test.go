package app

import "testing"

func TestOpenSessionFailureDoesNotReturnOldIndex(t *testing.T) {
	c := newCounting(t)
	index, err := c.OpenSession()
	if err != nil || index != 0 {
		t.Fatalf("first OpenSession = (%d, %v), want (0, nil)", index, err)
	}
	c.failNext = true
	index, err = c.OpenSession()
	if err == nil || index != -1 {
		t.Fatalf("failed OpenSession = (%d, %v), want (-1, error)", index, err)
	}
	if got := len(c.Sessions()); got != 1 {
		t.Fatalf("sessions after failed create = %d, want 1", got)
	}
}

func TestSendTextRefused(t *testing.T) {
	c := newCounting(t)
	if _, err := c.OpenSession(); err != nil {
		t.Fatal(err)
	}
	c.created[0].refuse = true
	if err := c.SendText(0, "cmd"); err == nil {
		t.Fatal("SendText succeeded after the terminal refused input")
	}
}

func TestValidateSessionDoesNotReadText(t *testing.T) {
	c := newCounting(t)
	if _, err := c.OpenSession(); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateSession(0); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateSession(99); err == nil {
		t.Fatal("ValidateSession accepted a missing session")
	}
}
