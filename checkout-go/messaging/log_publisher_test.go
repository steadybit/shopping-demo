/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package messaging

import "testing"

func TestLogPublisherAcceptsEveryOrder(t *testing.T) {
	var p Publisher = LogPublisher{}
	if err := p.Send("order_created", "application/json", []byte(`{}`), "cart-1"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
