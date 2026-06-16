package config

import (
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	if cfg.BlockSize != 1024 {
		t.Errorf("BlockSize = %d, want 1024", cfg.BlockSize)
	}
	if cfg.DistributionNodeCount != 4 {
		t.Errorf("DistributionNodeCount = %d, want 4", cfg.DistributionNodeCount)
	}
	if cfg.MinimumNodeCount != 2 {
		t.Errorf("MinimumNodeCount = %d, want 2", cfg.MinimumNodeCount)
	}
	if cfg.BlockExpiration != 5 {
		t.Errorf("BlockExpiration = %d, want 5", cfg.BlockExpiration)
	}
	if cfg.Username != "username" {
		t.Errorf("Username = %s, want username", cfg.Username)
	}
	if cfg.Password != "letmeinthehive" {
		t.Errorf("Password = %s, want letmeinthehive", cfg.Password)
	}
	if cfg.DatabasePath != "hivemind.db" {
		t.Errorf("DatabasePath = %s, want hivemind.db", cfg.DatabasePath)
	}
	if cfg.ListenAddr != ":8080" {
		t.Errorf("ListenAddr = %s, want :8080", cfg.ListenAddr)
	}
	if cfg.NodeHTTPBase != "http://localhost:8080" {
		t.Errorf("NodeHTTPBase = %s, want http://localhost:8080", cfg.NodeHTTPBase)
	}
	if cfg.NodeWSBase != "ws://localhost:8080" {
		t.Errorf("NodeWSBase = %s, want ws://localhost:8080", cfg.NodeWSBase)
	}
}
