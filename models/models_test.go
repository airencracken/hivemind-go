package models

import (
	"os"
	"testing"

	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/db"
)

func setupTestDB(t *testing.T) *db.DB {
	t.Helper()
	path := "/tmp/hivemind_model_test.db"
	os.Remove(path)
	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		d.Close()
		os.Remove(path)
	})
	return d
}

func TestNodeManager_FindOrCreate_New(t *testing.T) {
	database := setupTestDB(t)
	nm := NewNodeManager(database)

	node, err := nm.FindOrCreate("", "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("FindOrCreate() error = %v", err)
	}
	if node.UUID == "" {
		t.Error("node UUID is empty")
	}
	if node.IP != "127.0.0.1" {
		t.Errorf("IP = %s, want 127.0.0.1", node.IP)
	}

	node2, err := nm.FindByUUID(node.UUID)
	if err != nil {
		t.Fatalf("FindByUUID() error = %v", err)
	}
	if node2.UUID != node.UUID {
		t.Errorf("UUID mismatch: %s vs %s", node2.UUID, node.UUID)
	}
}

func TestNodeManager_FindOrCreate_Existing(t *testing.T) {
	database := setupTestDB(t)
	nm := NewNodeManager(database)

	node1, _ := nm.FindOrCreate("", "192.168.1.1", "agent1")
	node2, err := nm.FindOrCreate(node1.UUID, "10.0.0.1", "agent2")
	if err != nil {
		t.Fatalf("FindOrCreate() error = %v", err)
	}
	if node2.UUID != node1.UUID {
		t.Errorf("UUID mismatch: %s vs %s", node2.UUID, node1.UUID)
	}
	if node2.IP != "10.0.0.1" {
		t.Errorf("IP = %s, want 10.0.0.1", node2.IP)
	}
}

func TestNodeManager_Touch(t *testing.T) {
	database := setupTestDB(t)
	nm := NewNodeManager(database)

	node, _ := nm.FindOrCreate("", "127.0.0.1", "agent")
	oldUpdated := node.UpdatedAt

	err := nm.Touch(node.UUID)
	if err != nil {
		t.Fatalf("Touch() error = %v", err)
	}

	updated, _ := nm.FindByUUID(node.UUID)
	if !updated.UpdatedAt.After(oldUpdated) {
		t.Error("updated_at not changed after Touch()")
	}
}

func TestNodeManager_ActiveNodes(t *testing.T) {
	database := setupTestDB(t)
	nm := NewNodeManager(database)

	nm.FindOrCreate("", "1.1.1.1", "agent")
	nm.FindOrCreate("", "2.2.2.2", "agent")

	nodes, err := nm.ActiveNodes()
	if err != nil {
		t.Fatalf("ActiveNodes() error = %v", err)
	}
	if len(nodes) != 2 {
		t.Errorf("ActiveNodes count = %d, want 2", len(nodes))
	}
}

func TestBlockManager_StoreAndGetBlock(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)

	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)

	nm.FindOrCreate("", "127.0.0.1", "agent")

	err := bm.Store("fileblock.test.001", "test block data")
	if err != nil {
		t.Fatalf("Store() error = %v", err)
	}

	data := bm.GetBlockData("fileblock.test.001")
	if data != "test block data" {
		t.Errorf("GetBlockData() = %q, want %q", data, "test block data")
	}

	md5 := bm.GetBlockMD5("fileblock.test.001")
	if md5 == "" {
		t.Error("GetBlockMD5() returned empty string")
	}
}

func TestBlockManager_ValidateAndTouchBlockNode(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)

	node, _ := nm.FindOrCreate("", "127.0.0.1", "agent")

	bm.Store("fileblock.test.002", "block data")

	if !bm.ValidateBlockNode("fileblock.test.002", node.UUID) {
		t.Error("ValidateBlockNode() should return true for stored block")
	}

	if bm.ValidateBlockNode("fileblock.test.002", "nonexistent-uuid") {
		t.Error("ValidateBlockNode() should return false for nonexistent node")
	}

	err := bm.TouchBlockNode("fileblock.test.002", node.UUID)
	if err != nil {
		t.Errorf("TouchBlockNode() error = %v", err)
	}
}

