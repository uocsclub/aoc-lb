package fetcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"uocsclub.net/aoclb/internal/types"
)

type AOCFetcherConfig struct {
	SessionCookie string
	LeaderboardId int
	Year          int
	DayCount      int
	StartTime     time.Time
	EndTime       time.Time
	UserAgent     string
}

func FetchAOCLeaderboard(config *AOCFetcherConfig) (types.AOCData, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	req, err := http.NewRequest(
		"GET",
		fmt.Sprintf("https://adventofcode.com/%d/leaderboard/private/view/%d.json", config.Year, config.LeaderboardId),
		nil,
	)

	if err != nil {
		log.Println("WARN: Failed to create AOC request body")
		return nil, errors.New("Failed to fetch AOC")
	}

	req.Header.Add("User-Agent", config.UserAgent)

	req.AddCookie(&http.Cookie{
		Name:  "session",
		Value: config.SessionCookie,
		// values after this not required, but this is what AOC uses, and httponly increses security
		Domain:   ".adventofcode.com",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
	})

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("ERROR: %s\n", err)
		return nil, errors.New("Failed to fetch AOC")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("ERROR: %s\n", err)
		return nil, errors.New("Failed to fetch AOC")
	}

	requestData := AOCResponseLeaderboard{}
	err = json.Unmarshal(body, &requestData)
	if err != nil {
		log.Println("ERROR: %s\n", err)
		log.Printf("BODY: %s\n", string(body))
		return nil, errors.New("Failed to fetch AOC")
	}

	return requestData.ToAOCData(), nil
}
