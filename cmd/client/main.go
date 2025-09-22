package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type CotacaoResponse struct {
	Bid string `json:"bid"`
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("Arquivo .env não encontrado, usando valores padrão")
	}

	clientTimeout := getEnvInt("CLIENT_TIMEOUT", 300)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(clientTimeout)*time.Millisecond)
	defer cancel()

	cotacao, err := fetchCotacao(ctx)
	if err != nil {
		log.Printf("Erro ao buscar cotação: %v", err)
		return
	}

	err = saveCotacaoToFile(cotacao.Bid)
	if err != nil {
		log.Printf("Erro ao salvar cotação no arquivo: %v", err)
		return
	}

	fmt.Printf("Cotação salva com sucesso: Dólar: %s\n", cotacao.Bid)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func fetchCotacao(ctx context.Context) (*CotacaoResponse, error) {
	serverPort := getEnv("SERVER_PORT", "8080")
	serverURL := fmt.Sprintf("http://localhost:%s/cotacao", serverPort)

	req, err := http.NewRequestWithContext(ctx, "GET", serverURL, nil)
	if err != nil {
		return nil, err
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var cotacaoResp CotacaoResponse
	err = json.Unmarshal(body, &cotacaoResp)
	if err != nil {
		return nil, err
	}

	return &cotacaoResp, nil
}

func saveCotacaoToFile(bid string) error {
	content := fmt.Sprintf("Dólar: %s", bid)

	file, err := os.Create("cotacao.txt")
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(content)
	return err
}