func TestBlockManager_Delete(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)

	nm.FindOrCreate("", "127.0.0.1", "agent")
	bm.Store("fileblock.test.003", "block data")

	err := bm.Delete("fileblock.test.003")
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	data := bm.GetBlockData("fileblock.test.003")
	if data != "" {
		t.Errorf("GetBlockData() after delete = %q, want empty", data)
	}
}

func TestFileManager_CreateAndFind(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)
	fm := NewFileManager(database, cfg, bm)

	nm.FindOrCreate("", "127.0.0.1", "agent")

	f, err := fm.Create("testfile.txt")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if f.Name != "testfile.txt" {
		t.Errorf("Name = %s, want testfile.txt", f.Name)
	}
	if f.UUID == "" {
		t.Error("UUID is empty")
	}

	found, err := fm.Find(f.ID)
	if err != nil {
		t.Fatalf("Find() error = %v", err)
	}
	if found.Name != f.Name {
		t.Errorf("Name mismatch: %s vs %s", found.Name, f.Name)
	}
}

func TestFileManager_StoreAndAssembleFile(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)
	fm := NewFileManager(database, cfg, bm)

	nm.FindOrCreate("", "127.0.0.1", "agent")

	f, _ := fm.Create("test.pdf")
	data := []byte("test file content for encryption and block storage")
	err := fm.StoreFile(f.ID, "test.pdf", "application/pdf", data, "mypassword")
	if err != nil {
		t.Fatalf("StoreFile() error = %v", err)
	}

	keys, err := fm.GetBlockKeys(f.ID)
	if err != nil {
		t.Fatalf("GetBlockKeys() error = %v", err)
	}
	if len(keys) == 0 {
		t.Error("no block keys after StoreFile()")
	}

	assembled, err := fm.AssembleFile(f.ID, "mypassword")
	if err != nil {
		t.Fatalf("AssembleFile() error = %v", err)
	}
	if assembled.Filename != "test.pdf" {
		t.Errorf("Filename = %s, want test.pdf", assembled.Filename)
	}
	if assembled.ContentType != "application/pdf" {
		t.Errorf("ContentType = %s, want application/pdf", assembled.ContentType)
	}
}

func TestFileManager_AssembleFile_WrongPassword(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)
	fm := NewFileManager(database, cfg, bm)

	nm.FindOrCreate("", "127.0.0.1", "agent")

	f, _ := fm.Create("secret.txt")
	fm.StoreFile(f.ID, "secret.txt", "text/plain", []byte("secret"), "correct")

	_, err := fm.AssembleFile(f.ID, "wrong")
	if err == nil {
		t.Fatal("Expected error with wrong password, got nil")
	}
}

func TestFileManager_Delete(t *testing.T) {
	database := setupTestDB(t)
	cfg := config.Default()
	nm := NewNodeManager(database)
	hub := &mockWSHub{}
	bm := NewBlockManager(database, cfg, hub)
	fm := NewFileManager(database, cfg, bm)

	nm.FindOrCreate("", "127.0.0.1", "agent")

	f, _ := fm.Create("to_delete.txt")
	fm.StoreFile(f.ID, "to_delete.txt", "text/plain", []byte("data"), "pw")

	err := fm.Delete(f.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	_, err = fm.Find(f.ID)
	if err == nil {
		t.Error("Find() should fail after Delete()")
	}
}

type mockWSHub struct{}

func (m *mockWSHub) StoreBlock(nodeUUID, blockID, blockData string) {}
func (m *mockWSHub) SendBlock(nodeUUID, blockID string)             {}
