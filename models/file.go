package models

import (
	"crypto/md5"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/marcus/hivemind-go/config"
	cryptopkg "github.com/marcus/hivemind-go/crypto"
	"github.com/marcus/hivemind-go/db"
)

type HiveFile struct {
	ID        int64
	UUID      string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type FileData struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Data        string `json:"data"`
}

type FileManager struct {
	DB     *db.DB
	Cfg    *config.Config
	BM     *BlockManager
}

type FileNotFoundError struct {
	Percentage int
}

func (e *FileNotFoundError) Error() string {
	return fmt.Sprintf("file not ready: %d%%", e.Percentage)
}

func NewFileManager(database *db.DB, cfg *config.Config, bm *BlockManager) *FileManager {
	return &FileManager{
		DB:  database,
		Cfg: cfg,
		BM:  bm,
	}
}

func (fm *FileManager) Create(name string) (*HiveFile, error) {
	f := &HiveFile{
		UUID: uuid.New().String(),
		Name: name,
	}
	result, err := fm.DB.Exec(
		"INSERT INTO hive_files (uuid, name) VALUES (?, ?)",
		f.UUID, f.Name,
	)
	if err != nil {
		return nil, fmt.Errorf("insert file: %w", err)
	}
	id, _ := result.LastInsertId()
	f.ID = id
	return f, nil
}

