package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	batteryWarnBelow = 15               // warn when the charge drops below this
	batteryRearmAt   = 20               // allow the next warning once charged back to this
	batteryPoll      = 60 * time.Second // how often the charge is read
)

var (
	telegramAPI         = "https://api.telegram.org" // replaced in tests
	telegramTimedClient = &http.Client{Timeout: 20 * time.Second}
	remainingRe         = regexp.MustCompile(`(\d+:\d\d) remaining`)
)

type batteryState struct {
	Percent   int // -1 if unknown
	OnAC      bool
	Remaining string // "1:51", empty if macOS has no estimate
}

func parseBattery(out string) batteryState {
	st := batteryState{Percent: -1, OnAC: strings.Contains(out, "'AC Power'")}
	if m := batteryRe.FindStringSubmatch(out); m != nil {
		st.Percent, _ = strconv.Atoi(m[1])
	}
	if m := remainingRe.FindStringSubmatch(out); m != nil && m[1] != "0:00" {
		st.Remaining = m[1]
	}
	return st
}

func readBattery() batteryState {
	out, err := exec.Command("pmset", "-g", "ps").Output()
	if err != nil {
		return batteryState{Percent: -1}
	}
	return parseBattery(string(out))
}

// batteryWarner sends one warning per discharge. The rearm level is above the
// warning level, so a loose plug at 14% does not produce a message per contact.
type batteryWarner struct {
	warned bool
}

func (w *batteryWarner) due(st batteryState) bool {
	if st.Percent < 0 {
		return false
	}
	if st.Percent >= batteryRearmAt {
		w.warned = false
	}
	return !w.warned && !st.OnAC && st.Percent < batteryWarnBelow
}

func batteryWarning(st batteryState) string {
	text := fmt.Sprintf("*Battery low: %d%%*\nThe MacBook is running on battery.", st.Percent)
	if st.Remaining != "" {
		text += fmt.Sprintf(" About %s h left.", st.Remaining)
	}
	return text
}

// sendTelegramTimed is sendTelegramMessage with a timeout, so a dead network
// cannot block the battery loop. Errors never carry the URL (it holds the token).
func sendTelegramTimed(token string, chatID int64, text string) bool {
	resp, err := telegramTimedClient.PostForm(fmt.Sprintf("%s/bot%s/sendMessage", telegramAPI, token), url.Values{
		"chat_id":    {strconv.FormatInt(chatID, 10)},
		"text":       {text},
		"parse_mode": {"Markdown"},
	})
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// batteryStep runs one check. A failed send leaves the warning open, so the
// next check tries again. It also keeps the dashboard's charger display
// current while disarmed, when the disconnect check reads nothing.
func batteryStep(guard *GuardState, w *batteryWarner, st batteryState) {
	if st.Percent >= 0 {
		guard.mu.Lock()
		guard.LastACState = st.OnAC
		guard.mu.Unlock()
	}
	if !w.due(st) {
		return
	}
	guard.mu.Lock()
	token, chatID, want := guard.Token, guard.ChatID, guard.NotifyTelegram
	guard.mu.Unlock()
	if !want || token == "" || chatID == 0 {
		return
	}
	if sendTelegramTimed(token, chatID, batteryWarning(st)) {
		w.warned = true
		fmt.Fprintf(os.Stderr, "macguard: battery warning sent (%d%%)\n", st.Percent)
	} else {
		fmt.Fprintf(os.Stderr, "macguard: battery warning failed (%d%%), retrying\n", st.Percent)
	}
}

// batteryLoop warns independently of the guard modes: armed or not.
func batteryLoop(ctx context.Context, guard *GuardState) {
	var w batteryWarner
	ticker := time.NewTicker(batteryPoll)
	defer ticker.Stop()
	for {
		batteryStep(guard, &w, readBattery())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
