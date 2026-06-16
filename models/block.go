package models

import (
	"crypto/md5"
	"database/sql"
	"fmt"
	"math/rand"
	"time"

	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/db"
)

type BlockManager struct {
	DB     *db.DB
	Cfg    *config.Config
	Hub    WSHub
	random *rand.Rand
}

type WSHub interface {
	StoreBlock(nodeUUID, blockID, blockData string)
	SendBlock(nodeUUID, blockID string)
}

type Block struct {
	ID       int64
	BlockKey string
	FileID   int64
	Data     []byte
	MD5Hash  string
}

type BlockNode struct {
	BlockKey string
	NodeUUID string
	StoredAt time.Time
}

func NewBlockManager(database *db.DB, cfg *config.Config, hub WSHub) *BlockManager {
	return &BlockManager{
		DB:     database,
		Cfg:    cfg,
		Hub:    hub,
		random: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (bm *BlockManager) Store(blockKey string, blockData string) error {
	md5Sum := fmt.Sprintf("%x", md5.Sum([]byte(blockData)))

	_, err := bm.DB.Exec(
		"INSERT OR REPLACE INTO blocks (block_key, file_id, data, md5_hash) VALUES (?, NULL, ?, ?)",
		blockKey, []byte(blockData), md5Sum,
	)
	if err != nil {
		return fmt.Errorf("insert block: %w", err)
	}

	activeNodes, err := bm.getActiveNodeUUIDs()
	if err != nil {
		return fmt.Errorf("get active nodes: %w", err)
	}

	if len(activeNodes) == 0 {
		return fmt.Errorf("no active nodes available")
	}

	bm.random.Shuffle(len(activeNodes), func(i, j int) {
		activeNodes[i], activeNodes[j] = activeNodes[j], activeNodes[i]
	})

	count := bm.Cfg.DistributionNodeCount
	if count > len(activeNodes) {
		count = len(activeNodes)
	}
	selectedNodes := activeNodes[:count]

	for _, nodeUUID := range selectedNodes {
		bm.Hub.StoreBlock(nodeUUID, blockKey, blockData)

		if err := bm.upsertBlockNode(blockKey, nodeUUID); err != nil {
			return fmt.Errorf("upsert block node: %w", err)
		}

		if err := bm.enqueueCommand(nodeUUID, "store", blockKey, blockData); err != nil {
			return fmt.Errorf("enqueue store: %w", err)
		}
	}

	return nil
}

func (bm *BlockManager) StoreForFile(blockKey string, blockData string, fileID int64) error {
	md5Sum := fmt.Sprintf("%x", md5.Sum([]byte(blockData)))

	_, err := bm.DB.Exec(
		"INSERT OR REPLACE INTO blocks (block_key, file_id, data, md5_hash) VALUES (?, ?, ?, ?)",
		blockKey, fileID, []byte(blockData), md5Sum,
	)
	if err != nil {
		return fmt.Errorf("insert block: %w", err)
	}

	activeNodes, err := bm.getActiveNodeUUIDs()
	if err != nil {
		return fmt.Errorf("get active nodes: %w", err)
	}

	if len(activeNodes) == 0 {
		return fmt.Errorf("no active nodes available")
	}

	bm.random.Shuffle(len(activeNodes), func(i, j int) {
		activeNodes[i], activeNodes[j] = activeNodes[j], activeNodes[i]
	})

	count := bm.Cfg.DistributionNodeCount
	if count > len(activeNodes) {
		count = len(activeNodes)
	}
	selectedNodes := activeNodes[:count]

	for _, nodeUUID := range selectedNodes {
		bm.Hub.StoreBlock(nodeUUID, blockKey, blockData)

		if err := bm.upsertBlockNode(blockKey, nodeUUID); err != nil {
			return fmt.Errorf("upsert block node: %w", err)
		}

		if err := bm.enqueueCommand(nodeUUID, "store", blockKey, blockData); err != nil {
			return fmt.Errorf("enqueue store: %w", err)
		}
	}

	return nil
}

func (bm *BlockManager) Request(blockKey string) error {
	expiration := time.Now().Add(-time.Duration(bm.Cfg.BlockExpiration) * time.Minute)

	rows, err := bm.DB.Query(
		"SELECT node_uuid FROM block_nodes WHERE block_key = ? AND stored_at > ?",
		blockKey, expiration,
	)
	if err != nil {
		return fmt.Errorf("query block nodes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var nodeUUID string
		if err := rows.Scan(&nodeUUID); err != nil {
			return fmt.Errorf("scan node uuid: %w", err)
		}
		bm.Hub.SendBlock(nodeUUID, blockKey)
		if err := bm.enqueueCommand(nodeUUID, "send", blockKey, ""); err != nil {
			return fmt.Errorf("enqueue send: %w", err)
		}
	}
	return rows.Err()
}

func (bm *BlockManager) Replicate(blockKey string) error {
	expiration := time.Now().Add(-time.Duration(bm.Cfg.BlockExpiration) * time.Minute)

	var currentCount int
	err := bm.DB.QueryRow(
		"SELECT COUNT(*) FROM block_nodes WHERE block_key = ? AND stored_at > ?",
		blockKey, expiration,
	).Scan(&currentCount)
	if err != nil {
		return fmt.Errorf("count block nodes: %w", err)
	}

	if currentCount >= bm.Cfg.MinimumNodeCount {
		return nil
	}

	var blockData []byte
	err = bm.DB.QueryRow(
		"SELECT data FROM blocks WHERE block_key = ?", blockKey,
	).Scan(&blockData)
	if err != nil {
		if err == sql.ErrNoRows {
			return bm.Request(blockKey)
		}
		return fmt.Errorf("query block data: %w", err)
	}

	return bm.Store(blockKey, string(blockData))
}

func (bm *BlockManager) Delete(blockKey string) error {
	_, err := bm.DB.Exec("DELETE FROM blocks WHERE block_key = ?", blockKey)
	if err != nil {
		return fmt.Errorf("delete blocks: %w", err)
	}
	_, err = bm.DB.Exec("DELETE FROM block_nodes WHERE block_key = ?", blockKey)
	if err != nil {
		return fmt.Errorf("delete block nodes: %w", err)
	}
	return nil
}

func (bm *BlockManager) getActiveNodeUUIDs() ([]string, error) {
	cutoff := time.Now().Add(-1 * time.Minute)
	rows, err := bm.DB.Query(
		"SELECT uuid FROM nodes WHERE updated_at > ?",
		cutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("query active nodes: %w", err)
	}
	defer rows.Close()

	var uuids []string
	for rows.Next() {
		var uuid string
		if err := rows.Scan(&uuid); err != nil {
			return nil, fmt.Errorf("scan uuid: %w", err)
		}
		uuids = append(uuids, uuid)
	}
	return uuids, rows.Err()
}

func (bm *BlockManager) upsertBlockNode(blockKey, nodeUUID string) error {
	_, err := bm.DB.Exec(
		`INSERT INTO block_nodes (block_key, node_uuid, stored_at) VALUES (?, ?, ?)
		 ON CONFLICT(block_key, node_uuid) DO UPDATE SET stored_at = ?`,
		blockKey, nodeUUID, time.Now(), time.Now(),
	)
	return err
}

func (bm *BlockManager) enqueueCommand(nodeUUID, commandType, blockKey, blockData string) error {
	var data interface{}
	if blockData != "" {
		data = []byte(blockData)
	}
	_, err := bm.DB.Exec(
		"INSERT INTO node_queues (node_uuid, command_type, block_key, block_data) VALUES (?, ?, ?, ?)",
		nodeUUID, commandType, blockKey, data,
	)
	return err
}