func (fm *FileManager) Find(id int64) (*HiveFile, error) {
	f := &HiveFile{}
	err := fm.DB.QueryRow(
		"SELECT id, uuid, name, created_at, updated_at FROM hive_files WHERE id = ?",
		id,
	).Scan(&f.ID, &f.UUID, &f.Name, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (fm *FileManager) All() ([]HiveFile, error) {
	rows, err := fm.DB.Query("SELECT id, uuid, name, created_at, updated_at FROM hive_files ORDER BY created_at DESC")
	if err != nil {
		return nil, fmt.Errorf("query all files: %w", err)
	}
	defer rows.Close()

	var files []HiveFile
	for rows.Next() {
		var f HiveFile
		if err := rows.Scan(&f.ID, &f.UUID, &f.Name, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan file: %w", err)
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func (fm *FileManager) StoreFile(fileID int64, filename, contentType string, data []byte, password string) error {
	fileData := FileData{
		Filename:    filename,
		ContentType: contentType,
		Data:        base64.StdEncoding.EncodeToString(data),
	}

	jsonData, err := json.Marshal(fileData)
	if err != nil {
		return fmt.Errorf("marshal file data: %w", err)
	}

	encrypted, err := cryptopkg.Encrypt(string(jsonData), password)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	blockSize := fm.Cfg.BlockSize
	chars := []rune(encrypted)

	for i := 0; i < len(chars); i += blockSize {
		end := i + blockSize
		if end > len(chars) {
			end = len(chars)
		}

		blockKey := "fileblock." + uuid.New().String()
		blockData := string(chars[i:end])

		if err := fm.BM.StoreForFile(blockKey, blockData, fileID); err != nil {
			return fmt.Errorf("store block %s: %w", blockKey, err)
		}
	}

	return nil
}

func (fm *FileManager) RetrieveFile(fileID int64) error {
	blockKeys, err := fm.getBlockKeys(fileID)
	if err != nil {
		return err
	}

	for _, blockKey := range blockKeys {
		if err := fm.BM.Request(blockKey); err != nil {
			return fmt.Errorf("request block %s: %w", blockKey, err)
		}
	}
	return nil
}

func (fm *FileManager) AssembleFile(fileID int64, password string) (*FileData, error) {
	blockKeys, err := fm.getBlockKeys(fileID)
	if err != nil {
		return nil, err
	}

	var blockDataParts []string
	nilCount := 0

	for _, blockKey := range blockKeys {
		bd := fm.BM.GetBlockData(blockKey)
		if bd == "" {
			nilCount++
			blockDataParts = append(blockDataParts, "")
		} else {
			blockDataParts = append(blockDataParts, bd)
		}
	}

	if nilCount > 0 {
		percentage := (len(blockKeys) - nilCount) * 100 / len(blockKeys)
		return nil, &FileNotFoundError{Percentage: percentage}
	}

	encrypted := ""
	for _, part := range blockDataParts {
		encrypted += part
	}

	decrypted, err := cryptopkg.Decrypt(encrypted, password)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	var fileData FileData
	if err := json.Unmarshal([]byte(decrypted), &fileData); err != nil {
		return nil, fmt.Errorf("unmarshal file data: %w", err)
	}

	return &fileData, nil
}

func (fm *FileManager) getBlockKeys(fileID int64) ([]string, error) {
	rows, err := fm.DB.Query(
		"SELECT block_key FROM blocks WHERE file_id = ? ORDER BY id ASC",
		fileID,
	)
	if err != nil {
		return nil, fmt.Errorf("query block keys: %w", err)
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("scan block key: %w", err)
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (fm *FileManager) Replicate(fileID int64) error {
	blockKeys, err := fm.getBlockKeys(fileID)
	if err != nil {
		return err
	}

	for _, blockKey := range blockKeys {
		if err := fm.BM.Replicate(blockKey); err != nil {
			return fmt.Errorf("replicate block %s: %w", blockKey, err)
		}
	}
	return nil
}

func (fm *FileManager) ReplicateAll() {
	for {
		files, err := fm.All()
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}

		for _, f := range files {
			fm.Replicate(f.ID)
		}

		time.Sleep(10 * time.Second)
	}
}

func (fm *FileManager) Delete(fileID int64) error {
	blockKeys, err := fm.getBlockKeys(fileID)
	if err != nil {
		return err
	}

	for _, blockKey := range blockKeys {
		fm.BM.Delete(blockKey)
	}

	_, err = fm.DB.Exec("DELETE FROM hive_files WHERE id = ?", fileID)
	return err
}

func (fm *FileManager) GetBlockKeys(fileID int64) ([]string, error) {
	return fm.getBlockKeys(fileID)
}

func (bm *BlockManager) GetBlockData(blockKey string) string {
	var data []byte
	err := bm.DB.QueryRow(
		"SELECT data FROM blocks WHERE block_key = ?", blockKey,
	).Scan(&data)
	if err != nil {
		return ""
	}
	return string(data)
}

func (bm *BlockManager) GetBlockMD5(blockKey string) string {
	var md5Hash string
	err := bm.DB.QueryRow(
		"SELECT md5_hash FROM blocks WHERE block_key = ?", blockKey,
	).Scan(&md5Hash)
	if err != nil {
		return ""
	}
	return md5Hash
}

func (bm *BlockManager) ValidateBlockNode(blockKey, nodeUUID string) bool {
	var count int
	bm.DB.QueryRow(
		"SELECT COUNT(*) FROM block_nodes WHERE block_key = ? AND node_uuid = ?",
		blockKey, nodeUUID,
	).Scan(&count)
	return count > 0
}

func (bm *BlockManager) TouchBlockNode(blockKey, nodeUUID string) error {
	_, err := bm.DB.Exec(
		"UPDATE block_nodes SET stored_at = ? WHERE block_key = ? AND node_uuid = ?",
		time.Now(), blockKey, nodeUUID,
	)
	return err
}

func (bm *BlockManager) GetBlockNodes(blockKey string, expirationMinutes int) ([]struct {
	NodeUUID string
	StoredAt time.Time
}, error) {
	expiration := time.Now().Add(-time.Duration(expirationMinutes) * time.Minute)
	rows, err := bm.DB.Query(
		"SELECT node_uuid, stored_at FROM block_nodes WHERE block_key = ? AND stored_at > ?",
		blockKey, expiration,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []struct {
		NodeUUID string
		StoredAt time.Time
	}
	for rows.Next() {
		var r struct {
			NodeUUID string
			StoredAt time.Time
		}
		if err := rows.Scan(&r.NodeUUID, &r.StoredAt); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

func (bm *BlockManager) GetQueueCommands(nodeUUID string) (toSend []string, toStore []struct {
	BlockKey  string
	BlockData string
}, err error) {
	rows, err := bm.DB.Query(
		"SELECT id, command_type, block_key, block_data FROM node_queues WHERE node_uuid = ?",
		nodeUUID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var idsToDelete []int64
	for rows.Next() {
		var id int64
		var cmdType, blockKey string
		var blockData []byte
		var blockDataStr sql.NullString

		if err := rows.Scan(&id, &cmdType, &blockKey, &blockData); err != nil {
			if err2 := rows.Scan(&id, &cmdType, &blockKey, &blockDataStr); err2 != nil {
				return nil, nil, err2
			}
			blockData = []byte(blockDataStr.String)
		}

		idsToDelete = append(idsToDelete, id)

		switch cmdType {
		case "send":
			toSend = append(toSend, blockKey)
		case "store":
			toStore = append(toStore, struct {
				BlockKey  string
				BlockData string
			}{blockKey, string(blockData)})
		}
	}

	for _, id := range idsToDelete {
		bm.DB.Exec("DELETE FROM node_queues WHERE id = ?", id)
	}

	return toSend, toStore, nil
}

func (bm *BlockManager) StoreBlockData(blockKey, blockData string) error {
	md5Sum := fmt.Sprintf("%x", md5.Sum([]byte(blockData)))
	_, err := bm.DB.Exec(
		"INSERT OR REPLACE INTO blocks (block_key, file_id, data, md5_hash) VALUES (?, 0, ?, ?)",
		blockKey, []byte(blockData), md5Sum,
	)
	return err
}

func (bm *BlockManager) GetBlockDataSimple(blockKey string) (string, error) {
	var data []byte
	err := bm.DB.QueryRow(
		"SELECT data FROM blocks WHERE block_key = ?", blockKey,
	).Scan(&data)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
