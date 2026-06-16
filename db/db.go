package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
}

func Open(path string) (*DB, error) {
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}

	d.SetMaxOpenConns(1)

	if err := migrate(d); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return &DB{d}, nil
}

func migrate(d *sql.DB) error {
	_, err := d.Exec(`
		CREATE TABLE IF NOT EXISTS nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT UNIQUE NOT NULL,
			ip TEXT,
			user_agent TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS hive_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT UNIQUE NOT NULL,
			name TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS blocks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			block_key TEXT UNIQUE NOT NULL,
			file_id INTEGER,
			data BLOB NOT NULL,
			md5_hash TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS block_nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			block_key TEXT NOT NULL,
			node_uuid TEXT NOT NULL,
			stored_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE UNIQUE INDEX IF NOT EXISTS idx_block_nodes_unique ON block_nodes(block_key, node_uuid);
		CREATE INDEX IF NOT EXISTS idx_block_nodes_node_uuid ON block_nodes(node_uuid);
		CREATE TABLE IF NOT EXISTS node_queues (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			node_uuid TEXT NOT NULL,
			command_type TEXT NOT NULL,
			block_key TEXT NOT NULL,
			block_data BLOB,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_node_queues_node_uuid ON node_queues(node_uuid);
		PRAGMA foreign_keys = ON;
	`)
	return err
}
