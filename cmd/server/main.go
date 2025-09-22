package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/mattn/go-sqlite3"
)

type ExchangeAPIResponse struct {
	USDBRL struct {
		Code       string `json:"code"`
		Codein     string `json:"codein"`
		Name       string `json:"name"`
		High       string `json:"high"`
		Low        string `json:"low"`
		VarBid     string `json:"varBid"`
		PctChange  string `json:"pctChange"`
		Bid        string `json:"bid"`
		Ask        string `json:"ask"`
		Timestamp  string `json:"timestamp"`
		CreateDate string `json:"create_date"`
	} `json:"USDBRL"`
}

type CotacaoResponse struct {
	Bid string `json:"bid"`
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("Arquivo .env não encontrado, usando valores padrão")
	}

	port := getEnv("SERVER_PORT", "8080")

	db, err := initDB()
	if err != nil {
		log.Fatal("Erro ao inicializar banco de dados:", err)
	}
	defer db.Close()

	http.HandleFunc("/cotacao", func(w http.ResponseWriter, r *http.Request) {
		cotacaoHandler(w, r, db)
	})

	fmt.Printf("Servidor rodando na porta %s...\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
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

func initDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite3", "./cotacoes.db")
	if err != nil {
		return nil, err
	}

	createTable := `
	CREATE TABLE IF NOT EXISTS cotacoes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		bid TEXT NOT NULL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
	);`

	_, err = db.Exec(createTable)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func cotacaoHandler(w http.ResponseWriter, r *http.Request, db *sql.DB) {
	apiTimeout := getEnvInt("API_TIMEOUT", 200)
	dbTimeout := getEnvInt("DB_TIMEOUT", 10)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(apiTimeout)*time.Millisecond)
	defer cancel()

	cotacao, err := fetchExchangeRate(ctx)
	if err != nil {
		log.Printf("Erro ao buscar cotação da API: %v", err)
		http.Error(w, "Erro interno do servidor", http.StatusInternalServerError)
		return
	}
	if cotacao.USDBRL.Bid == "" {
		log.Printf("Cotação recebida sem bid: %+v", cotacao)
		http.Error(w, "Erro interno do servidor", http.StatusInternalServerError)
		return
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), time.Duration(dbTimeout)*time.Millisecond)
	defer dbCancel()

	err = saveCotacao(dbCtx, db, cotacao.USDBRL.Bid)
	if err != nil {
		log.Printf("Erro ao salvar cotação no banco: %v", err)
	}

	response := CotacaoResponse{
		Bid: cotacao.USDBRL.Bid,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func fetchExchangeRate(ctx context.Context) (*ExchangeAPIResponse, error) {
	url := "https://economia.awesomeapi.com.br/json/last/USD-BRL"

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	if apiToken := os.Getenv("API_TOKEN"); apiToken != "" {
		req.Header.Set("x-api-key", apiToken)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var bodyBytes []byte
		if resp.Body != nil {
			bodyBytes, _ = io.ReadAll(resp.Body)
		}
		return nil, fmt.Errorf("API externa retornou status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var exchangeResp ExchangeAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&exchangeResp); err != nil {
		return nil, err
	}

	if exchangeResp.USDBRL.Bid == "" {
		return nil, fmt.Errorf("resposta da API sem campo bid (talvez token inválido ou schema diferente)")
	}

	return &exchangeResp, nil
}

func saveCotacao(ctx context.Context, db *sql.DB, bid string) error {
	query := "INSERT INTO cotacoes (bid) VALUES (?)"
	_, err := db.ExecContext(ctx, query, bid)
	return err
}
