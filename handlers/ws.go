package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/models"
)

type WSMessage struct {
	Event  string          `json:"event"`
	Status string          `json:"status,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type WSHub struct {
	mu      sync.RWMutex
	clients map[string]*WSClient
	nm      *models.NodeManager
	bm      *models.BlockManager
	cfg     *config.Config
}

type WSClient struct {
	UUID string
	Conn *websocket.Conn
	Send chan []byte
	hub  *WSHub
}

func NewWSHub(nm *models.NodeManager, bm *models.BlockManager, cfg *config.Config) *WSHub {
	return &WSHub{
		clients: make(map[string]*WSClient),
		nm:      nm,
		bm:      bm,
		cfg:     cfg,
	}
}

func (h *WSHub) SetBlockManager(bm *models.BlockManager) {
	h.bm = bm
}

func (h *WSHub) StoreBlock(nodeUUID, blockID, blockData string) {
	h.mu.RLock()
	client, ok := h.clients[nodeUUID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	msg := map[string]interface{}{
		"event": "store_block",
		"data": map[string]string{
			"block_id":   blockID,
			"block_data": blockData,
		},
	}
	data, _ := json.Marshal(msg)
	select {
	case client.Send <- data:
	default:
	}
}

func (h *WSHub) SendBlock(nodeUUID, blockID string) {
	h.mu.RLock()
	client, ok := h.clients[nodeUUID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	msg := map[string]interface{}{
		"event": "send_block",
		"data": map[string]string{
			"block_id": blockID,
		},
	}
	data, _ := json.Marshal(msg)
	select {
	case client.Send <- data:
	default:
	}
}

func (h *WSHub) Register(client *WSClient) {
	h.mu.Lock()
	h.clients[client.UUID] = client
	h.mu.Unlock()
}

func (h *WSHub) Unregister(uuid string) {
	h.mu.Lock()
	delete(h.clients, uuid)
	h.mu.Unlock()
}

func (h *WSHub) HandleConnection(conn *websocket.Conn, ip, userAgent string) {
	client := &WSClient{
		UUID: uuid.New().String(),
		Conn: conn,
		Send: make(chan []byte, 256),
		hub:  h,
	}

	h.Register(client)

	defer func() {
		h.Unregister(client.UUID)
		conn.Close(websocket.StatusNormalClosure, "")
	}()

	go client.writePump()

	client.readPump(ip, userAgent)
}

func (c *WSClient) readPump(ip, userAgent string) {
	defer close(c.Send)

	ctx := context.Background()

	for {
		_, message, err := c.Conn.Read(ctx)
		if err != nil {
			if ce, ok := err.(*websocket.CloseError); ok {
				if ce.Code != websocket.StatusNormalClosure && ce.Code != websocket.StatusGoingAway {
					log.Printf("ws close error: %v", err)
				}
			} else {
				log.Printf("ws read error: %v", err)
			}
			break
		}

		var msg WSMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("ws unmarshal error: %v", err)
			continue
		}

		switch msg.Event {
		case "node.register":
			c.handleRegister(msg.Data, ip, userAgent)
		case "block.upload":
			c.handleBlockUpload(msg.Data)
		case "node.heartbeat":
			c.handleHeartbeat(msg.Data)
		}
	}
}

func (c *WSClient) writePump() {
	ctx := context.Background()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case message, ok := <-c.Send:
			if !ok {
				return
			}
			if err := c.Conn.Write(ctx, websocket.MessageText, message); err != nil {
				return
			}
		case <-ticker.C:
			if err := c.Conn.Ping(ctx); err != nil {
				return
			}
		}
	}
}

func (c *WSClient) handleRegister(data json.RawMessage, ip, userAgent string) {
	var req struct {
		UUID string `json:"uuid"`
	}

	mustAck := false
	if len(data) > 0 {
		if err := json.Unmarshal(data, &req); err == nil && req.UUID != "" {
			mustAck = true
		}
	}

	if mustAck {
		existing, err := c.hub.nm.FindByUUID(req.UUID)
		if err != nil {
			c.sendEvent("node.register", "failure", map[string]string{"message": fmt.Sprintf("Invalid UUID %s.", req.UUID)})
			return
		}

		c.hub.mu.RLock()
		_, alreadyConnected := c.hub.clients[req.UUID]
		c.hub.mu.RUnlock()

		if alreadyConnected {
			c.sendEvent("node.register", "failure", map[string]string{"message": fmt.Sprintf("There is already a connection with UUID %s.", req.UUID)})
			return
		}

		c.hub.Unregister(c.UUID)
		c.UUID = existing.UUID
		c.hub.Register(c)

		c.hub.nm.Touch(c.UUID)
		c.sendEvent("node.register", "success", map[string]string{"uuid": c.UUID})
		return
	}

	newUUID := uuid.New().String()
	node, err := c.hub.nm.FindOrCreate(newUUID, ip, userAgent)
	if err != nil {
		log.Printf("create node error: %v", err)
		c.sendEvent("node.register", "failure", map[string]string{"message": "Failed to create node."})
		return
	}

	c.hub.Unregister(c.UUID)
	c.UUID = node.UUID
	c.hub.Register(c)

	c.sendEvent("node.register", "success", map[string]string{"uuid": c.UUID})
}

func (c *WSClient) handleBlockUpload(data json.RawMessage) {
	var req struct {
		BlockID   string `json:"block_id"`
		BlockData string `json:"block_data"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return
	}

	c.hub.bm.StoreBlockData(req.BlockID, req.BlockData)
}

func (c *WSClient) handleHeartbeat(data json.RawMessage) {
	var blocks []struct {
		BlockID string `json:"block_id"`
		MD5     string `json:"md5"`
	}
	if err := json.Unmarshal(data, &blocks); err != nil {
		return
	}

	c.hub.nm.Touch(c.UUID)

	toDelete := []string{}
	for _, block := range blocks {
		if !c.hub.bm.ValidateBlockNode(block.BlockID, c.UUID) {
			toDelete = append(toDelete, block.BlockID)
			continue
		}

		storedMD5 := c.hub.bm.GetBlockMD5(block.BlockID)
		if block.MD5 == storedMD5 {
			c.hub.bm.TouchBlockNode(block.BlockID, c.UUID)
		}
	}

	c.sendEvent("node.heartbeat", "success", toDelete)
}

func (c *WSClient) sendEvent(event, status string, data interface{}) {
	msg := WSMessage{
		Event:  event,
		Status: status,
	}
	if data != nil {
		d, _ := json.Marshal(data)
		msg.Data = d
	}
	encoded, _ := json.Marshal(msg)
	select {
	case c.Send <- encoded:
	default:
	}
}
