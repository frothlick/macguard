package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const onBattery = "Now drawing from 'Battery Power'\n -InternalBattery-0 (id=23199843)\t14%; discharging; 0:35 remaining present: true\n"
const onAC = "Now drawing from 'AC Power'\n -InternalBattery-0 (id=23199843)\t38%; AC attached; not charging present: true\n"

func TestParseBattery(t *testing.T) {
	if st := parseBattery(onBattery); st.Percent != 14 || st.OnAC || st.Remaining != "0:35" {
		t.Fatalf("battery: %+v", st)
	}
	if st := parseBattery(onAC); st.Percent != 38 || !st.OnAC || st.Remaining != "" {
		t.Fatalf("ac: %+v", st)
	}
	if st := parseBattery(""); st.Percent != -1 {
		t.Fatalf("empty: %+v", st)
	}
}

func TestBatteryStep(t *testing.T) {
	sent, fail := 0, false
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(500)
			return
		}
		r.ParseForm()
		body = r.Form.Get("text")
		sent++
	}))
	defer srv.Close()
	old := telegramAPI
	telegramAPI = srv.URL
	defer func() { telegramAPI = old }()

	guard := &GuardState{Token: "test", ChatID: 1, NotifyTelegram: true}
	w := &batteryWarner{}
	step := func(pct int, ac bool, want int, what string) {
		t.Helper()
		batteryStep(guard, w, batteryState{Percent: pct, OnAC: ac})
		if sent != want {
			t.Fatalf("%s: sent %d, want %d", what, sent, want)
		}
	}
	step(-1, false, 0, "unknown charge")
	step(15, false, 0, "exactly 15 is not below 15")
	step(14, true, 0, "on AC")
	fail = true
	step(14, false, 0, "send fails")
	fail = false
	step(14, false, 1, "retried after failure")
	step(10, false, 1, "only once")
	step(5, true, 1, "loose plug on")
	step(4, false, 1, "loose plug off")
	step(19, false, 1, "not rearmed yet")
	step(14, false, 1, "still the same warning")
	step(50, true, 1, "charged, rearmed")
	step(14, false, 2, "next discharge")
	if !strings.Contains(body, "14%") {
		t.Fatalf("text: %q", body)
	}
	guard.NotifyTelegram = false
	w.warned = false
	step(5, false, 2, "Telegram switched off in settings")
}
