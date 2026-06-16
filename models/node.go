package models

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/marcus/hivemind-go/db"
)

type Node struct {
	ID        int64
	UUID      string
	IP        string
	UserAgent string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type NodeManager struct {
	DB *db.DB
}

func NewNodeManager(database *db.DB) *NodeManager {
	return &NodeManager{DB: database}
}

func (nm *NodeManager) FindOrCreate(uuidParam, ip, userAgent string) (*Node, error) {
	if uuidParam != "" {
		node, err := nm.FindByUUID(uuidParam)
		if err == nil {
			node.IP = ip
			node.UserAgent = userAgent
			if err := nm.Touch(node.UUID); err != nil {
				return nil, err
			}
			_, err = nm.DB.Exec(
				"UPDATE nodes SET ip = ?, user_agent = ? WHERE uuid = ?",
				ip, userAgent, uuidParam,
			)
			if err != nil {
				return nil, fmt.Errorf("update node: %w", err)
			}
			return node, nil
		}
	}

	newUUID := uuid.New().String()

	node := &Node{
		UUID:      newUUID,
		IP:        ip,
		UserAgent: userAgent,
	}

	result, err := nm.DB.Exec(
		"INSERT INTO nodes (uuid, ip, user_agent, updated_at) VALUES (?, ?, ?, ?)",
		node.UUID, node.IP, node.UserAgent, time.Now(),
	)
	if err != nil {
		return nil, fmt.Errorf("insert node: %w", err)
	}

	id, _ := result.LastInsertId()
	node.ID = id
	node.CreatedAt = time.Now()
	node.UpdatedAt = time.Now()
	return node, nil
}

func (nm *NodeManager) FindByUUID(uuid string) (*Node, error) {
	node := &Node{}
	err := nm.DB.QueryRow(
		"SELECT id, uuid, ip, user_agent, created_at, updated_at FROM nodes WHERE uuid = ?",
		uuid,
	).Scan(&node.ID, &node.UUID, &node.IP, &node.UserAgent, &node.CreatedAt, &node.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return node, nil
}

func (nm *NodeManager) Touch(uuid string) error {
	_, err := nm.DB.Exec(
		"UPDATE nodes SET updated_at = ? WHERE uuid = ?",
		time.Now(), uuid,
	)
	return err
}

func (nm *NodeManager) ActiveNodes() ([]Node, error) {
	cutoff := time.Now().Add(-1 * time.Minute)
	rows, err := nm.DB.Query(
		"SELECT id, uuid, ip, user_agent, created_at, updated_at FROM nodes WHERE updated_at > ? ORDER BY updated_at DESC",
		cutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("query active nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.UUID, &n.IP, &n.UserAgent, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func (nm *NodeManager) All() ([]Node, error) {
	rows, err := nm.DB.Query("SELECT id, uuid, ip, user_agent, created_at, updated_at FROM nodes ORDER BY updated_at DESC")
	if err != nil {
		return nil, fmt.Errorf("query all nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.UUID, &n.IP, &n.UserAgent, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func (nm *NodeManager) CreateNode(uuid, ip, userAgent string) (*Node, error) {
	node := &Node{
		UUID:      uuid,
		IP:        ip,
		UserAgent: userAgent,
	}
	result, err := nm.DB.Exec(
		"INSERT INTO nodes (uuid, ip, user_agent, updated_at) VALUES (?, ?, ?, ?)",
		node.UUID, node.IP, node.UserAgent, time.Now(),
	)
	if err != nil {
		return nil, fmt.Errorf("insert node: %w", err)
	}
	id, _ := result.LastInsertId()
	node.ID = id
	return node, nil
}

func (nm *NodeManager) GetBlockNodes(blockKey string, expirationMinutes int) ([]struct {
	NodeUUID string
	StoredAt time.Time
}, error) {
	expiration := time.Now().Add(-time.Duration(expirationMinutes) * time.Minute)
	rows, err := nm.DB.Query(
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

func (nm *NodeManager) ValidateBlockNode(blockKey, nodeUUID string) bool {
	var count int
	nm.DB.QueryRow(
		"SELECT COUNT(*) FROM block_nodes WHERE block_key = ? AND node_uuid = ?",
		blockKey, nodeUUID,
	).Scan(&count)
	return count > 0
}

func (nm *NodeManager) TouchBlockNode(blockKey, nodeUUID string) error {
	_, err := nm.DB.Exec(
		"UPDATE block_nodes SET stored_at = ? WHERE block_key = ? AND node_uuid = ?",
		time.Now(), blockKey, nodeUUID,
	)
	return err
}

func (nm *NodeManager) GetQueueCommands(nodeUUID string) (toSend []string, toStore []struct {
	BlockKey  string
	BlockData string
}, err error) {
	rows, err := nm.DB.Query(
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
		var blockDataPtr *[]byte = &blockData

		if err := rows.Scan(&id, &cmdType, &blockKey, &blockDataPtr); err != nil {
			// block_data may be NULL
			var blockDataNull sql.NullString
			if err := rows.Scan(&id, &cmdType, &blockKey, &blockDataNull); err != nil {
				return nil, nil, err
			}
			blockData = []byte(blockDataNull.String)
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

	if len(idsToDelete) > 0 {
		for _, id := range idsToDelete {
			nm.DB.Exec("DELETE FROM node_queues WHERE id = ?", id)
		}
	}

	return toSend, toStore, rows.Err()
}

func (nm *NodeManager) StoreBlockData(blockKey, blockData string) error {
	_, err := nm.DB.Exec(
		"INSERT OR REPLACE INTO blocks (block_key, file_id, data, md5_hash) VALUES (?, 0, ?, '')",
		blockKey, []byte(blockData),
	)
	return err
}

func (nm *NodeManager) GetBlockData(blockKey string) (string, error) {
	var data []byte
	err := nm.DB.QueryRow(
		"SELECT data FROM blocks WHERE block_key = ?", blockKey,
	).Scan(&data)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
