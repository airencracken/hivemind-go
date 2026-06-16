package db

import (
	"os"
	"testing"
)

func TestOpenAndMigrate(t *testing.T) {
	path := "/tmp/hivemind_test.db"
	defer os.Remove(path)

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer d.Close()

	var tableExists int
	err = d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='nodes'").Scan(&tableExists)
	if err != nil {
		t.Fatalf("query nodes table: %v", err)
	}
	if tableExists != 1 {
		t.Error("nodes table not created")
	}

	err = d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='hive_files'").Scan(&tableExists)
	if err != nil {
		t.Fatalf("query hive_files table: %v", err)
	}
	if tableExists != 1 {
		t.Error("hive_files table not created")
	}

	err = d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='blocks'").Scan(&tableExists)
	if err != nil {
		t.Fatalf("query blocks table: %v", err)
	}
	if tableExists != 1 {
		t.Error("blocks table not created")
	}

	err = d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='block_nodes'").Scan(&tableExists)
	if err != nil {
		t.Fatalf("query block_nodes table: %v", err)
	}
	if tableExists != 1 {
		t.Error("block_nodes table not created")
	}

	err = d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='node_queues'").Scan(&tableExists)
	if err != nil {
		t.Fatalf("query node_queues table: %v", err)
	}
	if tableExists != 1 {
		t.Error("node_queues table not created")
	}
}

func TestOpen_Reopen(t *testing.T) {
	path := "/tmp/hivemind_reopen_test.db"
	defer os.Remove(path)

	d1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open() error = %v", err)
	}

	_, err = d1.Exec("INSERT INTO nodes (uuid, ip, user_agent) VALUES ('test-uuid', '127.0.0.1', 'test-agent')")
	if err != nil {
		t.Fatalf("insert error = %v", err)
	}
	d1.Close()

	d2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer d2.Close()

	var uuid string
	err = d2.QueryRow("SELECT uuid FROM nodes WHERE uuid = 'test-uuid'").Scan(&uuid)
	if err != nil {
		t.Fatalf("query error = %v", err)
	}
	if uuid != "test-uuid" {
		t.Errorf("uuid = %s, want test-uuid", uuid)
	}
}
