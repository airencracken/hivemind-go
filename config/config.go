package config

type Config struct {
	BlockSize            int    `yaml:"block_size"`
	DistributionNodeCount int   `yaml:"distribution_node_count"`
	MinimumNodeCount     int    `yaml:"minimum_node_count"`
	BlockExpiration      int    `yaml:"block_expiration"`
	Username             string `yaml:"username"`
	Password             string `yaml:"password"`
	NodeHTTPBase         string `yaml:"node_http_base"`
	NodeWSBase           string `yaml:"node_ws_base"`
	DatabasePath         string `yaml:"database_path"`
	ListenAddr           string `yaml:"listen_addr"`
}

func Default() *Config {
	return &Config{
		BlockSize:            1024,
		DistributionNodeCount: 4,
		MinimumNodeCount:      2,
		BlockExpiration:       5,
		Username:              "username",
		Password:              "letmeinthehive",
		NodeHTTPBase:          "http://localhost:8080",
		NodeWSBase:            "ws://localhost:8080",
		DatabasePath:          "hivemind.db",
		ListenAddr:            ":8080",
	}
}
