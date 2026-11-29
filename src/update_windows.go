//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var httpc = &http.Client{Timeout: 20 * time.Second}

func httpGet(url string, limit int64) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "NeverSleep/"+Version)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("too large")
	}
	return b, err
}

// The app never downloads, replaces or runs another exe. "Check for updates" only asks
// GitHub for the latest release tag and tells the user a newer version exists.
func updaterLoop() {
	time.Sleep(45 * time.Second)
	for {
		eng.mu.Lock()
		on := eng.s.AutoUpdate
		eng.mu.Unlock()
		if on {
			checkForUpdate()
		}
		time.Sleep(6 * time.Hour)
	}
}

// checkForUpdate returns whether a newer release exists; err is set when GitHub could not be reached.
func checkForUpdate() (bool, error) {
	body, err := httpGet("https://api.github.com/repos/"+Repo+"/releases/latest", 1<<20)
	if err != nil {
		logf("update check: %v", err)
		return false, err
	}
	tag, ok := LatestTag(body, Version)
	if !ok {
		return false, nil
	}
	eng.setMsg(updateFoundPrefix + tag + "). نزّلها من github.com/" + Repo + "/releases")
	return true, nil
}

// updateFoundPrefix starts the message shown (in the window and the tray popup) when a newer version exists.
const updateFoundPrefix = "فيه نسخة أحدث ("
