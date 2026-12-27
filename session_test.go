package main

import "testing"

func TestRevokedSessionStopsAssetDelivery(t *testing.T) {
	service := NewCreatorService()
	service.RecordRefresh("s-1")
	if _, err := service.Deliver("s-1", "subscriber-1", "asset-1"); err != nil {
		t.Fatalf("active session rejected: %v", err)
	}
	service.Revoke("s-1")
	if _, err := service.Deliver("s-1", "subscriber-1", "asset-1"); err == nil {
		t.Fatal("revoked session delivered an asset")
	}
}
